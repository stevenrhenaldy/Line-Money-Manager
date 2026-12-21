package receipt

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	zbarTimeout = 5 * time.Second
	// maxConcurrentDecodes bounds how much memory decoding can use at once.
	maxConcurrentDecodes = 2
)

// imageMagickLimits caps what ImageMagick, which zbarimg uses to open images, may use. A tiny
// file can declare huge dimensions and need gigabytes once decoded; over a limit it fails to open.
// 512 MiB fits photos of about 33 megapixels. Larger ones go on to the Gemini fallback.
var imageMagickLimits = []string{
	"MAGICK_WIDTH_LIMIT=16KP",
	"MAGICK_HEIGHT_LIMIT=16KP",
	"MAGICK_MEMORY_LIMIT=512MiB",
	"MAGICK_MAP_LIMIT=0",
	"MAGICK_DISK_LIMIT=0",
	"MAGICK_THREAD_LIMIT=1",
}

// imageMagickFormats names the decoder for each accepted type, so ImageMagick never picks one of
// its many other formats by itself.
var imageMagickFormats = map[string]string{
	"image/jpeg": "jpeg",
	"image/png":  "png",
	"image/webp": "webp",
}

// QRDecoder extracts QR code payloads from raw image bytes.
type QRDecoder interface {
	Decode(ctx context.Context, imageBytes []byte) ([]string, error)
}

// ZBarDecoder decodes QR codes from images by shelling out to zbarimg.
type ZBarDecoder struct {
	slots chan struct{}
}

// NewZBarDecoder creates a new ZBarDecoder.
func NewZBarDecoder() *ZBarDecoder {
	return &ZBarDecoder{slots: make(chan struct{}, maxConcurrentDecodes)}
}

// Decode validates the image bytes, writes them to a temporary file, and invokes zbarimg.
// If zbarimg is not installed or finds no QR codes (exit code 4), it returns (nil, nil).
func (d *ZBarDecoder) Decode(ctx context.Context, imageBytes []byte) ([]string, error) {
	mimeType, err := validateReceiptImage(imageBytes)
	if err != nil {
		return nil, err
	}

	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	tmpFile, err := os.CreateTemp("", "lmm-receipt-*")
	if err != nil {
		return nil, fmt.Errorf("create temp receipt file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(imageBytes); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("write temp receipt file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return nil, fmt.Errorf("close temp receipt file: %w", err)
	}

	cmdCtx, cancel := context.WithTimeout(ctx, zbarTimeout)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, "zbarimg", "--quiet", "--raw", "-Sdisable", "-Sqrcode.enable", imageMagickFormats[mimeType]+":"+tmpPath)
	// Only what it needs: a program that reads untrusted images must not see the app's secrets.
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, imageMagickLimits...)
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, nil
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 4 {
			return nil, nil
		}
		return nil, fmt.Errorf("zbarimg failed: %w", err)
	}

	rawLines := strings.Split(string(out), "\n")
	lines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	return lines, nil
}

func validateReceiptImage(imageBytes []byte) (string, error) {
	if len(imageBytes) > MaxReceiptBytes {
		return "", ErrReceiptTooLarge
	}
	if len(imageBytes) == 0 {
		return "", ErrUnsupportedImage
	}

	mimeType := http.DetectContentType(imageBytes)
	switch mimeType {
	case "image/jpeg", "image/png", "image/webp":
		return mimeType, nil
	default:
		return "", ErrUnsupportedImage
	}
}
