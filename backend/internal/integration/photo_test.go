//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/imagetool"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
)

// keepAsIs stands in for ImageMagick, which package imagetool tests on its own.
type keepAsIs struct{}

func (keepAsIs) ToJPEG(_ context.Context, image []byte) (*imagetool.JPEG, error) {
	if _, err := imagetool.Format(image); err != nil {
		return nil, err
	}
	return &imagetool.JPEG{Data: image, Width: 4, Height: 3}, nil
}

var tinyJPEG = []byte("\xff\xd8\xff\xe0 a photo")

func (e *undoEnv) upload(token string, transactionID uuid.UUID, image []byte) *httptest.ResponseRecorder {
	e.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "../../evil.sh")
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := part.Write(image); err != nil {
		e.t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		e.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/transactions/"+transactionID.String()+"/photos", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func (e *undoEnv) addPhoto(transactionID uuid.UUID) uuid.UUID {
	e.t.Helper()
	rec := e.upload(e.ownerJWT, transactionID, tinyJPEG)
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("upload = %d: %s", rec.Code, rec.Body.String())
	}
	var item dto.PhotoItem
	if err := json.Unmarshal(rec.Body.Bytes(), &item); err != nil {
		e.t.Fatal(err)
	}
	return item.ID
}

func (e *undoEnv) photoFile(photoID uuid.UUID) string {
	return filepath.Join(e.photoDir, e.owner.ID.String(), photoID.String()+".jpg")
}

func (e *undoEnv) expectFile(photoID uuid.UUID, want bool) {
	e.t.Helper()
	if _, err := os.Stat(e.photoFile(photoID)); (err == nil) != want {
		e.t.Fatalf("photo file exists = %v, want %v", err == nil, want)
	}
}

func TestPhotosBelongToTheirOwner(t *testing.T) {
	e := newUndoEnv(t)
	lunch := e.add("Lunch", 100, &e.food, true)
	photo := e.addPhoto(lunch)
	e.expectFile(photo, true)
	list, image := "/transactions/"+lunch.String()+"/photos", "/photos/"+photo.String()

	if rec := e.upload(e.strangerJWT, lunch, tinyJPEG); rec.Code != http.StatusNotFound {
		t.Errorf("a stranger's upload = %d, want 404", rec.Code)
	}
	var photos dto.PhotoListResponse
	e.call(http.MethodGet, list, e.strangerJWT, nil, http.StatusOK, &photos)
	if len(photos.Photos) != 0 {
		t.Error("a stranger can list the photos")
	}
	e.call(http.MethodGet, image, e.strangerJWT, nil, http.StatusNotFound, nil)
	e.call(http.MethodDelete, image, e.strangerJWT, nil, http.StatusNotFound, nil)
	e.call(http.MethodGet, image, "", nil, http.StatusUnauthorized, nil)

	rec := doJSONRequest(t, e.router, http.MethodGet, "/api/v1"+image, e.ownerJWT, nil)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), tinyJPEG) {
		t.Fatalf("the owner's photo = %d, %d bytes", rec.Code, rec.Body.Len())
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Errorf("Content-Type = %q", got)
	}

	var month dto.MonthlyTransactionsResponse
	e.call(http.MethodGet, "/transactions", e.ownerJWT, nil, http.StatusOK, &month)
	if len(month.Days) != 1 || !month.Days[0].Items[0].HasPhoto {
		t.Error("the list does not show that the transaction has a photo")
	}

	e.call(http.MethodDelete, image, e.ownerJWT, nil, http.StatusNoContent, nil)
	e.call(http.MethodGet, image, e.ownerJWT, nil, http.StatusNotFound, nil)
	e.expectFile(photo, false)
}

func TestPhotoLimits(t *testing.T) {
	e := newUndoEnv(t)
	lunch := e.add("Lunch", 100, &e.food, true)
	if rec := e.upload(e.ownerJWT, lunch, []byte("<svg/>")); rec.Code != http.StatusBadRequest {
		t.Errorf("a file that is no photo = %d, want 400", rec.Code)
	}
	if rec := e.upload(e.ownerJWT, lunch, make([]byte, imagetool.MaxBytes+1)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("an oversized photo = %d, want 413", rec.Code)
	}

	// Photos sent at the same moment cannot slip past the limit.
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { e.upload(e.ownerJWT, lunch, tinyJPEG) })
	}
	wg.Wait()
	var photos dto.PhotoListResponse
	e.call(http.MethodGet, "/transactions/"+lunch.String()+"/photos", e.ownerJWT, nil, http.StatusOK, &photos)
	if len(photos.Photos) != repository.MaxPhotosPerTransaction {
		t.Fatalf("the transaction has %d photos, want %d", len(photos.Photos), repository.MaxPhotosPerTransaction)
	}
	if files, err := os.ReadDir(filepath.Join(e.photoDir, e.owner.ID.String())); err != nil || len(files) != len(photos.Photos) {
		t.Fatalf("%d files were left, want %d (%v)", len(files), len(photos.Photos), err)
	}

	many := make([]model.TransactionPhoto, repository.MaxPhotosPerUser-len(photos.Photos))
	for i := range many {
		many[i] = model.TransactionPhoto{UserID: e.owner.ID, TransactionID: lunch}
	}
	if err := e.db.Create(&many).Error; err != nil {
		t.Fatal(err)
	}
	if rec := e.upload(e.ownerJWT, e.add("Taxi", 50, &e.travel, true), tinyJPEG); rec.Code != http.StatusBadRequest {
		t.Errorf("photo 501 of a user = %d, want 400", rec.Code)
	}
}

func TestPhotosFollowTheirTransaction(t *testing.T) {
	e := newUndoEnv(t)
	ctx := context.Background()
	lunch := e.add("Lunch", 100, &e.food, true)
	photo := e.addPhoto(lunch)
	ids := map[string]any{"ids": []uuid.UUID{lunch}}
	later := time.Now().Add(2 * time.Hour)
	cleanUp := func(want int) {
		t.Helper()
		if n, err := e.photos.CleanUp(ctx, later, false); err != nil || n != want {
			t.Fatalf("cleanup removed %d files, want %d (%v)", n, want, err)
		}
	}

	// Trash keeps the photo, so restoring the transaction brings it back.
	e.call(http.MethodPost, "/transactions/bulk-delete", e.ownerJWT, ids, http.StatusOK, nil)
	cleanUp(0)
	e.call(http.MethodPost, "/transactions/trash/restore", e.ownerJWT, ids, http.StatusOK, nil)
	e.call(http.MethodGet, "/photos/"+photo.String(), e.ownerJWT, nil, http.StatusOK, nil)

	// Once the transaction is gone for good, the photo cannot be opened and its file goes too.
	e.call(http.MethodPost, "/transactions/bulk-delete", e.ownerJWT, ids, http.StatusOK, nil)
	e.call(http.MethodDelete, "/transactions/trash", e.ownerJWT, nil, http.StatusOK, nil)
	e.call(http.MethodGet, "/photos/"+photo.String(), e.ownerJWT, nil, http.StatusNotFound, nil)
	e.expectFile(photo, false)

	// A file left without a record goes with the cleanup, but not while it may still be being saved.
	photo = e.addPhoto(e.add("Tea", 30, &e.food, true))
	if err := e.db.Exec("DELETE FROM transaction_photos").Error; err != nil {
		t.Fatal(err)
	}
	if n, err := e.photos.CleanUp(ctx, time.Now(), false); err != nil || n != 0 {
		t.Fatalf("cleanup removed %d files that may still be in the middle of being saved (%v)", n, err)
	}
	cleanUp(1)
	e.expectFile(photo, false)

	// Deleting the account removes the files at once.
	photo = e.addPhoto(e.add("Taxi", 50, &e.travel, true))
	e.call(http.MethodDelete, "/auth/me", e.ownerJWT, nil, http.StatusOK, nil)
	e.expectFile(photo, false)
}

// Deleting most of one's photos is normal, so it must not look like a broken database, which stops
// the cleanup.
func TestEmptyingTrashRemovesAllItsPhotos(t *testing.T) {
	e := newUndoEnv(t)
	kept := e.add("Kept", 100, &e.food, true)
	keptPhoto := e.addPhoto(kept)
	var trashed, photos []uuid.UUID
	for range 8 {
		id := e.add("Lunch", 100, &e.food, true)
		trashed = append(trashed, id)
		for range 3 {
			photos = append(photos, e.addPhoto(id))
		}
	}
	e.call(http.MethodPost, "/transactions/bulk-delete", e.ownerJWT, map[string]any{"ids": trashed}, http.StatusOK, nil)
	e.call(http.MethodDelete, "/transactions/trash", e.strangerJWT, nil, http.StatusOK, nil)
	e.expectFile(photos[0], true)

	e.call(http.MethodDelete, "/transactions/trash/"+trashed[0].String(), e.ownerJWT, nil, http.StatusNoContent, nil)
	for i, photo := range photos {
		e.expectFile(photo, i >= 3)
	}
	if n, err := e.trash.PurgeExpired(context.Background(), time.Now().Add(service.TransactionTrashRetention+time.Hour)); err != nil || n != 7 {
		t.Fatalf("purged %d transactions, want 7 (%v)", n, err)
	}
	for _, photo := range photos {
		e.expectFile(photo, false)
	}
	e.expectFile(keptPhoto, true)
}

func TestPhotoCleanupStopsWhenMostFilesHaveNoRecord(t *testing.T) {
	e := newUndoEnv(t)
	for range 7 {
		transaction := e.add("Lunch", 100, &e.food, true)
		for range 3 {
			e.addPhoto(transaction)
		}
	}
	// As after restoring an old database backup.
	if err := e.db.Exec("DELETE FROM transaction_photos").Error; err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(2 * time.Hour)
	if n, err := e.photos.CleanUp(context.Background(), later, false); !errors.Is(err, service.ErrTooManyOrphanPhotos) || n != 0 {
		t.Fatalf("cleanup removed %d files, err = %v", n, err)
	}
	if n, err := e.photos.CleanUp(context.Background(), later, true); err != nil || n != 21 {
		t.Fatalf("forced cleanup removed %d files, want 21 (%v)", n, err)
	}
}

func TestReceiptPhotoSetting(t *testing.T) {
	e := newUndoEnv(t)
	var me dto.AuthUserResponse
	e.call(http.MethodGet, "/auth/me", e.ownerJWT, nil, http.StatusOK, &me)
	if !me.PhotosEnabled || !me.KeepReceiptPhotos {
		t.Fatalf("receipt photos must be kept by default: %+v", me)
	}
	e.call(http.MethodPut, "/auth/me/receipt-photos", e.ownerJWT, map[string]any{}, http.StatusBadRequest, nil)
	e.call(http.MethodPut, "/auth/me/receipt-photos", e.ownerJWT, map[string]any{"keep": false}, http.StatusOK, nil)
	e.call(http.MethodGet, "/auth/me", e.ownerJWT, nil, http.StatusOK, &me)
	if me.KeepReceiptPhotos {
		t.Fatal("the setting was not saved")
	}
}
