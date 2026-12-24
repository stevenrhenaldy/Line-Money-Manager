// Package imagetool runs the outside programs that open images users send, with one set of limits
// for all of them.
package imagetool

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"
)

const (
	// MaxBytes is the largest image the app accepts (8 MiB).
	MaxBytes = 8 << 20
	// maxConcurrent bounds how much memory all image programs can use at once.
	maxConcurrent = 2

	jpegTimeout = 15 * time.Second
	// maxPixels is about 2000 x 1500. It limits the area and not the longest side, so that the
	// small print of a long receipt stays readable.
	maxPixels = 3_000_000
)

var (
	ErrTooLarge    = errors.New("image is larger than 8 MiB")
	ErrUnsupported = errors.New("image must be a JPEG, PNG or WebP")
)

// magickLimits caps what ImageMagick, which zbarimg also uses to open images, may use. A tiny
// file can declare huge dimensions and need gigabytes once decoded; over a limit it fails to open.
// 512 MiB fits photos of about 33 megapixels.
var magickLimits = []string{
	"MAGICK_WIDTH_LIMIT=16KP",
	"MAGICK_HEIGHT_LIMIT=16KP",
	"MAGICK_MEMORY_LIMIT=512MiB",
	"MAGICK_MAP_LIMIT=0",
	"MAGICK_DISK_LIMIT=0",
	"MAGICK_THREAD_LIMIT=1",
}

// Format checks an image by its content, never by its file name, and returns the name ImageMagick
// has for its type. Naming it keeps ImageMagick from picking one of its many other formats.
func Format(image []byte) (string, error) {
	if len(image) > MaxBytes {
		return "", ErrTooLarge
	}
	switch http.DetectContentType(image) {
	case "image/jpeg":
		return "jpeg", nil
	case "image/png":
		return "png", nil
	case "image/webp":
		return "webp", nil
	default:
		return "", ErrUnsupported
	}
}

// Runner starts image programs. All parts of the app share one, so they share its limits.
type Runner struct {
	slots chan struct{}
}

func NewRunner() *Runner {
	return &Runner{slots: make(chan struct{}, maxConcurrent)}
}

// Run waits for a free slot, then runs a program and returns what it prints.
func (r *Runner) Run(ctx context.Context, timeout time.Duration, stdin io.Reader, name string, args ...string) ([]byte, error) {
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, name, args...)
	cmd.Stdin = stdin
	// Only what it needs: a program that reads untrusted images must not see the app's secrets.
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, magickLimits...)
	out, err := cmd.Output()
	if err != nil && cmdCtx.Err() != nil {
		// Stopped for taking too long, which says nothing about the image.
		return nil, cmdCtx.Err()
	}
	return out, err
}

// JPEG is a photo that is safe to keep.
type JPEG struct {
	Data   []byte
	Width  int
	Height int
}

// ToJPEG rewrites an image as an upright JPEG of a bounded size. Rewriting drops everything that is
// not the picture itself, such as the position it was taken at and the phone model.
func (r *Runner) ToJPEG(ctx context.Context, image []byte) (*JPEG, error) {
	format, err := Format(image)
	if err != nil {
		return nil, err
	}
	out, err := r.Run(ctx, jpegTimeout, bytes.NewReader(image), "magick",
		format+":-[0]",
		"-auto-orient",
		"-resize", fmt.Sprintf("%d@>", maxPixels),
		"-background", "white", "-alpha", "remove", "-alpha", "off",
		"-colorspace", "sRGB",
		"-strip",
		"-quality", "82",
		"jpeg:-",
	)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// It looked like an image, but it is damaged or too large to open.
			return nil, ErrUnsupported
		}
		return nil, fmt.Errorf("rewrite photo: %w", err)
	}
	size, err := jpeg.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		return nil, fmt.Errorf("read rewritten photo: %w", err)
	}
	return &JPEG{Data: out, Width: size.Width, Height: size.Height}, nil
}
