package receipt

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"
	defaultGeminiModel   = "gemini-3.5-flash-lite"
	geminiHTTPTimeout    = 20 * time.Second
)

// VisionOCRClient extracts structured receipt fields from a receipt image using vision OCR.
type VisionOCRClient interface {
	ExtractReceipt(ctx context.Context, imageBytes []byte, mimeType string, categories []string, today time.Time) (*ScanResult, error)
}

// GeminiClient calls the Google Gemini generateContent REST API to extract receipt fields.
type GeminiClient struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
}

// NewGeminiClient creates a GeminiClient using the official Gemini API endpoint.
func NewGeminiClient(apiKey, model string) *GeminiClient {
	return NewGeminiClientWithBaseURL(apiKey, model, defaultGeminiBaseURL)
}

// NewGeminiClientWithBaseURL creates a GeminiClient with a custom base URL (useful for testing).
func NewGeminiClientWithBaseURL(apiKey, model, baseURL string) *GeminiClient {
	trimmedModel := strings.TrimSpace(model)
	if trimmedModel == "" {
		trimmedModel = defaultGeminiModel
	}
	trimmedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmedBase == "" {
		trimmedBase = defaultGeminiBaseURL
	}
	return &GeminiClient{
		apiKey:  strings.TrimSpace(apiKey),
		model:   trimmedModel,
		baseURL: trimmedBase,
		httpClient: &http.Client{
			Timeout: geminiHTTPTimeout,
		},
	}
}

type geminiGenerateRequest struct {
	Contents         []geminiContent        `json:"contents"`
	GenerationConfig geminiGenerationConfig `json:"generationConfig"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text       string            `json:"text,omitempty"`
	InlineData *geminiInlineData `json:"inlineData,omitempty"`
}

type geminiInlineData struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type geminiGenerationConfig struct {
	ResponseMimeType string             `json:"responseMimeType"`
	ResponseSchema   geminiResponseSpec `json:"responseSchema"`
}

type geminiResponseSpec struct {
	Type       string                        `json:"type"`
	Properties map[string]geminiSchemaField  `json:"properties"`
	Required   []string                      `json:"required,omitempty"`
}

type geminiSchemaField struct {
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
}

type geminiGenerateResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

type geminiReceiptJSON struct {
	Amount   float64 `json:"amount"`
	Date     string  `json:"date"`
	Merchant string  `json:"merchant"`
	Note     string  `json:"note"`
	Category string  `json:"category"`
}

// ExtractReceipt sends the receipt image to Gemini and parses the structured JSON response.
func (c *GeminiClient) ExtractReceipt(
	ctx context.Context,
	imageBytes []byte,
	mimeType string,
	categories []string,
	today time.Time,
) (*ScanResult, error) {
	if c == nil || c.apiKey == "" {
		return nil, ErrScannerUnavailable
	}

	prompt := buildReceiptPrompt(categories, today)
	reqBody := geminiGenerateRequest{
		Contents: []geminiContent{
			{
				Parts: []geminiPart{
					{
						InlineData: &geminiInlineData{
							MimeType: mimeType,
							Data:     base64.StdEncoding.EncodeToString(imageBytes),
						},
					},
					{
						Text: prompt,
					},
				},
			},
		},
		GenerationConfig: geminiGenerationConfig{
			ResponseMimeType: "application/json",
			ResponseSchema: geminiResponseSpec{
				Type: "OBJECT",
				Properties: map[string]geminiSchemaField{
					"amount":   {Type: "NUMBER", Description: "Total receipt amount paid"},
					"date":     {Type: "STRING", Description: "Receipt date in YYYY-MM-DD format"},
					"merchant": {Type: "STRING", Description: "Store or merchant name"},
					"note":     {Type: "STRING", Description: "Short summary of purchased items"},
					"category": {Type: "STRING", Description: "Best matching category from the provided list"},
				},
				Required: []string{"amount", "date", "merchant", "note", "category"},
			},
		},
	}

	encodedBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal gemini request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", c.baseURL, url.PathEscape(c.model))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encodedBody))
	if err != nil {
		return nil, fmt.Errorf("build gemini request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call gemini api: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read gemini response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gemini api returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var genResp geminiGenerateResponse
	if err := json.Unmarshal(respBytes, &genResp); err != nil {
		return nil, fmt.Errorf("decode gemini response: %w", err)
	}

	var jsonText string
	for _, cand := range genResp.Candidates {
		for _, part := range cand.Content.Parts {
			if strings.TrimSpace(part.Text) != "" {
				jsonText = part.Text
				break
			}
		}
		if jsonText != "" {
			break
		}
	}
	if jsonText == "" {
		return nil, ErrNoReceiptDetected
	}

	var parsed geminiReceiptJSON
	if err := json.Unmarshal([]byte(jsonText), &parsed); err != nil {
		return nil, fmt.Errorf("parse receipt json from gemini: %w", err)
	}

	if math.IsNaN(parsed.Amount) || math.IsInf(parsed.Amount, 0) || parsed.Amount <= 0 || parsed.Amount > 1e9 {
		return nil, ErrNoReceiptDetected
	}
	amount := math.Round(parsed.Amount*100) / 100

	receiptDate := today
	if d, err := time.Parse("2006-01-02", strings.TrimSpace(parsed.Date)); err == nil {
		receiptDate = d
	}

	return &ScanResult{
		Source:            SourceGeminiOCR,
		Amount:            amount,
		Date:              receiptDate,
		Merchant:          strings.TrimSpace(parsed.Merchant),
		Note:              strings.TrimSpace(parsed.Note),
		SuggestedCategory: strings.TrimSpace(parsed.Category),
	}, nil
}

func buildReceiptPrompt(categories []string, today time.Time) string {
	catList := "none provided"
	if len(categories) > 0 {
		catList = strings.Join(categories, ", ")
	}
	return fmt.Sprintf(
		"Extract the receipt details as JSON. Today's date is %s. "+
			"Return the total amount paid (positive number), the receipt date in YYYY-MM-DD format (use today's date if missing or unclear), "+
			"the merchant or store name, a brief note summarizing the items, and the best matching category from: [%s].",
		today.Format("2006-01-02"),
		catList,
	)
}
