package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
)

type lineReply struct {
	status int
	body   string
}

func (r lineReply) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: r.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(r.body))}, nil
}

func TestVerifyLineIDToken(t *testing.T) {
	tests := []struct {
		name        string
		reply       lineReply
		wantSub     string
		wantInvalid bool
	}{
		{"valid", lineReply{200, `{"sub":"U1"}`}, "U1", false},
		{"expired", lineReply{400, `{"error":"invalid_request","error_description":"IdToken expired."}`}, "", true},
		{"no user", lineReply{200, `{}`}, "", true},
		// The app must not start a new login because LINE is down.
		{"line is down", lineReply{503, `unavailable`}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewAuthService(&config.Config{}, nil)
			svc.httpClient = &http.Client{Transport: tt.reply}
			got, err := svc.verifyLineIDToken(context.Background(), "token")
			if tt.wantSub != "" {
				if err != nil || got.Sub != tt.wantSub {
					t.Fatalf("got %v, %v", got, err)
				}
				return
			}
			if err == nil || errors.Is(err, ErrInvalidLiffToken) != tt.wantInvalid {
				t.Fatalf("err = %v, want invalid token: %v", err, tt.wantInvalid)
			}
		})
	}
}
