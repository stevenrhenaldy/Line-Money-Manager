package service

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"strings"
	"unicode"

	"github.com/signintech/gopdf"
)

//go:embed assets/logo.png
var pdfLogoPNG []byte

const (
	pdfPageWidth    = 595.28
	pdfPageHeight   = 841.89
	pdfMarginX      = 40.0
	pdfUsableWidth  = pdfPageWidth - 2*pdfMarginX
	pdfRowHeight    = 18.0
	pdfNoteLineH    = 12.0
	pdfTableHeaderH = 20.0
	pdfFooterTopY   = pdfPageHeight - 42.0
)

type pdfFontPair struct {
	regular string
	bold    string
}

type preparedPDFRow struct {
	cells      []string
	noteLines  []string
	noteColIdx int
	height     float64
}

func resolvePDFFontPaths() (pdfFontPair, error) {
	regularCandidates := []string{
		strings.TrimSpace(os.Getenv("PDF_FONT_PATH")),
		"/usr/share/fonts/droid-nonlatin/DroidSansFallbackFull.ttf",
		"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
		"/usr/share/fonts/droid-nonlatin/DroidSansFallback.ttf",
		"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/droid/DroidSans.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
	}
	boldCandidates := []string{
		"/usr/share/fonts/droid/DroidSans-Bold.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
	}

	var regular string
	for _, p := range regularCandidates {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			regular = p
			break
		}
	}
	if regular == "" {
		return pdfFontPair{}, fmt.Errorf("no TrueType font found for PDF generation")
	}

	bold := regular
	for _, p := range boldCandidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			bold = p
			break
		}
	}
	return pdfFontPair{regular: regular, bold: bold}, nil
}

// GenerateStatementPDF renders a multi-page A4 PDF statement with embedded CJK/Latin TrueType fonts,
// multi-line wrapped notes, and the app logo.
func GenerateStatementPDF(title, subtitle string, headers []string, rows [][]string, summaryLines []string) (*bytes.Buffer, error) {
	fonts, err := resolvePDFFontPaths()
	if err != nil {
		return nil, err
	}

	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	if err := pdf.AddTTFFont("sans", fonts.regular); err != nil {
		return nil, fmt.Errorf("add regular font: %w", err)
	}
	if err := pdf.AddTTFFont("sans-bold", fonts.bold); err != nil {
		if err := pdf.AddTTFFont("sans-bold", fonts.regular); err != nil {
			return nil, fmt.Errorf("add bold font: %w", err)
		}
	}

	var logoHolder gopdf.ImageHolder
	if len(pdfLogoPNG) > 0 {
		if holder, imgErr := gopdf.ImageHolderByBytes(pdfLogoPNG); imgErr == nil {
			logoHolder = holder
		}
	}

	colWidths := computePDFColumnWidths(pdf, headers, rows, pdfUsableWidth)
	noteColIdx := findNoteColumnIndex(headers)
	prepared := preparePDFRows(pdf, headers, rows, colWidths, noteColIdx)
	pages := paginatePreparedPDFRows(prepared, len(headers) > 0, summaryLines)
	totalPages := len(pages)

	for i, pageRows := range pages {
		pdf.AddPage()
		if err := renderPDFPage(
			pdf,
			logoHolder,
			i+1,
			totalPages,
			title,
			subtitle,
			headers,
			pageRows,
			len(rows) == 0,
			summaryLines,
			colWidths,
		); err != nil {
			return nil, err
		}
	}

	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("write pdf: %w", err)
	}
	return &buf, nil
}

func findNoteColumnIndex(headers []string) int {
	for i, h := range headers {
		if strings.EqualFold(strings.TrimSpace(cleanPDFText(h)), "note") {
			return i
		}
	}
	return -1
}

func preparePDFRows(pdf *gopdf.GoPdf, headers []string, rows [][]string, colWidths []float64, noteColIdx int) []preparedPDFRow {
	if len(rows) == 0 {
		return nil
	}
	out := make([]preparedPDFRow, 0, len(rows))
	for _, row := range rows {
		cells := make([]string, len(headers))
		for col := range headers {
			if col < len(row) {
				cells[col] = cleanPDFText(row[col])
			}
		}

		var noteLines []string
		rowH := pdfRowHeight
		if noteColIdx >= 0 && noteColIdx < len(colWidths) {
			noteLines = wrapPDFTextToWidth(pdf, false, 8.5, cells[noteColIdx], colWidths[noteColIdx]-8)
			if len(noteLines) > 1 {
				needed := float64(len(noteLines))*pdfNoteLineH + 7.0
				if needed > rowH {
					rowH = needed
				}
			}
		}

		out = append(out, preparedPDFRow{
			cells:      cells,
			noteLines:  noteLines,
			noteColIdx: noteColIdx,
			height:     rowH,
		})
	}
	return out
}

func summaryCardHeight(summaryLines []string) float64 {
	if len(summaryLines) == 0 {
		return 0
	}
	cols := 2
	if len(summaryLines) == 1 {
		cols = 1
	}
	numRows := (len(summaryLines) + cols - 1) / cols
	return float64(numRows)*18.0 + 12.0
}

func pageStartY(pageNum int, hasHeaders bool, summaryLines []string) float64 {
	y := 32.0
	if pageNum == 1 {
		y += 38 + 12
		if len(summaryLines) > 0 {
			y += summaryCardHeight(summaryLines) + 12
		}
	} else {
		y += 24 + 12
	}
	if hasHeaders {
		y += pdfTableHeaderH
	}
	return y
}

func paginatePreparedPDFRows(rows []preparedPDFRow, hasHeaders bool, summaryLines []string) [][]preparedPDFRow {
	if len(rows) == 0 {
		return [][]preparedPDFRow{{}}
	}

	pages := make([][]preparedPDFRow, 0, 4)
	pageNum := 1
	curY := pageStartY(pageNum, hasHeaders, summaryLines)
	var current []preparedPDFRow

	for _, row := range rows {
		if len(current) > 0 && curY+row.height > pdfFooterTopY {
			pages = append(pages, current)
			current = nil
			pageNum++
			curY = pageStartY(pageNum, hasHeaders, summaryLines)
		}
		current = append(current, row)
		curY += row.height
	}
	if len(current) > 0 {
		pages = append(pages, current)
	}
	return pages
}

func setPDFFontForText(pdf *gopdf.GoPdf, preferBold bool, size float64, text string) {
	family := "sans"
	if preferBold && isPrintableASCII(text) {
		family = "sans-bold"
	}
	_ = pdf.SetFont(family, "", size)
}

func computePDFColumnWidths(pdf *gopdf.GoPdf, headers []string, rows [][]string, totalWidth float64) []float64 {
	n := len(headers)
	if n == 0 {
		return nil
	}

	widths := make([]float64, n)
	noteCol := -1
	otherSum := 0.0

	for col := 0; col < n; col++ {
		hClean := cleanPDFText(headers[col])
		setPDFFontForText(pdf, true, 8.5, hClean)
		maxW, _ := pdf.MeasureTextWidth(hClean)
		maxW += 10

		for _, row := range rows {
			if col < len(row) {
				cell := cleanPDFText(row[col])
				setPDFFontForText(pdf, false, 8.5, cell)
				if w, _ := pdf.MeasureTextWidth(cell); w+10 > maxW {
					maxW = w + 10
				}
			}
		}

		lower := strings.ToLower(strings.TrimSpace(hClean))
		switch lower {
		case "note":
			noteCol = col
			continue
		case "no.":
			widths[col] = clampFloat(maxW, 26, 32)
		case "date":
			widths[col] = clampFloat(maxW, 58, 64)
		case "type":
			widths[col] = clampFloat(maxW, 46, 52)
		case "income", "expense", "balance":
			widths[col] = clampFloat(maxW, 52, 68)
		case "category":
			widths[col] = clampFloat(maxW, 64, 86)
		default:
			widths[col] = clampFloat(maxW, 42, 90)
		}
		otherSum += widths[col]
	}

	if noteCol >= 0 {
		remaining := totalWidth - otherSum
		if remaining >= 110 {
			widths[noteCol] = remaining
			return widths
		}
		widths[noteCol] = 140
		otherSum += 140
	}

	if otherSum > 0 {
		scale := totalWidth / otherSum
		for col := 0; col < n; col++ {
			widths[col] *= scale
		}
	}
	return widths
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func renderPDFPage(
	pdf *gopdf.GoPdf,
	logo gopdf.ImageHolder,
	pageNum int,
	totalPages int,
	title string,
	subtitle string,
	headers []string,
	pageRows []preparedPDFRow,
	noData bool,
	summaryLines []string,
	colWidths []float64,
) error {
	y := 32.0

	if pageNum == 1 {
		textX := pdfMarginX
		if logo != nil {
			_ = pdf.ImageByHolder(logo, pdfMarginX, y, &gopdf.Rect{W: 30, H: 30})
			textX += 38
		}
		maxHeaderW := (pdfMarginX + pdfUsableWidth) - textX

		titleText := truncatePDFTextToWidth(pdf, true, 16, cleanPDFText(title), maxHeaderW)
		pdf.SetTextColor(17, 24, 39)
		setPDFFontForText(pdf, true, 16, titleText)
		pdf.SetXY(textX, y+1)
		_ = pdf.Cell(nil, titleText)

		if subtitle != "" {
			subText := truncatePDFTextToWidth(pdf, false, 9, cleanPDFText(subtitle), maxHeaderW)
			pdf.SetTextColor(75, 85, 99)
			setPDFFontForText(pdf, false, 9, subText)
			pdf.SetXY(textX, y+20)
			_ = pdf.Cell(nil, subText)
		}

		y += 38
		pdf.SetStrokeColor(226, 232, 240)
		pdf.SetLineWidth(0.8)
		pdf.Line(pdfMarginX, y, pdfMarginX+pdfUsableWidth, y)
		y += 12

		if len(summaryLines) > 0 {
			y = renderPDFSummaryCard(pdf, pdfMarginX, y, pdfUsableWidth, summaryLines)
			y += 12
		}
	} else {
		textX := pdfMarginX
		if logo != nil {
			_ = pdf.ImageByHolder(logo, pdfMarginX, y, &gopdf.Rect{W: 18, H: 18})
			textX += 24
		}
		continued := cleanPDFText(title)
		if continued != "" {
			continued += " (continued)"
		}
		pdf.SetTextColor(17, 24, 39)
		setPDFFontForText(pdf, true, 11.5, continued)
		pdf.SetXY(textX, y+3)
		_ = pdf.Cell(nil, continued)

		y += 24
		pdf.SetStrokeColor(226, 232, 240)
		pdf.SetLineWidth(0.6)
		pdf.Line(pdfMarginX, y, pdfMarginX+pdfUsableWidth, y)
		y += 12
	}

	if len(headers) > 0 {
		pdf.SetFillColor(241, 245, 249)
		pdf.RectFromUpperLeftWithStyle(pdfMarginX, y, pdfUsableWidth, pdfTableHeaderH, "F")

		pdf.SetTextColor(30, 41, 59)
		x := pdfMarginX
		for col, h := range headers {
			w := colWidths[col]
			hText := truncatePDFTextToWidth(pdf, true, 8.5, cleanPDFText(h), w-8)
			setPDFFontForText(pdf, true, 8.5, hText)
			drawPDFCellText(pdf, hText, x, y+5.5, w, isNumericColumnHeader(h))
			x += w
		}
		y += pdfTableHeaderH
		pdf.SetStrokeColor(203, 213, 225)
		pdf.SetLineWidth(0.6)
		pdf.Line(pdfMarginX, y, pdfMarginX+pdfUsableWidth, y)
	}

	if noData && pageNum == 1 {
		pdf.SetTextColor(100, 116, 139)
		setPDFFontForText(pdf, false, 9, "No transactions found for the selected period.")
		pdf.SetXY(pdfMarginX+6, y+8)
		_ = pdf.Cell(nil, "No transactions found for the selected period.")
	} else {
		for rowIdx, row := range pageRows {
			if rowIdx%2 == 1 {
				pdf.SetFillColor(248, 250, 252)
				pdf.RectFromUpperLeftWithStyle(pdfMarginX, y, pdfUsableWidth, row.height, "F")
			}
			pdf.SetTextColor(31, 41, 55)
			x := pdfMarginX
			for col, h := range headers {
				w := colWidths[col]
				if col == row.noteColIdx && len(row.noteLines) > 0 {
					for lineIdx, lineText := range row.noteLines {
						setPDFFontForText(pdf, false, 8.5, lineText)
						drawPDFCellText(pdf, lineText, x, y+5+float64(lineIdx)*pdfNoteLineH, w, false)
					}
				} else {
					val := ""
					if col < len(row.cells) {
						val = row.cells[col]
					}
					cellText := truncatePDFTextToWidth(pdf, false, 8.5, val, w-8)
					setPDFFontForText(pdf, false, 8.5, cellText)
					drawPDFCellText(pdf, cellText, x, y+5, w, isNumericColumnHeader(h))
				}
				x += w
			}
			y += row.height
			pdf.SetStrokeColor(229, 231, 235)
			pdf.SetLineWidth(0.35)
			pdf.Line(pdfMarginX, y, pdfMarginX+pdfUsableWidth, y)
		}
	}

	footerText := fmt.Sprintf("Page %d of %d", pageNum, totalPages)
	pdf.SetTextColor(107, 114, 128)
	setPDFFontForText(pdf, false, 8, footerText)
	pdf.SetXY(pdfMarginX, pdfPageHeight-28)
	_ = pdf.Cell(nil, footerText)
	return nil
}

func renderPDFSummaryCard(pdf *gopdf.GoPdf, x, y, width float64, lines []string) float64 {
	cols := 2
	if len(lines) == 1 {
		cols = 1
	}
	cardH := summaryCardHeight(lines)

	pdf.SetFillColor(248, 250, 252)
	pdf.SetStrokeColor(226, 232, 240)
	pdf.SetLineWidth(0.6)
	pdf.RectFromUpperLeftWithStyle(x, y, width, cardH, "FD")

	colW := (width - 20) / float64(cols)
	for i, line := range lines {
		col := i % cols
		row := i / cols
		cx := x + 10 + float64(col)*colW
		cy := y + 8 + float64(row)*18.0

		cleaned := cleanPDFText(line)
		label, val, hasColon := strings.Cut(cleaned, ":")
		if !hasColon {
			pdf.SetTextColor(31, 41, 55)
			setPDFFontForText(pdf, false, 9, cleaned)
			pdf.SetXY(cx, cy)
			_ = pdf.Cell(nil, cleaned)
			continue
		}

		labelWithColon := strings.TrimSpace(label) + ": "
		valTrimmed := strings.TrimSpace(val)

		pdf.SetTextColor(100, 116, 139)
		setPDFFontForText(pdf, false, 9, labelWithColon)
		pdf.SetXY(cx, cy)
		_ = pdf.Cell(nil, labelWithColon)
		lw, _ := pdf.MeasureTextWidth(labelWithColon)

		lowerLabel := strings.ToLower(label)
		switch {
		case strings.Contains(lowerLabel, "income"):
			pdf.SetTextColor(21, 128, 61)
		case strings.Contains(lowerLabel, "expense"):
			pdf.SetTextColor(185, 28, 28)
		default:
			pdf.SetTextColor(17, 24, 39)
		}
		setPDFFontForText(pdf, true, 9, valTrimmed)
		pdf.SetXY(cx+lw, cy)
		_ = pdf.Cell(nil, valTrimmed)
	}

	return y + cardH
}

func drawPDFCellText(pdf *gopdf.GoPdf, text string, colX, textY, colW float64, rightAlign bool) {
	if text == "" {
		return
	}
	if !rightAlign {
		pdf.SetXY(colX+4, textY)
		_ = pdf.Cell(nil, text)
		return
	}
	tw, _ := pdf.MeasureTextWidth(text)
	startX := colX + colW - 4 - tw
	if startX < colX+2 {
		startX = colX + 2
	}
	pdf.SetXY(startX, textY)
	_ = pdf.Cell(nil, text)
}

func isNumericColumnHeader(header string) bool {
	switch strings.ToLower(strings.TrimSpace(header)) {
	case "income", "expense", "balance":
		return true
	default:
		return false
	}
}

func wrapPDFTextToWidth(pdf *gopdf.GoPdf, preferBold bool, size float64, s string, maxWidth float64) []string {
	if s == "" || maxWidth <= 0 {
		return nil
	}
	setPDFFontForText(pdf, preferBold, size, s)
	if w, _ := pdf.MeasureTextWidth(s); w <= maxWidth {
		return []string{s}
	}

	runes := []rune(s)
	var lines []string
	start := 0

	for start < len(runes) {
		for start < len(runes) && runes[start] == ' ' {
			start++
		}
		if start >= len(runes) {
			break
		}

		end := start + 1
		lastSpace := -1
		for end <= len(runes) {
			if runes[end-1] == ' ' {
				lastSpace = end - 1
			}
			candidate := string(runes[start:end])
			setPDFFontForText(pdf, preferBold, size, candidate)
			if w, _ := pdf.MeasureTextWidth(candidate); w > maxWidth {
				break
			}
			end++
		}

		if end > len(runes) {
			lines = append(lines, strings.TrimSpace(string(runes[start:])))
			break
		}

		splitAt := end - 1
		if splitAt <= start {
			splitAt = start + 1
		} else if lastSpace > start {
			splitAt = lastSpace
		}

		line := strings.TrimSpace(string(runes[start:splitAt]))
		if line != "" {
			lines = append(lines, line)
		}
		start = splitAt
	}

	return lines
}

func truncatePDFTextToWidth(pdf *gopdf.GoPdf, preferBold bool, size float64, s string, maxWidth float64) string {
	if s == "" || maxWidth <= 0 {
		return ""
	}
	setPDFFontForText(pdf, preferBold, size, s)
	if w, _ := pdf.MeasureTextWidth(s); w <= maxWidth {
		return s
	}

	runes := []rune(s)
	const ellipsis = "..."
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		candidate := string(runes) + ellipsis
		setPDFFontForText(pdf, preferBold, size, candidate)
		if w, _ := pdf.MeasureTextWidth(candidate); w <= maxWidth {
			return candidate
		}
	}
	return ""
}

func cleanPDFText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func isPrintableASCII(s string) bool {
	for _, r := range s {
		if r < 32 || r > 126 {
			return false
		}
	}
	return true
}
