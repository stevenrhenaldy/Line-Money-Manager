package bot

import (
	"context"
	"testing"

	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

func TestHandleUnfollowPreservesUser(t *testing.T) {
	// With userRepo nil, any attempt to delete the user on unfollow/block would panic.
	svc := &Service{}
	err := svc.handleUnfollow(context.Background(), webhook.UnfollowEvent{
		Source: webhook.UserSource{UserId: "U_preserve_me"},
	})
	if err != nil {
		t.Fatalf("handleUnfollow returned error: %v", err)
	}
}
