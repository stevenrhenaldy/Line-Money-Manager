package service

import (
	"bytes"
	"context"
	"errors"
	"strings"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"github.com/wneessen/go-mail"
)

// ErrMailNotConfigured is returned when the server has no SMTP account to send from.
var ErrMailNotConfigured = errors.New("email sending is not configured")

// Email is one plain-text message. Subject and Body must not contain user-written text, because
// it is sent from the app owner's mailbox.
type Email struct {
	To         string
	Subject    string
	Body       string
	Attachment *EmailAttachment
}

type EmailAttachment struct {
	Filename string
	MimeType string
	Data     []byte
}

// EmailSender sends one email. Mailer implements it.
type EmailSender interface {
	Send(ctx context.Context, email Email) error
}

// Mailer sends email through the configured SMTP server.
type Mailer struct {
	cfg *config.Config
}

func NewMailer(cfg *config.Config) *Mailer {
	return &Mailer{cfg: cfg}
}

// Send delivers the email. The recipient's address is masked in any returned error, so it is
// safe to log.
func (m *Mailer) Send(ctx context.Context, email Email) error {
	if err := m.send(ctx, email); err != nil {
		if email.To == "" || !strings.Contains(err.Error(), email.To) {
			return err
		}
		return errors.New(strings.ReplaceAll(err.Error(), email.To, textutil.MaskEmail(email.To)))
	}
	return nil
}

func (m *Mailer) send(ctx context.Context, email Email) error {
	if m.cfg.SMTPHost == "" || m.cfg.SMTPUser == "" {
		return ErrMailNotConfigured
	}

	msg := mail.NewMsg()
	from := m.cfg.SMTPFrom
	if from == "" {
		from = m.cfg.SMTPUser
	}
	if err := msg.From(from); err != nil {
		return err
	}
	if err := msg.To(email.To); err != nil {
		return err
	}
	msg.Subject(email.Subject)
	msg.SetBodyString(mail.TypeTextPlain, email.Body)
	if a := email.Attachment; a != nil {
		if err := msg.AttachReader(a.Filename, bytes.NewReader(a.Data), mail.WithFileContentType(mail.ContentType(a.MimeType))); err != nil {
			return err
		}
	}

	client, err := mail.NewClient(
		m.cfg.SMTPHost,
		mail.WithPort(m.cfg.SMTPPort),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithUsername(m.cfg.SMTPUser),
		mail.WithPassword(m.cfg.SMTPPassword),
		// Mandatory TLS so the mailbox password and the export are never sent in plain text.
		mail.WithTLSPortPolicy(mail.TLSMandatory),
	)
	if err != nil {
		return err
	}
	return client.DialAndSendWithContext(ctx, msg)
}
