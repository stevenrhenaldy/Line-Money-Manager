package bot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/receipt"
)

// PhotoKeeper keeps a photo with one of the user's transactions.
type PhotoKeeper interface {
	Add(ctx context.Context, userID, transactionID uuid.UUID, image []byte) (*dto.PhotoItem, error)
}

// SetPhotoKeeper wires keeping the photos of scanned receipts.
func (s *Service) SetPhotoKeeper(pk PhotoKeeper) {
	s.photoKeeper = pk
}

// keepReceiptPhoto keeps the photo of a saved receipt and returns the line to add to the reply, or
// "" when there is nothing to say. The transaction is already saved, so a failure is only reported.
//
// Nothing is stored while the bot waits for the user to confirm; the photo is downloaded from LINE
// again here.
func (s *Service) keepReceiptPhoto(ctx context.Context, user *model.User, transactionID uuid.UUID, messageID string) string {
	if s.photoKeeper == nil || !user.KeepReceiptPhotos || messageID == "" {
		return ""
	}
	image, err := s.downloadImage(messageID)
	if err == nil {
		_, err = s.photoKeeper.Add(ctx, user.ID, transactionID, image)
	}
	if err != nil {
		slog.Warn("receipt photo was not kept", "user_id", user.ID, "transaction_id", transactionID, "error", err)
		return i18n.T(user.LanguageCode(), "receipt_photo_failed")
	}
	return i18n.T(user.LanguageCode(), "receipt_photo_kept")
}

// downloadImage loads the image of a LINE message. It reads at most one byte more than a receipt
// may have, so the caller can tell that the image is too large.
func (s *Service) downloadImage(messageID string) ([]byte, error) {
	if s.blobAPI == nil {
		return nil, errors.New("line blob api is not configured")
	}
	resp, err := s.blobAPI.GetMessageContent(messageID)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Body == nil {
		return nil, errors.New("line sent no image")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("line blob get content status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, receipt.MaxReceiptBytes+1))
}
