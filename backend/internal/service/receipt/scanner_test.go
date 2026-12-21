package receipt

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/traditionalchinese"
)

// minimalPNG returns a minimal valid PNG signature/header recognized by http.DetectContentType.
func minimalPNG() []byte {
	return []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
}

// minimalJPEG returns a minimal JPEG header recognized by http.DetectContentType.
func minimalJPEG() []byte {
	return []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46, 0x00, 0x01}
}

// buildLeftQR constructs a 77-char Taiwan e-Invoice Left QR prefix plus optional trailing items.
func buildLeftQR(invNo, rocDate, salesHex, totalHex, sellerTaxID, tail string) string {
	// [0:10] invNo, [10:17] rocDate, [17:21] rand(4), [21:29] salesHex(8),
	// [29:37] totalHex(8), [37:45] buyerTaxID(8), [45:53] sellerTaxID(8), [53:77] aes(24)
	header := fmt.Sprintf(
		"%-10s%-7s1234%8s%8s00000000%-8s0123456789abcdef01234567",
		invNo, rocDate, salesHex, totalHex, sellerTaxID,
	)
	if len(header) != 77 {
		panic(fmt.Sprintf("unexpected header length %d", len(header)))
	}
	return header + tail
}

type mockQRDecoder struct {
	payloads []string
	err      error
	called   bool
}

func (m *mockQRDecoder) Decode(_ context.Context, _ []byte) ([]string, error) {
	m.called = true
	if m.err != nil {
		return nil, m.err
	}
	return m.payloads, nil
}

type mockVisionOCR struct {
	result     *ScanResult
	err        error
	called     bool
	gotMime    string
	gotCats    []string
	gotToday   time.Time
}

func (m *mockVisionOCR) ExtractReceipt(
	_ context.Context,
	_ []byte,
	mimeType string,
	categories []string,
	today time.Time,
) (*ScanResult, error) {
	m.called = true
	m.gotMime = mimeType
	m.gotCats = categories
	m.gotToday = today
	if m.err != nil {
		return nil, m.err
	}
	return m.result, nil
}

func TestParseTaiwanEInvoiceQRs_UTF8AndRightQR(t *testing.T) {
	// 0x000001d8 = 472, 0x000001f4 = 500
	left := buildLeftQR(
		"AB12345678",
		"1130229", // ROC 113-02-29 -> 2024-02-29 (leap year)
		"000001d8",
		"000001f4",
		"12345678",
		":2:4:1:Latte:2:120:Bagel:1:80",
	)
	right := "**:Salad:1:150:Tea:1:30"

	inv, ok := ParseTaiwanEInvoiceQRs([]string{left, right})
	if !ok {
		t.Fatal("expected ParseTaiwanEInvoiceQRs to succeed")
	}

	if inv.InvoiceNumber != "AB12345678" {
		t.Errorf("InvoiceNumber = %q, want AB12345678", inv.InvoiceNumber)
	}
	wantDate := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	if !inv.Date.Equal(wantDate) {
		t.Errorf("Date = %v, want %v", inv.Date, wantDate)
	}
	if inv.SalesAmount != 472 {
		t.Errorf("SalesAmount = %v, want 472", inv.SalesAmount)
	}
	if inv.TotalAmount != 500 {
		t.Errorf("TotalAmount = %v, want 500", inv.TotalAmount)
	}
	if inv.SellerTaxID != "12345678" {
		t.Errorf("SellerTaxID = %q, want 12345678", inv.SellerTaxID)
	}
	if len(inv.Items) != 4 {
		t.Fatalf("len(Items) = %d, want 4: %+v", len(inv.Items), inv.Items)
	}
	if inv.Items[0].Name != "Latte" || inv.Items[0].Qty != 2 || inv.Items[0].UnitPrice != 120 {
		t.Errorf("Items[0] = %+v, unexpected", inv.Items[0])
	}
	if inv.Items[3].Name != "Tea" || inv.Items[3].Qty != 1 || inv.Items[3].UnitPrice != 30 {
		t.Errorf("Items[3] = %+v, unexpected", inv.Items[3])
	}
}

func TestParseTaiwanEInvoiceQRs_Base64AndReversedOrder(t *testing.T) {
	coffeeB64 := base64.StdEncoding.EncodeToString([]byte("拿鐵咖啡"))
	cakeB64 := base64.StdEncoding.EncodeToString([]byte("起司蛋糕"))

	left := buildLeftQR(
		"CD87654321",
		"1140315", // 2025-03-15
		"00000000",
		"000000c8", // 200
		"87654321",
		":1:2:2:"+coffeeB64+":1:110",
	)
	right := "**" + cakeB64 + ":1:90"

	// Pass Right QR before Left QR
	inv, ok := ParseTaiwanEInvoiceQRs([]string{right, left})
	if !ok {
		t.Fatal("expected ParseTaiwanEInvoiceQRs to succeed with Base64 items")
	}
	if len(inv.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(inv.Items))
	}
	if inv.Items[0].Name != "拿鐵咖啡" {
		t.Errorf("Items[0].Name = %q, want 拿鐵咖啡", inv.Items[0].Name)
	}
	if inv.Items[1].Name != "起司蛋糕" {
		t.Errorf("Items[1].Name = %q, want 起司蛋糕", inv.Items[1].Name)
	}
}

func TestParseTaiwanEInvoiceQRs_Big5(t *testing.T) {
	big5Bytes, err := traditionalchinese.Big5.NewEncoder().Bytes([]byte("牛肉麵"))
	if err != nil {
		t.Fatalf("encode Big5: %v", err)
	}
	left := buildLeftQR(
		"EF11223344",
		"1131010", // 2024-10-10
		"00000000",
		"00000096", // 150
		"11223344",
		":1:1:0:"+string(big5Bytes)+":1:150",
	)

	inv, ok := ParseTaiwanEInvoiceQRs([]string{left})
	if !ok {
		t.Fatal("expected ParseTaiwanEInvoiceQRs to succeed with Big5 encoding")
	}
	if len(inv.Items) != 1 || inv.Items[0].Name != "牛肉麵" {
		t.Errorf("Items = %+v, want [{Name:牛肉麵 Qty:1 UnitPrice:150}]", inv.Items)
	}
}

func TestParseTaiwanEInvoiceQRs_RejectsInvalidCases(t *testing.T) {
	cases := []struct {
		name     string
		payloads []string
	}{
		{
			name:     "empty payloads",
			payloads: nil,
		},
		{
			name: "non-leap-year Feb 29 (ROC 114 = 2025)",
			payloads: []string{
				buildLeftQR("AB12345678", "1140229", "00000000", "00000064", "12345678", ""),
			},
		},
		{
			name: "zero total amount",
			payloads: []string{
				buildLeftQR("AB12345678", "1130229", "00000000", "00000000", "12345678", ""),
			},
		},
		{
			name: "invalid invoice prefix",
			payloads: []string{
				buildLeftQR("1212345678", "1130229", "00000000", "00000064", "12345678", ""),
			},
		},
		{
			name:     "too short",
			payloads: []string{"AB123456781130229"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if inv, ok := ParseTaiwanEInvoiceQRs(tc.payloads); ok || inv != nil {
				t.Fatalf("expected failure, got ok=%v inv=%+v", ok, inv)
			}
		})
	}
}

func TestScanner_Tier1ShortCircuit(t *testing.T) {
	left := buildLeftQR(
		"GH99887766",
		"1130229",
		"00000064",
		"0000012c", // 300
		"24681357",
		":4:4:1:Item1:1:100:Item2:1:100:Item3:1:50:Item4:1:50",
	)
	qrMock := &mockQRDecoder{payloads: []string{left}}
	ocrMock := &mockVisionOCR{
		result: &ScanResult{Source: SourceGeminiOCR, Amount: 999},
	}

	scanner := NewScannerWithDeps(qrMock, ocrMock)
	if !scanner.Available() {
		t.Fatal("expected scanner to be available")
	}

	res, err := scanner.Scan(context.Background(), minimalPNG(), []string{"Food"}, time.Now())
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if !qrMock.called {
		t.Error("expected QR decoder to be called")
	}
	if ocrMock.called {
		t.Fatal("expected VisionOCRClient NOT to be called when Tier 1 QR succeeds")
	}
	if res.Source != SourceTaiwanQR {
		t.Errorf("Source = %q, want %q", res.Source, SourceTaiwanQR)
	}
	if res.Amount != 300 {
		t.Errorf("Amount = %v, want 300", res.Amount)
	}
	if res.InvoiceNumber != "GH99887766" {
		t.Errorf("InvoiceNumber = %q, want GH99887766", res.InvoiceNumber)
	}
	if res.SellerTaxID != "24681357" {
		t.Errorf("SellerTaxID = %q, want 24681357", res.SellerTaxID)
	}
	if res.Note != "Item1, Item2, Item3" {
		t.Errorf("Note = %q, want %q", res.Note, "Item1, Item2, Item3")
	}
}

func TestScanner_Tier1NoteFallbackToInvoiceNumber(t *testing.T) {
	left := buildLeftQR("JK11112222", "1130501", "00000000", "00000064", "12345678", "")
	scanner := NewScannerWithDeps(&mockQRDecoder{payloads: []string{left}}, nil)

	res, err := scanner.Scan(context.Background(), minimalJPEG(), nil, time.Now())
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if res.Note != "Invoice JK11112222" {
		t.Errorf("Note = %q, want %q", res.Note, "Invoice JK11112222")
	}
}

func TestScanner_Tier2FallbackWhenQREmpty(t *testing.T) {
	qrMock := &mockQRDecoder{payloads: nil}
	today := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	ocrMock := &mockVisionOCR{
		result: &ScanResult{
			Source:            SourceGeminiOCR,
			Amount:            185.5,
			Date:              today,
			Merchant:          "FamilyMart",
			Note:              "Bento & tea",
			SuggestedCategory: "Food",
		},
	}

	scanner := NewScannerWithDeps(qrMock, ocrMock)
	cats := []string{"Food", "Transport"}
	res, err := scanner.Scan(context.Background(), minimalJPEG(), cats, today)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if !qrMock.called {
		t.Error("expected QR decoder to be called")
	}
	if !ocrMock.called {
		t.Error("expected OCR fallback to be called when QR returns empty")
	}
	if ocrMock.gotMime != "image/jpeg" {
		t.Errorf("gotMime = %q, want image/jpeg", ocrMock.gotMime)
	}
	if res.Source != SourceGeminiOCR || res.Amount != 185.5 || res.Merchant != "FamilyMart" {
		t.Errorf("unexpected ScanResult: %+v", res)
	}
}

func TestScanner_UnavailableAndNoReceipt(t *testing.T) {
	unavailable := NewScannerWithDeps(nil, nil)
	if unavailable.Available() {
		t.Error("expected Available() == false when both deps are nil")
	}
	if _, err := unavailable.Scan(context.Background(), minimalPNG(), nil, time.Now()); !errors.Is(err, ErrScannerUnavailable) {
		t.Errorf("got err = %v, want ErrScannerUnavailable", err)
	}

	qrOnly := NewScannerWithDeps(&mockQRDecoder{payloads: nil}, nil)
	if _, err := qrOnly.Scan(context.Background(), minimalPNG(), nil, time.Now()); !errors.Is(err, ErrNoReceiptDetected) {
		t.Errorf("got err = %v, want ErrNoReceiptDetected", err)
	}
}

func TestScanner_ValidationRejectsOversizedAndInvalidMIME(t *testing.T) {
	qrMock := &mockQRDecoder{}
	ocrMock := &mockVisionOCR{}
	scanner := NewScannerWithDeps(qrMock, ocrMock)

	// Oversized (> 8MB)
	oversized := make([]byte, MaxReceiptBytes+1)
	copy(oversized, minimalPNG())
	if _, err := scanner.Scan(context.Background(), oversized, nil, time.Now()); !errors.Is(err, ErrReceiptTooLarge) {
		t.Errorf("oversized Scan err = %v, want ErrReceiptTooLarge", err)
	}

	// Invalid MIME (text/plain)
	plainText := []byte("this is plain text, not an image")
	if _, err := scanner.Scan(context.Background(), plainText, nil, time.Now()); !errors.Is(err, ErrUnsupportedImage) {
		t.Errorf("plainText Scan err = %v, want ErrUnsupportedImage", err)
	}

	// Also verify ZBarDecoder directly
	zbar := NewZBarDecoder()
	if _, err := zbar.Decode(context.Background(), oversized); !errors.Is(err, ErrReceiptTooLarge) {
		t.Errorf("oversized ZBarDecoder err = %v, want ErrReceiptTooLarge", err)
	}
	if _, err := zbar.Decode(context.Background(), plainText); !errors.Is(err, ErrUnsupportedImage) {
		t.Errorf("plainText ZBarDecoder err = %v, want ErrUnsupportedImage", err)
	}

	if qrMock.called || ocrMock.called {
		t.Error("expected neither QR nor OCR to be called on invalid input")
	}
}

func TestGeminiClient_ExtractReceipt(t *testing.T) {
	const testAPIKey = "secret-gemini-key-123"
	const testModel = "gemini-2.5-flash"

	var gotPath string
	var gotRawQuery string
	var gotAPIKeyHeader string
	var gotReqBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotRawQuery = r.URL.RawQuery
		gotAPIKeyHeader = r.Header.Get("x-goog-api-key")

		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if err := json.Unmarshal(bodyBytes, &gotReqBody); err != nil {
			t.Fatalf("unmarshal req body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]any{
							{
								"text": `{"amount": 245.5, "date": "2026-12-05", "merchant": "7-ELEVEN", "note": "Lunch box", "category": "Food"}`,
							},
						},
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := NewGeminiClientWithBaseURL(testAPIKey, testModel, srv.URL)
	today := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)
	img := minimalPNG()

	res, err := client.ExtractReceipt(context.Background(), img, "image/png", []string{"Food", "Transport"}, today)
	if err != nil {
		t.Fatalf("ExtractReceipt failed: %v", err)
	}

	wantPath := "/v1beta/models/" + testModel + ":generateContent"
	if gotPath != wantPath {
		t.Errorf("request path = %q, want %q", gotPath, wantPath)
	}
	if gotRawQuery != "" || strings.Contains(gotPath, testAPIKey) {
		t.Errorf("API key must NOT be in URL; path=%q query=%q", gotPath, gotRawQuery)
	}
	if gotAPIKeyHeader != testAPIKey {
		t.Errorf("x-goog-api-key header = %q, want %q", gotAPIKeyHeader, testAPIKey)
	}

	// Verify request payload fields
	contents, ok := gotReqBody["contents"].([]any)
	if !ok || len(contents) != 1 {
		t.Fatalf("unexpected contents: %#v", gotReqBody["contents"])
	}
	parts := contents[0].(map[string]any)["parts"].([]any)
	if len(parts) != 2 {
		t.Fatalf("expected 2 parts, got %d", len(parts))
	}
	inlineData := parts[0].(map[string]any)["inlineData"].(map[string]any)
	if inlineData["mimeType"] != "image/png" {
		t.Errorf("inlineData.mimeType = %v, want image/png", inlineData["mimeType"])
	}
	if inlineData["data"] != base64.StdEncoding.EncodeToString(img) {
		t.Errorf("inlineData.data mismatch")
	}
	promptText := parts[1].(map[string]any)["text"].(string)
	if !strings.Contains(promptText, "Food, Transport") || !strings.Contains(promptText, "2026-12-06") {
		t.Errorf("prompt missing categories or today's date: %q", promptText)
	}

	genCfg := gotReqBody["generationConfig"].(map[string]any)
	if genCfg["responseMimeType"] != "application/json" {
		t.Errorf("responseMimeType = %v, want application/json", genCfg["responseMimeType"])
	}
	schema := genCfg["responseSchema"].(map[string]any)
	props := schema["properties"].(map[string]any)
	for _, field := range []string{"amount", "date", "merchant", "note", "category"} {
		if _, exists := props[field]; !exists {
			t.Errorf("responseSchema missing property %q", field)
		}
	}

	// Verify parsed ScanResult
	if res.Source != SourceGeminiOCR {
		t.Errorf("Source = %q, want %q", res.Source, SourceGeminiOCR)
	}
	if res.Amount != 245.5 {
		t.Errorf("Amount = %v, want 245.5", res.Amount)
	}
	if res.Date.Format("2006-01-02") != "2026-12-05" {
		t.Errorf("Date = %v, want 2026-12-05", res.Date)
	}
	if res.Merchant != "7-ELEVEN" || res.Note != "Lunch box" || res.SuggestedCategory != "Food" {
		t.Errorf("unexpected ScanResult: %+v", res)
	}
}

func TestGeminiClient_InvalidDateDefaultsToTodayAndRejectsZeroAmount(t *testing.T) {
	today := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)

	t.Run("invalid date defaults to today", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"amount\": 50, \"date\": \"not-a-date\", \"merchant\": \"Cafe\", \"note\": \"Coffee\", \"category\": \"Food\"}"}]}}]}`))
		}))
		defer srv.Close()

		client := NewGeminiClientWithBaseURL("key", "model", srv.URL)
		res, err := client.ExtractReceipt(context.Background(), minimalPNG(), "image/png", nil, today)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !bytes.Equal([]byte(res.Date.Format("2006-01-02")), []byte("2026-12-06")) {
			t.Errorf("Date = %v, want 2026-12-06", res.Date)
		}
	})

	t.Run("zero amount returns ErrNoReceiptDetected", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"amount\": 0, \"date\": \"2026-12-06\", \"merchant\": \"\", \"note\": \"\", \"category\": \"\"}"}]}}]}`))
		}))
		defer srv.Close()

		client := NewGeminiClientWithBaseURL("key", "model", srv.URL)
		if _, err := client.ExtractReceipt(context.Background(), minimalPNG(), "image/png", nil, today); !errors.Is(err, ErrNoReceiptDetected) {
			t.Errorf("got err = %v, want ErrNoReceiptDetected", err)
		}
	})
}

func TestZBarDecoder_ProcessHandling(t *testing.T) {
	t.Run("missing zbarimg returns nil, nil", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		zbar := NewZBarDecoder()
		got, err := zbar.Decode(context.Background(), minimalPNG())
		if err != nil {
			t.Fatalf("expected nil error when zbarimg missing, got %v", err)
		}
		if got != nil {
			t.Fatalf("expected nil payloads, got %v", got)
		}
	})

	t.Run("exit code 4 returns nil, nil", func(t *testing.T) {
		binDir := t.TempDir()
		script := filepath.Join(binDir, "zbarimg")
		if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 4\n"), 0755); err != nil {
			t.Fatalf("write fake zbarimg: %v", err)
		}
		t.Setenv("PATH", binDir)

		zbar := NewZBarDecoder()
		got, err := zbar.Decode(context.Background(), minimalPNG())
		if err != nil {
			t.Fatalf("expected nil error on exit code 4, got %v", err)
		}
		if got != nil {
			t.Fatalf("expected nil payloads, got %v", got)
		}
	})

	t.Run("runs with memory limits and without the app's secrets", func(t *testing.T) {
		binDir := t.TempDir()
		script := filepath.Join(binDir, "zbarimg")
		body := "#!/bin/sh\necho \"mem=$MAGICK_MEMORY_LIMIT\"\necho \"secret=$JWT_SECRET\"\nfor last; do :; done\necho \"${last%%:*}\"\n"
		if err := os.WriteFile(script, []byte(body), 0755); err != nil {
			t.Fatalf("write fake zbarimg: %v", err)
		}
		t.Setenv("PATH", binDir)
		t.Setenv("JWT_SECRET", "top-secret")

		got, err := NewZBarDecoder().Decode(context.Background(), minimalPNG())
		if err != nil {
			t.Fatalf("Decode failed: %v", err)
		}
		if want := []string{"mem=512MiB", "secret=", "png"}; !slices.Equal(got, want) {
			t.Fatalf("got = %#v, want %#v", got, want)
		}
	})

	t.Run("waiting for a free slot stops with the request", func(t *testing.T) {
		zbar := NewZBarDecoder()
		for range maxConcurrentDecodes {
			zbar.slots <- struct{}{}
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := zbar.Decode(ctx, minimalPNG()); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	})

	t.Run("parses trimmed non-empty lines", func(t *testing.T) {
		binDir := t.TempDir()
		script := filepath.Join(binDir, "zbarimg")
		if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '  QR1  \\n\\nQR2\\n'\n"), 0755); err != nil {
			t.Fatalf("write fake zbarimg: %v", err)
		}
		t.Setenv("PATH", binDir)

		zbar := NewZBarDecoder()
		got, err := zbar.Decode(context.Background(), minimalPNG())
		if err != nil {
			t.Fatalf("Decode failed: %v", err)
		}
		if len(got) != 2 || got[0] != "QR1" || got[1] != "QR2" {
			t.Fatalf("got = %#v, want [QR1 QR2]", got)
		}
	})
}
