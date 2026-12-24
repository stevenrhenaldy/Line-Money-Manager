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

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/imagetool"
)

const zbarTimeout = 5 * time.Second

// QRDecoder extracts QR code payloads from raw image bytes.
type QRDecoder interface {
	Decode(ctx context.Context, imageBytes []byte) ([]string, error)
}

// ZBarDecoder decodes QR codes from images by shelling out to zbarimg.
type ZBarDecoder struct {
	tools *imagetool.Runner
}

// NewZBarDecoder creates a new ZBarDecoder.
func NewZBarDecoder(tools *imagetool.Runner) *ZBarDecoder {
	return &ZBarDecoder{tools: tools}
}

// Decode validates the image bytes, writes them to a temporary file, and invokes zbarimg.
// If zbarimg is not installed or finds no QR codes (exit code 4), it returns (nil, nil).
func (d *ZBarDecoder) Decode(ctx context.Context, imageBytes []byte) ([]string, error) {
	if _, err := validateReceiptImage(imageBytes); err != nil {
		return nil, err
	}
	format, err := imagetool.Format(imageBytes)
	if err != nil {
		return nil, err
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

	out, err := d.tools.Run(ctx, zbarTimeout, nil, "zbarimg", "--quiet", "--raw", "-Sdisable", "-Sqrcode.enable", format+":"+tmpPath)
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
