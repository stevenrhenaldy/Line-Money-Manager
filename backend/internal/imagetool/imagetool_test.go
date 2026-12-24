package imagetool

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os/exec"
	"testing"
)

func requireMagick(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("magick"); err != nil {
		t.Skip("ImageMagick 7 is not installed")
	}
}

func testJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 120, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withExif adds EXIF data to a JPEG: a camera name, and an orientation that means "turn me".
func withExif(jpegData []byte, camera string) []byte {
	const headerSize, entrySize = 8, 12
	name := append([]byte(camera), 0)
	nameOffset := uint32(headerSize + 2 + 2*entrySize + 4)
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, headerSize, 0, 2}
	tiff = append(tiff, 0x01, 0x0f, 0, 2) // Make, text
	tiff = binary.BigEndian.AppendUint32(tiff, uint32(len(name)))
	tiff = binary.BigEndian.AppendUint32(tiff, nameOffset)
	tiff = append(tiff, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0) // Orientation 6
	tiff = append(tiff, 0, 0, 0, 0)
	tiff = append(tiff, name...)

	segment := append([]byte("Exif\x00\x00"), tiff...)
	out := append([]byte{}, jpegData[:2]...)
	out = append(out, 0xff, 0xe1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(segment)+2))
	out = append(out, segment...)
	return append(out, jpegData[2:]...)
}

func TestToJPEGTurnsUprightAndDropsHiddenDetails(t *testing.T) {
	requireMagick(t)
	photo := withExif(testJPEG(t, 400, 200), "SecretPhone")
	if !bytes.Contains(photo, []byte("SecretPhone")) {
		t.Fatal("the test photo has no hidden details to remove")
	}

	got, err := NewRunner().ToJPEG(context.Background(), photo)
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != 200 || got.Height != 400 {
		t.Errorf("size = %dx%d, want 200x400: the photo was not turned", got.Width, got.Height)
	}
	for _, hidden := range []string{"SecretPhone", "Exif"} {
		if bytes.Contains(got.Data, []byte(hidden)) {
			t.Errorf("the saved photo still contains %q", hidden)
		}
	}
}

func TestToJPEGShrinks(t *testing.T) {
	requireMagick(t)
	got, err := NewRunner().ToJPEG(context.Background(), testJPEG(t, 1000, 6000))
	if err != nil {
		t.Fatal(err)
	}
	if pixels := got.Width * got.Height; pixels > maxPixels+10_000 || got.Width < 700 {
		t.Errorf("a long receipt became %dx%d", got.Width, got.Height)
	}

	small, err := NewRunner().ToJPEG(context.Background(), testJPEG(t, 300, 100))
	if err != nil {
		t.Fatal(err)
	}
	if small.Width != 300 {
		t.Errorf("a small photo became %dx%d, want it unchanged", small.Width, small.Height)
	}
}

func TestToJPEGRefusesWhatIsNotAPhoto(t *testing.T) {
	ctx := context.Background()
	runner := NewRunner()
	if _, err := runner.ToJPEG(ctx, []byte("<svg xmlns='http://www.w3.org/2000/svg'/>")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("svg: err = %v, want ErrUnsupported", err)
	}
	if _, err := runner.ToJPEG(ctx, nil); !errors.Is(err, ErrUnsupported) {
		t.Errorf("empty: err = %v, want ErrUnsupported", err)
	}
	if _, err := runner.ToJPEG(ctx, make([]byte, MaxBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversized: err = %v, want ErrTooLarge", err)
	}

	requireMagick(t)
	if _, err := runner.ToJPEG(ctx, testJPEG(t, 50, 50)[:40]); !errors.Is(err, ErrUnsupported) {
		t.Errorf("damaged: err = %v, want ErrUnsupported", err)
	}
	// A small file that says it is 60000 x 60000 would need gigabytes to open.
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	bomb := buf.Bytes()
	binary.BigEndian.PutUint32(bomb[16:], 60000)
	binary.BigEndian.PutUint32(bomb[20:], 60000)
	if _, err := runner.ToJPEG(ctx, bomb); !errors.Is(err, ErrUnsupported) {
		t.Errorf("huge dimensions: err = %v, want ErrUnsupported", err)
	}
}

func TestRunWaitsForAFreeSlot(t *testing.T) {
	runner := NewRunner()
	for range maxConcurrent {
		runner.slots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runner.Run(ctx, jpegTimeout, nil, "true"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
