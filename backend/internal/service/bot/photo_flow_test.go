package bot

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
)

type fakePhotoKeeper struct {
	saved []byte
	err   error
}

func (f *fakePhotoKeeper) Add(_ context.Context, _, _ uuid.UUID, image []byte) (*dto.PhotoItem, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.saved = image
	return &dto.PhotoItem{}, nil
}

func TestKeepReceiptPhoto(t *testing.T) {
	line := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/bot/message/msg-1/content" {
			http.NotFound(w, r) // LINE has deleted the photo
			return
		}
		_, _ = w.Write([]byte("photo"))
	}))
	defer line.Close()
	blob, err := messaging_api.NewMessagingApiBlobAPI("token", messaging_api.WithBlobEndpoint(line.URL))
	if err != nil {
		t.Fatal(err)
	}

	kept, failed := i18n.T("en", "receipt_photo_kept"), i18n.T("en", "receipt_photo_failed")
	for name, tc := range map[string]struct {
		keep      bool
		messageID string
		keeper    PhotoKeeper
		want      string
	}{
		"kept":                {true, "msg-1", &fakePhotoKeeper{}, kept},
		"switched off":        {false, "msg-1", &fakePhotoKeeper{}, ""},
		"no photo storage":    {true, "msg-1", nil, ""},
		"draft without photo": {true, "", &fakePhotoKeeper{}, ""},
		"gone from LINE":      {true, "msg-2", &fakePhotoKeeper{}, failed},
		"storage refuses":     {true, "msg-1", &fakePhotoKeeper{err: errors.New("disk full")}, failed},
	} {
		t.Run(name, func(t *testing.T) {
			svc := &Service{blobAPI: blob, photoKeeper: tc.keeper}
			user := &model.User{ID: testutil.UUID(1), KeepReceiptPhotos: tc.keep}
			if got := svc.keepReceiptPhoto(context.Background(), user, testutil.UUID(2), tc.messageID); got != tc.want {
				t.Errorf("reply line = %q, want %q", got, tc.want)
			}
			if fake, ok := tc.keeper.(*fakePhotoKeeper); ok && tc.want == kept && string(fake.saved) != "photo" {
				t.Errorf("saved %q", fake.saved)
			}
		})
	}
}
