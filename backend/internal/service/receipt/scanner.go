package receipt

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/imagetool"
)

// MaxReceiptBytes is the maximum supported receipt image payload size (8 MiB).
const MaxReceiptBytes = imagetool.MaxBytes

const (
	// SourceTaiwanQR indicates the receipt was parsed from a Taiwan e-Invoice QR pair.
	SourceTaiwanQR = "taiwan_qr"
	// SourceGeminiOCR indicates the receipt was extracted via Gemini vision OCR.
	SourceGeminiOCR = "gemini_ocr"
)

var (
	ErrReceiptTooLarge    = errors.New("receipt image too large")
	ErrUnsupportedImage   = errors.New("unsupported receipt image type")
	ErrNoReceiptDetected  = errors.New("no receipt detected")
	ErrScannerUnavailable = errors.New("receipt scanner unavailable")
)

// ScanResult holds normalized expense fields extracted from a receipt image.
type ScanResult struct {
	Source            string
	Amount            float64
	Date              time.Time
	Merchant          string
	Note              string
	SuggestedCategory string
	InvoiceNumber     string
	SellerTaxID       string
	Items             []string
}

// Scanner coordinates two-tier receipt scanning: Taiwan e-Invoice QR decoding
// followed by Gemini vision OCR fallback.
type Scanner struct {
	qr  QRDecoder
	ocr VisionOCRClient
}

// NewScanner creates a Scanner backed by zbarimg (when available) and Gemini OCR (when apiKey is set).
func NewScanner(tools *imagetool.Runner, apiKey, model string) *Scanner {
	var qr QRDecoder
	if _, err := exec.LookPath("zbarimg"); err == nil {
		qr = NewZBarDecoder(tools)
	}

	var ocr VisionOCRClient
	if strings.TrimSpace(apiKey) != "" {
		ocr = NewGeminiClient(apiKey, model)
	}

	return &Scanner{
		qr:  qr,
		ocr: ocr,
	}
}

// NewScannerWithDeps constructs a Scanner with injected QR and OCR dependencies.
func NewScannerWithDeps(qr QRDecoder, ocr VisionOCRClient) *Scanner {
	return &Scanner{
		qr:  qr,
		ocr: ocr,
	}
}

// Available reports whether at least one scanning tier is configured.
func (s *Scanner) Available() bool {
	return s != nil && (s.qr != nil || s.ocr != nil)
}

// Scan validates the image and runs Tier 1 (Taiwan e-Invoice QR) then Tier 2 (Gemini OCR).
func (s *Scanner) Scan(ctx context.Context, imageBytes []byte, categories []string, now time.Time) (*ScanResult, error) {
	return s.ScanWithOptions(ctx, imageBytes, categories, now, true)
}

// ScanWithOptions validates the image and optionally runs Tier 1 (Taiwan e-Invoice QR)
// before falling back to Tier 2 (Gemini OCR).
func (s *Scanner) ScanWithOptions(ctx context.Context, imageBytes []byte, categories []string, now time.Time, allowTaiwanQR bool) (*ScanResult, error) {
	mimeType, err := validateReceiptImage(imageBytes)
	if err != nil {
		return nil, err
	}

	if !s.Available() {
		return nil, ErrScannerUnavailable
	}

	if allowTaiwanQR && s.qr != nil {
		payloads, qrErr := s.qr.Decode(ctx, imageBytes)
		if qrErr == nil && len(payloads) > 0 {
			if inv, ok := ParseTaiwanEInvoiceQRs(payloads); ok {
				items := make([]string, 0, len(inv.Items))
				for _, item := range inv.Items {
					if trimmed := strings.TrimSpace(item.Name); trimmed != "" {
						items = append(items, trimmed)
					}
				}
				return &ScanResult{
					Source:        SourceTaiwanQR,
					Amount:        inv.TotalAmount,
					Date:          inv.Date,
					Note:          buildTaiwanInvoiceNote(inv),
					InvoiceNumber: inv.InvoiceNumber,
					SellerTaxID:   inv.SellerTaxID,
					Items:         items,
				}, nil
			}
		} else if qrErr != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}

	if s.ocr != nil {
		return s.ocr.ExtractReceipt(ctx, imageBytes, mimeType, categories, now)
	}

	return nil, ErrNoReceiptDetected
}

func buildTaiwanInvoiceNote(inv *TaiwanEInvoice) string {
	var names []string
	for _, item := range inv.Items {
		trimmed := strings.TrimSpace(item.Name)
		if trimmed == "" {
			continue
		}
		names = append(names, trimmed)
		if len(names) == 3 {
			break
		}
	}
	if len(names) > 0 {
		return strings.Join(names, ", ")
	}
	return "Invoice " + inv.InvoiceNumber
}
