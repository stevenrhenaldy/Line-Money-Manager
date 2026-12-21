package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

const (
	// emailVerifyTTL is how long a verification link and code work.
	emailVerifyTTL = 30 * time.Minute
	// emailLinkSecretBytes is the size of the random part of a link's key.
	emailLinkSecretBytes = 32
	// emailLinkPath is the web app page that confirms a link. The key follows the "#", which
	// browsers never send to a server, so it stays out of access logs.
	emailLinkPath = "/#/verify-email?token="
	// maxEmailCodeAttempts is how many wrong guesses end a code.
	maxEmailCodeAttempts = 5
	// emailSendTimeout keeps the request well inside the server's write timeout.
	emailSendTimeout = 15 * time.Second
)

var (
	ErrInvalidEmailCode = errors.New("the code is wrong or has expired")
	ErrInvalidEmailLink = errors.New("the link is wrong or has expired")
	ErrEmailNotVerified = errors.New("verify your email address first")
	// ErrEmailUnavailable means the code could not be stored or sent.
	ErrEmailUnavailable = errors.New("email is not available right now")
)

type emailUserRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*model.User, error)
	UpdateFields(ctx context.Context, lineUserID string, fields map[string]any) error
}

type emailCodeStore interface {
	Save(ctx context.Context, userID uuid.UUID, email, codeHash, linkHash string, ttl time.Duration) error
	ConsumeCode(ctx context.Context, userID uuid.UUID, codeHash string, maxAttempts int) (string, error)
	ConsumeLink(ctx context.Context, userID uuid.UUID, linkHash string) (string, error)
	Delete(ctx context.Context, userID uuid.UUID) error
}

// EmailService lets users prove that an email address is theirs before the app sends to it.
type EmailService struct {
	userRepo emailUserRepository
	codes    emailCodeStore
	sender   EmailSender
	secret   []byte
	baseURL  string
}

// NewEmailService creates an EmailService. secret keys the stored hashes. baseURL is the public
// address of the web app, used in links; when it is empty, emails contain only the code.
func NewEmailService(userRepo emailUserRepository, codes emailCodeStore, sender EmailSender, secret, baseURL string) *EmailService {
	return &EmailService{userRepo: userRepo, codes: codes, sender: sender, secret: []byte(secret), baseURL: baseURL}
}

// RequestVerification emails a link and a code to address; either one verifies it. The user's current address stays in use until the new one
// is verified. It sends before returning, so the user learns at once when it cannot be sent.
func (s *EmailService) RequestVerification(ctx context.Context, userID uuid.UUID, address string) error {
	address = strings.TrimSpace(address)
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	code, err := newEmailCode()
	if err != nil {
		return err
	}
	token, err := newEmailLinkToken(userID)
	if err != nil {
		return err
	}
	if err := s.codes.Save(ctx, userID, address, s.hash(userID, code), s.hash(userID, token), emailVerifyTTL); err != nil {
		return fmt.Errorf("%w: store code: %w", ErrEmailUnavailable, err)
	}

	lang, minutes := user.LanguageCode(), int(emailVerifyTTL.Minutes())
	body := i18n.T(lang, "email_verify_body_code", code, minutes)
	if s.baseURL != "" {
		body = i18n.T(lang, "email_verify_body", s.baseURL+emailLinkPath+token, code, minutes)
	}
	sendCtx, cancel := context.WithTimeout(ctx, emailSendTimeout)
	defer cancel()
	err = s.sender.Send(sendCtx, Email{
		To:      address,
		Subject: i18n.T(lang, "email_verify_subject"),
		Body:    body,
	})
	if err != nil {
		return fmt.Errorf("%w: send code: %w", ErrEmailUnavailable, err)
	}
	return nil
}

// VerifyCode checks the code and, when it is right, saves the address it was sent to.
func (s *EmailService) VerifyCode(ctx context.Context, userID uuid.UUID, code string) (*model.User, error) {
	address, err := s.codes.ConsumeCode(ctx, userID, s.hash(userID, code), maxEmailCodeAttempts)
	if err != nil {
		return nil, fmt.Errorf("%w: check code: %w", ErrEmailUnavailable, err)
	}
	if address == "" {
		return nil, ErrInvalidEmailCode
	}
	return s.setEmail(ctx, userID, address)
}

// VerifyLink does the same for the key in a link. It needs no sign-in, because links often open in
// a browser that is not signed in to LINE; having the key proves the person can read the mailbox.
func (s *EmailService) VerifyLink(ctx context.Context, token string) error {
	userID, ok := emailLinkUser(token)
	if !ok {
		return ErrInvalidEmailLink
	}
	address, err := s.codes.ConsumeLink(ctx, userID, s.hash(userID, token))
	if err != nil {
		return fmt.Errorf("%w: check link: %w", ErrEmailUnavailable, err)
	}
	if address == "" {
		return ErrInvalidEmailLink
	}
	_, err = s.setEmail(ctx, userID, address)
	return err
}

// Remove forgets the user's address and any link and code still waiting to be used.
func (s *EmailService) Remove(ctx context.Context, userID uuid.UUID) (*model.User, error) {
	if err := s.codes.Delete(ctx, userID); err != nil {
		return nil, fmt.Errorf("%w: drop code: %w", ErrEmailUnavailable, err)
	}
	return s.setEmail(ctx, userID, "")
}

func (s *EmailService) setEmail(ctx context.Context, userID uuid.UUID, address string) (*model.User, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err := s.userRepo.UpdateFields(ctx, user.LineUserID, map[string]any{"email": address}); err != nil {
		return nil, err
	}
	return s.userRepo.FindByID(ctx, userID)
}

// hash ties a code or link key to one user. Keyed, because six digits alone are quick to guess
// offline.
func (s *EmailService) hash(userID uuid.UUID, value string) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("email-verify:" + userID.String() + ":" + value))
	return hex.EncodeToString(mac.Sum(nil))
}

func newEmailCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generate code: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// newEmailLinkToken returns a link key: the user's ID, to find the pending address, and a secret.
func newEmailLinkToken(userID uuid.UUID) (string, error) {
	raw := make([]byte, len(userID)+emailLinkSecretBytes)
	copy(raw, userID[:])
	if _, err := rand.Read(raw[len(userID):]); err != nil {
		return "", fmt.Errorf("generate link: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// emailLinkUser reads the user's ID from a link key. The key itself is checked by VerifyLink.
func emailLinkUser(token string) (uuid.UUID, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != len(uuid.UUID{})+emailLinkSecretBytes {
		return uuid.Nil, false
	}
	userID, err := uuid.FromBytes(raw[:len(uuid.UUID{})])
	return userID, err == nil
}
