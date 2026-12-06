package receipt

import (
	"encoding/base64"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/traditionalchinese"
)

// TaiwanEInvoiceItem represents a single line item decoded from a Taiwan e-Invoice QR pair.
type TaiwanEInvoiceItem struct {
	Name      string
	Qty       float64
	UnitPrice float64
}

// TaiwanEInvoice represents structured fields parsed from Taiwan e-Invoice QR payloads.
type TaiwanEInvoice struct {
	InvoiceNumber string
	Date          time.Time
	SalesAmount   float64
	TotalAmount   float64
	SellerTaxID   string
	Items         []TaiwanEInvoiceItem
}

var twInvoiceNumberRegex = regexp.MustCompile(`^[A-Z]{2}[0-9]{8}$`)

// ParseTaiwanEInvoiceQRs parses Taiwan Ministry of Finance e-Invoice QR payloads
// (Left QR and optional Right QR starting with "**").
func ParseTaiwanEInvoiceQRs(qrPayloads []string) (*TaiwanEInvoice, bool) {
	if len(qrPayloads) == 0 {
		return nil, false
	}

	var leftQR string
	var rightQRs []string

	for _, raw := range qrPayloads {
		p := strings.Trim(raw, "\r\n ")
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "**") {
			rightQRs = append(rightQRs, p)
			continue
		}
		if leftQR == "" && isValidLeftQRHeader(p) {
			leftQR = p
		}
	}

	if leftQR == "" {
		return nil, false
	}

	invoiceNumber := leftQR[0:10]
	invDate, ok := parseROCDate(leftQR[10:17])
	if !ok {
		return nil, false
	}

	var salesAmount float64
	if salesVal, err := strconv.ParseUint(leftQR[21:29], 16, 64); err == nil {
		salesAmount = float64(salesVal)
	}

	totalVal, err := strconv.ParseUint(leftQR[29:37], 16, 64)
	if err != nil || totalVal == 0 {
		return nil, false
	}
	totalAmount := float64(totalVal)

	sellerTaxID := strings.TrimSpace(leftQR[45:53])
	items := parseTaiwanEInvoiceItems(leftQR[77:], rightQRs)

	return &TaiwanEInvoice{
		InvoiceNumber: invoiceNumber,
		Date:          invDate,
		SalesAmount:   salesAmount,
		TotalAmount:   totalAmount,
		SellerTaxID:   sellerTaxID,
		Items:         items,
	}, true
}

func isValidLeftQRHeader(payload string) bool {
	if len(payload) < 77 {
		return false
	}
	if !twInvoiceNumberRegex.MatchString(payload[0:10]) {
		return false
	}
	if _, ok := parseROCDate(payload[10:17]); !ok {
		return false
	}
	totalVal, err := strconv.ParseUint(payload[29:37], 16, 64)
	if err != nil || totalVal == 0 {
		return false
	}
	return true
}

func parseROCDate(roc string) (time.Time, bool) {
	if len(roc) != 7 || !isASCIIDigits(roc) {
		return time.Time{}, false
	}
	rocYear, err := strconv.Atoi(roc[0:3])
	if err != nil {
		return time.Time{}, false
	}
	month, err := strconv.Atoi(roc[3:5])
	if err != nil || month < 1 || month > 12 {
		return time.Time{}, false
	}
	day, err := strconv.Atoi(roc[5:7])
	if err != nil || day < 1 || day > 31 {
		return time.Time{}, false
	}

	year := rocYear + 1911
	d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if d.Year() != year || int(d.Month()) != month || d.Day() != day {
		return time.Time{}, false
	}
	return d, true
}

func parseTaiwanEInvoiceItems(leftTail string, rightQRs []string) []TaiwanEInvoiceItem {
	encFlag := "1" // Default UTF-8

	var leftTokens []string
	trimmedLeft := strings.Trim(leftTail, ":")
	if trimmedLeft != "" {
		leftTokens = strings.Split(trimmedLeft, ":")
		leftTokens, encFlag = stripItemHeader(leftTokens, encFlag)
	}

	var rightTokens []string
	for _, rq := range rightQRs {
		trimmedRight := strings.Trim(strings.TrimPrefix(rq, "**"), ":")
		if trimmedRight != "" {
			rightTokens = append(rightTokens, strings.Split(trimmedRight, ":")...)
		}
	}

	allTokens := make([]string, 0, len(leftTokens)+len(rightTokens))
	allTokens = append(allTokens, leftTokens...)
	allTokens = append(allTokens, rightTokens...)

	var items []TaiwanEInvoiceItem
	for i := 0; i+2 < len(allTokens); {
		rawName := allTokens[i]
		qty, errQty := strconv.ParseFloat(strings.TrimSpace(allTokens[i+1]), 64)
		price, errPrice := strconv.ParseFloat(strings.TrimSpace(allTokens[i+2]), 64)

		if errQty != nil || errPrice != nil || !isFiniteNonNegative(qty) || !isFiniteNonNegative(price) {
			i++
			continue
		}

		name := decodeItemName(rawName, encFlag)
		if name != "" {
			items = append(items, TaiwanEInvoiceItem{
				Name:      name,
				Qty:       qty,
				UnitPrice: price,
			})
		}
		i += 3
	}

	return items
}

func stripItemHeader(tokens []string, defaultEnc string) ([]string, string) {
	if len(tokens) >= 3 && isASCIIDigits(tokens[0]) && isASCIIDigits(tokens[1]) && isEncodingFlag(tokens[2]) {
		return tokens[3:], tokens[2]
	}
	if len(tokens) >= 2 && isASCIIDigits(tokens[0]) && isEncodingFlag(tokens[1]) && (len(tokens)-2)%3 == 0 {
		return tokens[2:], tokens[1]
	}
	if len(tokens) >= 1 && isEncodingFlag(tokens[0]) && (len(tokens)-1)%3 == 0 {
		return tokens[1:], tokens[0]
	}
	return tokens, defaultEnc
}

func decodeItemName(raw, encFlag string) string {
	switch encFlag {
	case "0":
		decoded, err := traditionalchinese.Big5.NewDecoder().String(raw)
		if err == nil {
			return strings.TrimSpace(decoded)
		}
	case "2":
		if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil {
			return strings.TrimSpace(string(decoded))
		}
		if decoded, err := base64.RawStdEncoding.DecodeString(raw); err == nil {
			return strings.TrimSpace(string(decoded))
		}
	}
	return strings.TrimSpace(raw)
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isEncodingFlag(s string) bool {
	return s == "0" || s == "1" || s == "2"
}

func isFiniteNonNegative(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}
