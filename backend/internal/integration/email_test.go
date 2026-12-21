//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

// recordingSender keeps emails instead of sending them.
type recordingSender struct {
	mu   sync.Mutex
	sent []service.Email
}

func (r *recordingSender) Send(_ context.Context, email service.Email) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, email)
	return nil
}

func (r *recordingSender) last(t *testing.T) service.Email {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.sent) == 0 {
		t.Fatal("no email was sent")
	}
	return r.sent[len(r.sent)-1]
}

func (r *recordingSender) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.sent)
}

var (
	emailCodePattern = regexp.MustCompile(`[:：] ?(\d{6})\b`)
	emailLinkPattern = regexp.MustCompile(`https://money\.example\.com/#/verify-email\?token=(\S+)`)
)

// lastMatch returns what the pattern's group matched in the last email.
func (r *recordingSender) lastMatch(t *testing.T, pattern *regexp.Regexp) string {
	t.Helper()
	m := pattern.FindStringSubmatch(r.last(t).Body)
	if m == nil {
		t.Fatalf("%v not found in the last email", pattern)
	}
	return m[1]
}

// otherCode returns a six-digit code that is not code.
func otherCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func assertVerifiedEmailExport(t *testing.T, router *gin.Engine, exportSvc *service.ExportService, sender *recordingSender, jwt1, jwt2 string) {
	t.Helper()
	const (
		emailPath   = "/api/v1/auth/me/email"
		verifyPath  = "/api/v1/auth/me/email/verify"
		confirmPath = "/api/v1/auth/email/confirm"
		exportPath  = "/api/v1/export"
	)

	expect := func(method, path, jwt string, body any, want int) string {
		t.Helper()
		rec := doJSONRequest(t, router, method, path, jwt, body)
		if rec.Code != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.String()
	}

	// No verified address: refused, even when an old app version still sends one.
	expect(http.MethodPost, exportPath, jwt1, map[string]string{"email": "victim@example.com"}, http.StatusBadRequest)
	expect(http.MethodPost, emailPath, jwt1, dto.RequestEmailVerificationRequest{Email: "not-an-address"}, http.StatusBadRequest)
	if n := sender.count(); n != 0 {
		t.Fatalf("%d emails sent before any address was given", n)
	}

	// Five wrong guesses end a code, so the right one no longer works.
	expect(http.MethodPost, emailPath, jwt1, dto.RequestEmailVerificationRequest{Email: "one@example.com"}, http.StatusAccepted)
	code := sender.lastMatch(t, emailCodePattern)
	for range 5 {
		expect(http.MethodPost, verifyPath, jwt1, dto.VerifyEmailCodeRequest{Code: otherCode(code)}, http.StatusBadRequest)
	}
	expect(http.MethodPost, verifyPath, jwt1, dto.VerifyEmailCodeRequest{Code: code}, http.StatusBadRequest)

	// A fresh code works for its own user only, and once.
	expect(http.MethodPost, emailPath, jwt1, dto.RequestEmailVerificationRequest{Email: "one@example.com"}, http.StatusAccepted)
	code = sender.lastMatch(t, emailCodePattern)
	expect(http.MethodPost, verifyPath, jwt2, dto.VerifyEmailCodeRequest{Code: code}, http.StatusBadRequest)
	var profile dto.AuthUserResponse
	if err := json.Unmarshal([]byte(expect(http.MethodPost, verifyPath, jwt1, dto.VerifyEmailCodeRequest{Code: code}, http.StatusOK)), &profile); err != nil || profile.Email != "one@example.com" {
		t.Fatalf("verified profile = %+v, %v", profile, err)
	}
	expect(http.MethodPost, verifyPath, jwt1, dto.VerifyEmailCodeRequest{Code: code}, http.StatusBadRequest)

	// The export goes to the verified address, whatever the request says.
	expect(http.MethodPost, exportPath, jwt1, map[string]string{"email": "victim@example.com", "format": "csv"}, http.StatusAccepted)
	exportSvc.Wait()
	mail := sender.last(t)
	if mail.To != "one@example.com" || mail.Attachment == nil || !strings.HasSuffix(mail.Attachment.Filename, ".csv") || len(mail.Attachment.Data) == 0 {
		t.Fatalf("export email to %q, attachment %+v", mail.To, mail.Attachment)
	}

	// Removing the address stops exports by email again.
	expect(http.MethodDelete, emailPath, jwt1, nil, http.StatusOK)
	expect(http.MethodPost, exportPath, jwt1, map[string]string{"format": "csv"}, http.StatusBadRequest)

	// The link works without signing in, once, and ends the code too. Wrong keys do not use it up.
	expect(http.MethodPost, emailPath, jwt1, dto.RequestEmailVerificationRequest{Email: "link@example.com"}, http.StatusAccepted)
	token, code := sender.lastMatch(t, emailLinkPattern), sender.lastMatch(t, emailCodePattern)
	for range 6 {
		expect(http.MethodPost, confirmPath, "", dto.ConfirmEmailLinkRequest{Token: token[:len(token)-3] + "AAA"}, http.StatusBadRequest)
	}
	expect(http.MethodPost, confirmPath, "", dto.ConfirmEmailLinkRequest{Token: token}, http.StatusOK)
	expect(http.MethodPost, confirmPath, "", dto.ConfirmEmailLinkRequest{Token: token}, http.StatusBadRequest)
	expect(http.MethodPost, verifyPath, jwt1, dto.VerifyEmailCodeRequest{Code: code}, http.StatusBadRequest)
	if me := expect(http.MethodGet, "/api/v1/auth/me", jwt1, nil, http.StatusOK); !strings.Contains(me, `"email":"link@example.com"`) {
		t.Fatalf("profile after the link = %s", me)
	}

	// That was the fourth request in 15 minutes, counting the malformed one. The sixth is refused.
	expect(http.MethodPost, emailPath, jwt1, dto.RequestEmailVerificationRequest{Email: "one@example.com"}, http.StatusAccepted)
	expect(http.MethodPost, emailPath, jwt1, dto.RequestEmailVerificationRequest{Email: "one@example.com"}, http.StatusTooManyRequests)
}
