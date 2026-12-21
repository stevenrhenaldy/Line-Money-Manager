package service

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

type fakeEmailUsers map[uuid.UUID]*model.User

func (f fakeEmailUsers) FindByID(_ context.Context, id uuid.UUID) (*model.User, error) {
	return f[id], nil
}

func (f fakeEmailUsers) UpdateFields(_ context.Context, lineUserID string, fields map[string]any) error {
	for _, u := range f {
		if u.LineUserID == lineUserID {
			u.Email = fields["email"].(string)
		}
	}
	return nil
}

// fakeEmailCodes keeps one pending address per user and accepts only the exact hash.
type fakeEmailCodes struct {
	email, code, link map[uuid.UUID]string
	err               error
}

func (f *fakeEmailCodes) Save(_ context.Context, id uuid.UUID, email, code, link string, _ time.Duration) error {
	if f.err != nil {
		return f.err
	}
	f.email[id], f.code[id], f.link[id] = email, code, link
	return nil
}

func (f *fakeEmailCodes) ConsumeCode(_ context.Context, id uuid.UUID, hash string, _ int) (string, error) {
	return f.consume(id, f.code[id] == hash)
}

func (f *fakeEmailCodes) ConsumeLink(_ context.Context, id uuid.UUID, hash string) (string, error) {
	return f.consume(id, f.link[id] == hash)
}

func (f *fakeEmailCodes) consume(id uuid.UUID, match bool) (string, error) {
	if f.err != nil || !match {
		return "", f.err
	}
	email := f.email[id]
	return email, f.Delete(context.Background(), id)
}

func (f *fakeEmailCodes) Delete(_ context.Context, id uuid.UUID) error {
	delete(f.email, id)
	delete(f.code, id)
	delete(f.link, id)
	return f.err
}

type fakeSender struct {
	sent []Email
	err  error
}

func (f *fakeSender) Send(_ context.Context, email Email) error {
	f.sent = append(f.sent, email)
	return f.err
}

var (
	sixDigits = regexp.MustCompile(`: (\d{6})\b`)
	linkToken = regexp.MustCompile(`https://money\.example\.com/#/verify-email\?token=(\S+)`)
)

// firstGroup returns what the pattern's group matched, failing the test if nothing did.
func firstGroup(t *testing.T, pattern *regexp.Regexp, text string) string {
	t.Helper()
	m := pattern.FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("%v not found in %q", pattern, text)
	}
	return m[1]
}

func newTestEmailService() (*EmailService, fakeEmailUsers, *fakeEmailCodes, *fakeSender) {
	users := fakeEmailUsers{
		testutil.UUID(1): {ID: testutil.UUID(1), LineUserID: "U1", DisplayName: "Click http://evil.example", Email: "old@example.com"},
		testutil.UUID(2): {ID: testutil.UUID(2), LineUserID: "U2"},
	}
	codes := &fakeEmailCodes{email: map[uuid.UUID]string{}, code: map[uuid.UUID]string{}, link: map[uuid.UUID]string{}}
	sender := &fakeSender{}
	return NewEmailService(users, codes, sender, "test-secret", "https://money.example.com"), users, codes, sender
}

func TestEmailServiceVerifiesBeforeSaving(t *testing.T) {
	ctx := context.Background()
	svc, users, codes, sender := newTestEmailService()
	u1, u2 := testutil.UUID(1), testutil.UUID(2)

	if err := svc.RequestVerification(ctx, u1, " new@example.com "); err != nil {
		t.Fatalf("RequestVerification: %v", err)
	}
	if users[u1].Email != "old@example.com" {
		t.Fatalf("address changed before it was verified: %q", users[u1].Email)
	}
	mail := sender.sent[0]
	if mail.To != "new@example.com" {
		t.Fatalf("code sent to %q", mail.To)
	}
	if strings.Contains(mail.Subject+mail.Body, "evil") {
		t.Fatal("the email contains text the user wrote")
	}
	code, token := firstGroup(t, sixDigits, mail.Body), firstGroup(t, linkToken, mail.Body)
	if strings.Contains(codes.code[u1], code) || strings.Contains(codes.link[u1], token) {
		t.Fatal("the code or link is stored in plain text")
	}

	wrong := "000000"
	if code == wrong {
		wrong = "000001"
	}
	if _, err := svc.VerifyCode(ctx, u1, wrong); !errors.Is(err, ErrInvalidEmailCode) {
		t.Fatalf("wrong code: err = %v", err)
	}
	if _, err := svc.VerifyCode(ctx, u2, code); !errors.Is(err, ErrInvalidEmailCode) {
		t.Fatalf("another user's code: err = %v", err)
	}

	user, err := svc.VerifyCode(ctx, u1, code)
	if err != nil || user.Email != "new@example.com" {
		t.Fatalf("VerifyCode = %+v, %v", user, err)
	}
	if _, err := svc.VerifyCode(ctx, u1, code); !errors.Is(err, ErrInvalidEmailCode) {
		t.Fatalf("code worked twice: err = %v", err)
	}
	if err := svc.VerifyLink(ctx, token); !errors.Is(err, ErrInvalidEmailLink) {
		t.Fatalf("link worked after the code was used: err = %v", err)
	}

	if user, err = svc.Remove(ctx, u1); err != nil || user.Email != "" {
		t.Fatalf("Remove = %+v, %v", user, err)
	}
}

func TestEmailServiceVerifiesByLink(t *testing.T) {
	ctx := context.Background()
	svc, users, _, sender := newTestEmailService()
	u1, u2 := testutil.UUID(1), testutil.UUID(2)

	if err := svc.RequestVerification(ctx, u1, "new@example.com"); err != nil {
		t.Fatalf("RequestVerification: %v", err)
	}
	body := sender.sent[0].Body
	code, token := firstGroup(t, sixDigits, body), firstGroup(t, linkToken, body)

	// The same secret with another user's ID in front, and other broken keys.
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	copy(raw, u2[:])
	for _, bad := range []string{"", "x", "!!!", token[:len(token)-4], base64.RawURLEncoding.EncodeToString(raw)} {
		if err := svc.VerifyLink(ctx, bad); !errors.Is(err, ErrInvalidEmailLink) {
			t.Fatalf("VerifyLink(%q): err = %v", bad, err)
		}
	}
	if users[u1].Email != "old@example.com" || users[u2].Email != "" {
		t.Fatalf("a bad link changed an address: %q, %q", users[u1].Email, users[u2].Email)
	}

	if err := svc.VerifyLink(ctx, token); err != nil {
		t.Fatalf("VerifyLink: %v", err)
	}
	if users[u1].Email != "new@example.com" {
		t.Fatalf("address after the link = %q", users[u1].Email)
	}
	if err := svc.VerifyLink(ctx, token); !errors.Is(err, ErrInvalidEmailLink) {
		t.Fatalf("link worked twice: err = %v", err)
	}
	if _, err := svc.VerifyCode(ctx, u1, code); !errors.Is(err, ErrInvalidEmailCode) {
		t.Fatalf("code worked after the link was used: err = %v", err)
	}
}

func TestEmailServiceWithoutBaseURLSendsOnlyTheCode(t *testing.T) {
	svc, _, _, sender := newTestEmailService()
	svc.baseURL = ""
	if err := svc.RequestVerification(context.Background(), testutil.UUID(1), "new@example.com"); err != nil {
		t.Fatalf("RequestVerification: %v", err)
	}
	if body := sender.sent[0].Body; strings.Contains(body, "verify-email") || strings.Contains(body, "%!") {
		t.Fatalf("unexpected body: %q", body)
	}
}

func TestEmailServiceReportsUnavailable(t *testing.T) {
	ctx := context.Background()

	svc, _, _, sender := newTestEmailService()
	sender.err = errors.New("smtp down")
	if err := svc.RequestVerification(ctx, testutil.UUID(1), "a@example.com"); !errors.Is(err, ErrEmailUnavailable) {
		t.Fatalf("send failure: err = %v", err)
	}

	svc, _, codes, sender := newTestEmailService()
	codes.err = errors.New("redis down")
	if err := svc.RequestVerification(ctx, testutil.UUID(1), "a@example.com"); !errors.Is(err, ErrEmailUnavailable) {
		t.Fatalf("store failure: err = %v", err)
	}
	if len(sender.sent) != 0 {
		t.Fatal("sent a code that could not be stored")
	}
	if _, err := svc.VerifyCode(ctx, testutil.UUID(1), "123456"); !errors.Is(err, ErrEmailUnavailable) {
		t.Fatalf("verify without storage: err = %v", err)
	}
}

func TestMailerErrors(t *testing.T) {
	ctx := context.Background()
	if err := NewMailer(&config.Config{}).Send(ctx, Email{To: "a@example.com"}); !errors.Is(err, ErrMailNotConfigured) {
		t.Fatalf("err = %v, want ErrMailNotConfigured", err)
	}

	mailer := NewMailer(&config.Config{SMTPHost: "localhost", SMTPPort: 587, SMTPUser: "me@example.com"})
	err := mailer.Send(ctx, Email{To: "not-an-address"})
	if err == nil || strings.Contains(err.Error(), "not-an-address") {
		t.Fatalf("err = %v, want an error without the address", err)
	}
}
