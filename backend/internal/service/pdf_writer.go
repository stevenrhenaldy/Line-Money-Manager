package service

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
)

const (
	pdfPageWidth   = 595.0
	pdfPageHeight  = 842.0
	pdfMarginX     = 40.0
	pdfUsableWidth = pdfPageWidth - 2*pdfMarginX
	pdfRowsPerPage = 36
	pdfRowHeight   = 14.5
)

// GenerateStatementPDF renders a multi-page A4 PDF 1.4 statement using built-in Type1 Helvetica fonts.
func GenerateStatementPDF(title, subtitle string, headers []string, rows [][]string, summaryLines []string) (*bytes.Buffer, error) {
	pages := paginatePDFRows(rows, pdfRowsPerPage)
	totalPages := len(pages)
	colWidths := computePDFColumnWidths(headers, rows, pdfUsableWidth)

	pageStreamIDs := make([]int, totalPages)
	pageObjIDs := make([]int, totalPages)
	nextObjID := 5
	for i := 0; i < totalPages; i++ {
		pageStreamIDs[i] = nextObjID
		pageObjIDs[i] = nextObjID + 1
		nextObjID += 2
	}

	objects := make([]string, nextObjID)
	objects[1] = "<< /Type /Catalog /Pages 2 0 R >>"

	var kidsBuilder strings.Builder
	for i, id := range pageObjIDs {
		if i > 0 {
			kidsBuilder.WriteByte(' ')
		}
		fmt.Fprintf(&kidsBuilder, "%d 0 R", id)
	}
	objects[2] = fmt.Sprintf("<< /Type /Pages /Kids [ %s ] /Count %d >>", kidsBuilder.String(), totalPages)
	objects[3] = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"
	objects[4] = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>"

	for i, pageRows := range pages {
		streamContent := renderPDFPageContent(
			i+1,
			totalPages,
			title,
			subtitle,
			headers,
			pageRows,
			len(rows) == 0,
			summaryLines,
			colWidths,
		)
		objects[pageStreamIDs[i]] = fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(streamContent), streamContent)
		objects[pageObjIDs[i]] = fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
			pdfPageWidth,
			pdfPageHeight,
			pageStreamIDs[i],
		)
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")

	offsets := make([]int, len(objects))
	for id := 1; id < len(objects); id++ {
		offsets[id] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, objects[id])
	}

	xrefOffset := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objects))
	buf.WriteString("0000000000 65535 f \n")
	for id := 1; id < len(objects); id++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[id])
	}

	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects), xrefOffset)
	return &buf, nil
}

func paginatePDFRows(rows [][]string, perPage int) [][][]string {
	if len(rows) == 0 {
		return [][][]string{{}}
	}
	pages := make([][][]string, 0, (len(rows)+perPage-1)/perPage)
	for start := 0; start < len(rows); start += perPage {
		end := start + perPage
		if end > len(rows) {
			end = len(rows)
		}
		pages = append(pages, rows[start:end])
	}
	return pages
}

func computePDFColumnWidths(headers []string, rows [][]string, totalWidth float64) []float64 {
	n := len(headers)
	if n == 0 {
		return nil
	}

	weights := make([]float64, n)
	var sum float64
	for col := 0; col < n; col++ {
		maxLen := len(sanitizePDFText(headers[col]))
		for _, row := range rows {
			if col < len(row) {
				if l := len(sanitizePDFText(row[col])); l > maxLen {
					maxLen = l
				}
			}
		}
		if maxLen < 5 {
			maxLen = 5
		} else if maxLen > 24 {
			maxLen = 24
		}
		weights[col] = float64(maxLen)
		sum += weights[col]
	}

	widths := make([]float64, n)
	for col := 0; col < n; col++ {
		widths[col] = (weights[col] / sum) * totalWidth
	}
	return widths
}

func renderPDFPageContent(
	pageNum int,
	totalPages int,
	title string,
	subtitle string,
	headers []string,
	pageRows [][]string,
	noData bool,
	summaryLines []string,
	colWidths []float64,
) string {
	var b strings.Builder
	y := 800.0

	if pageNum == 1 {
		writePDFText(&b, "F2", 16, pdfMarginX, y, title)
		y -= 18
		if subtitle != "" {
			writePDFText(&b, "F1", 9.5, pdfMarginX, y, subtitle)
			y -= 12
		}
		fmt.Fprintf(&b, "0.65 0.68 0.72 RG 0.6 w %.2f %.2f m %.2f %.2f l S\n", pdfMarginX, y, pdfPageWidth-pdfMarginX, y)
		y -= 16

		for _, line := range summaryLines {
			writePDFText(&b, "F1", 9.5, pdfMarginX, y, line)
			y -= 14
		}
		if len(summaryLines) > 0 {
			y -= 8
		}
	} else {
		continuedTitle := title
		if continuedTitle != "" {
			continuedTitle += " (continued)"
		}
		writePDFText(&b, "F2", 12, pdfMarginX, y, continuedTitle)
		y -= 12
		fmt.Fprintf(&b, "0.65 0.68 0.72 RG 0.6 w %.2f %.2f m %.2f %.2f l S\n", pdfMarginX, y, pdfPageWidth-pdfMarginX, y)
		y -= 18
	}

	if len(headers) > 0 {
		// Header background fill
		fmt.Fprintf(&b, "0.93 0.94 0.96 rg %.2f %.2f %.2f 16 re f\n", pdfMarginX, y-4, pdfUsableWidth)
		b.WriteString("0 0 0 rg\n")

		x := pdfMarginX
		for col, h := range headers {
			w := colWidths[col]
			cellText := truncateForColumn(sanitizePDFText(h), w)
			writePDFText(&b, "F2", 8, x+3, y, cellText)
			x += w
		}
		fmt.Fprintf(&b, "0.70 0.73 0.78 RG 0.5 w %.2f %.2f m %.2f %.2f l S\n", pdfMarginX, y-4, pdfPageWidth-pdfMarginX, y-4)
		y -= 16
	}

	if noData && pageNum == 1 {
		writePDFText(&b, "F1", 9, pdfMarginX+3, y, "No transactions found for the selected period.")
	} else {
		for _, row := range pageRows {
			x := pdfMarginX
			for col := range headers {
				w := colWidths[col]
				val := ""
				if col < len(row) {
					val = row[col]
				}
				cellText := truncateForColumn(sanitizePDFText(val), w)
				writePDFText(&b, "F1", 8, x+3, y, cellText)
				x += w
			}
			fmt.Fprintf(&b, "0.88 0.90 0.92 RG 0.3 w %.2f %.2f m %.2f %.2f l S\n", pdfMarginX, y-4, pdfPageWidth-pdfMarginX, y-4)
			y -= pdfRowHeight
		}
	}

	b.WriteString("0.45 0.48 0.52 rg\n")
	writePDFText(&b, "F1", 8, pdfMarginX, 24, fmt.Sprintf("Page %d of %d", pageNum, totalPages))
	b.WriteString("0 0 0 rg\n")

	return b.String()
}

func writePDFText(b *strings.Builder, font string, size, x, y float64, text string) {
	escaped := escapePDFString(sanitizePDFText(text))
	fmt.Fprintf(b, "BT /%s %.1f Tf %.2f %.2f Td (%s) Tj ET\n", font, size, x, y, escaped)
}

func truncateForColumn(asciiText string, colWidth float64) string {
	maxChars := int((colWidth - 6) / 4.6)
	if maxChars < 3 {
		maxChars = 3
	}
	if len(asciiText) <= maxChars {
		return asciiText
	}
	if maxChars <= 3 {
		return asciiText[:maxChars]
	}
	return asciiText[:maxChars-3] + "..."
}

func sanitizePDFText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\n', '\r', '\t':
			b.WriteByte(' ')
		case '—', '–':
			b.WriteByte('-')
		case '’', '‘':
			b.WriteByte('\'')
		case '“', '”':
			b.WriteByte('"')
		case '•':
			b.WriteByte('*')
		default:
			if r >= 0x20 && r <= 0x7e {
				b.WriteRune(r)
			} else if !unicode.IsControl(r) {
				b.WriteByte('?')
			} else {
				b.WriteByte(' ')
			}
		}
	}
	return b.String()
}

func escapePDFString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '(':
			b.WriteString(`\(`)
		case ')':
			b.WriteString(`\)`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
