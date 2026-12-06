package bot

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/internal/i18n"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func buildLanguagePrompt(langCode string, languages []model.Language) messaging_api.MessageInterface {
	actions := make([]messaging_api.ActionInterface, 0, len(languages))
	for _, lang := range languages {
		data, _ := json.Marshal(map[string]any{"language": lang.ID})
		actions = append(actions, &messaging_api.PostbackAction{
			Label: lang.Name,
			Data:  string(data),
		})
	}
	text := i18n.T(langCode, "prompt_language_text")
	return &messaging_api.TemplateMessage{
		AltText: text,
		Template: &messaging_api.ButtonsTemplate{
			Title:   i18n.T(langCode, "prompt_language_title"),
			Text:    text,
			Actions: actions,
		},
	}
}

func buildCurrencyPrompt(langCode string, currencies []model.Currency) messaging_api.MessageInterface {
	limit := len(currencies)
	if limit > 13 {
		limit = 13
	}
	items := make([]messaging_api.QuickReplyItem, 0, limit)
	for i := 0; i < limit; i++ {
		cur := currencies[i]
		data, _ := json.Marshal(map[string]any{"currency": cur.ID})
		items = append(items, messaging_api.QuickReplyItem{
			Type: "action",
			Action: &messaging_api.PostbackAction{
				Label: fmt.Sprintf("%s (%s)", cur.Code, cur.Symbol),
				Data:  string(data),
			},
		})
	}
	return &messaging_api.TextMessage{
		Text: i18n.T(langCode, "prompt_currency_text"),
		QuickReply: &messaging_api.QuickReply{
			Items: items,
		},
	}
}

func buildDatePrompt(langCode string, now time.Time) messaging_api.MessageInterface {
	todayStr := now.Format("2006-01-02")
	todayData, _ := json.Marshal(map[string]any{"action": "date-select", "date": todayStr})
	pickerData, _ := json.Marshal(map[string]any{"action": "date-select"})

	return &messaging_api.TemplateMessage{
		AltText: i18n.T(langCode, "prompt_date_alt"),
		Template: &messaging_api.ButtonsTemplate{
			Title: i18n.T(langCode, "prompt_date_title"),
			Text:  i18n.T(langCode, "prompt_date_text"),
			Actions: []messaging_api.ActionInterface{
				&messaging_api.PostbackAction{
					Label: i18n.T(langCode, "btn_today", now.Format("1/2")),
					Data:  string(todayData),
				},
				&messaging_api.DatetimePickerAction{
					Label: i18n.T(langCode, "btn_select_date"),
					Mode:  "date",
					Data:  string(pickerData),
					Max:   todayStr,
				},
			},
		},
	}
}

func buildCategoryQuickReply(langCode string, categories []model.Category) messaging_api.MessageInterface {
	items := make([]messaging_api.QuickReplyItem, 0, len(categories))
	for _, cat := range categories {
		data, _ := json.Marshal(map[string]any{"action": "category-select", "category": cat.ID})
		items = append(items, messaging_api.QuickReplyItem{
			Type: "action",
			Action: &messaging_api.PostbackAction{
				Label:       i18n.CategoryLabel(langCode, cat.Name),
				Data:        string(data),
				InputOption: messaging_api.PostbackActionINPUT_OPTION_OPEN_KEYBOARD,
			},
		})
	}
	return &messaging_api.TextMessage{
		Text: i18n.T(langCode, "prompt_category"),
		QuickReply: &messaging_api.QuickReply{
			Items: items,
		},
	}
}

func buildReceiptFlex(langCode string, tx *model.Transaction, currencySymbol string, decimals int, liffURL string) messaging_api.MessageInterface {
	dateStr := ""
	if tx.Date != nil {
		dateStr = tx.Date.Format("2006/01/02")
	}
	catName := ""
	if tx.Category != nil {
		catName = i18n.CategoryLabel(langCode, tx.Category.Name)
	}
	typeKey := "type_expense"
	if tx.Type == model.TypeIncome {
		typeKey = "type_income"
	}
	typeLabel := i18n.T(langCode, typeKey)

	row := func(label, value string) messaging_api.FlexComponentInterface {
		return &messaging_api.FlexBox{
			Layout:  messaging_api.FlexBoxLAYOUT_BASELINE,
			Spacing: "sm",
			Contents: []messaging_api.FlexComponentInterface{
				&messaging_api.FlexText{Text: label, Color: "#aaaaaa", Size: "sm", Flex: 2},
				&messaging_api.FlexText{Text: value, Color: "#666666", Size: "sm", Flex: 4, Wrap: true},
			},
		}
	}

	body := &messaging_api.FlexBox{
		Layout: messaging_api.FlexBoxLAYOUT_VERTICAL,
		Contents: []messaging_api.FlexComponentInterface{
			&messaging_api.FlexText{Text: typeLabel, Weight: messaging_api.FlexTextWEIGHT_BOLD, Size: "xl"},
			&messaging_api.FlexBox{
				Layout:  messaging_api.FlexBoxLAYOUT_VERTICAL,
				Margin:  "lg",
				Spacing: "sm",
				Contents: []messaging_api.FlexComponentInterface{
					row(i18n.T(langCode, "label_date"), dateStr),
					row(i18n.T(langCode, "label_category"), catName),
					row(i18n.T(langCode, "label_amount"), fmt.Sprintf("%s %s", currencySymbol, formatAmount(tx.Amount, decimals))),
					row(i18n.T(langCode, "label_note"), tx.Note),
				},
			},
		},
	}
	if liffURL != "" {
		body.Action = &messaging_api.UriAction{Label: i18n.T(langCode, "open_dashboard"), Uri: liffURL}
	}

	undoBytes, _ := json.Marshal(map[string]any{
		"action": "undo",
		"tx_id":  tx.ID,
	})
	footerContents := []messaging_api.FlexComponentInterface{
		&messaging_api.FlexButton{
			Style:  messaging_api.FlexButtonSTYLE_SECONDARY,
			Height: "sm",
			Action: &messaging_api.PostbackAction{
				Label: i18n.T(langCode, "btn_undo"),
				Data:  string(undoBytes),
			},
		},
	}
	if liffURL != "" {
		footerContents = append(footerContents, &messaging_api.FlexButton{
			Style:  messaging_api.FlexButtonSTYLE_LINK,
			Height: "sm",
			Action: &messaging_api.UriAction{
				Label: i18n.T(langCode, "open_dashboard"),
				Uri:   liffURL,
			},
		})
	}

	return &messaging_api.FlexMessage{
		AltText: typeLabel,
		Contents: &messaging_api.FlexBubble{
			Body: body,
			Footer: &messaging_api.FlexBox{
				Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
				Spacing:  "sm",
				Contents: footerContents,
			},
		},
	}
}

type CategoryBreakdown struct {
	Name    string
	Amount  float64
	Percent float64
}

func buildMonthlyReportFlex(
	langCode string,
	year, month int,
	income, expense, balance float64,
	topCategories []CategoryBreakdown,
	currencySymbol string,
	decimals int,
	liffURL string,
) messaging_api.MessageInterface {
	title := i18n.T(langCode, "report_title", fmt.Sprintf("%04d-%02d", year, month))

	summaryRow := func(label, value, color string) messaging_api.FlexComponentInterface {
		return &messaging_api.FlexBox{
			Layout:  messaging_api.FlexBoxLAYOUT_BASELINE,
			Spacing: "sm",
			Contents: []messaging_api.FlexComponentInterface{
				&messaging_api.FlexText{Text: label, Color: "#aaaaaa", Size: "sm", Flex: 2},
				&messaging_api.FlexText{
					Text:   value,
					Color:  color,
					Size:   "sm",
					Flex:   4,
					Weight: messaging_api.FlexTextWEIGHT_BOLD,
					Align:  messaging_api.FlexTextALIGN_END,
				},
			},
		}
	}

	contents := []messaging_api.FlexComponentInterface{
		&messaging_api.FlexText{Text: title, Weight: messaging_api.FlexTextWEIGHT_BOLD, Size: "lg", Wrap: true},
		&messaging_api.FlexBox{
			Layout:  messaging_api.FlexBoxLAYOUT_VERTICAL,
			Margin:  "lg",
			Spacing: "sm",
			Contents: []messaging_api.FlexComponentInterface{
				summaryRow(i18n.T(langCode, "report_income"), fmt.Sprintf("%s %s", currencySymbol, formatAmount(income, decimals)), "#16a34a"),
				summaryRow(i18n.T(langCode, "report_expense"), fmt.Sprintf("%s %s", currencySymbol, formatAmount(expense, decimals)), "#dc2626"),
				summaryRow(i18n.T(langCode, "report_balance"), fmt.Sprintf("%s %s", currencySymbol, formatAmount(balance, decimals)), "#111111"),
			},
		},
		&messaging_api.FlexSeparator{Margin: "lg"},
		&messaging_api.FlexText{
			Text:   i18n.T(langCode, "report_top_categories"),
			Weight: messaging_api.FlexTextWEIGHT_BOLD,
			Size:   "sm",
			Margin: "lg",
			Color:  "#333333",
		},
	}

	if len(topCategories) == 0 {
		contents = append(contents, &messaging_api.FlexText{
			Text:   i18n.T(langCode, "report_no_expenses"),
			Size:   "sm",
			Color:  "#888888",
			Wrap:   true,
			Margin: "sm",
		})
	} else {
		limit := len(topCategories)
		if limit > 5 {
			limit = 5
		}
		catRows := make([]messaging_api.FlexComponentInterface, 0, limit)
		for i := 0; i < limit; i++ {
			cat := topCategories[i]
			line := fmt.Sprintf("%s — %s %s (%.0f%%)", cat.Name, currencySymbol, formatAmount(cat.Amount, decimals), cat.Percent)
			catRows = append(catRows, &messaging_api.FlexText{
				Text:  line,
				Size:  "sm",
				Color: "#555555",
				Wrap:  true,
			})
		}
		contents = append(contents, &messaging_api.FlexBox{
			Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
			Margin:   "sm",
			Spacing:  "xs",
			Contents: catRows,
		})
	}

	bubble := &messaging_api.FlexBubble{
		Body: &messaging_api.FlexBox{
			Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
			Contents: contents,
		},
	}
	if liffURL != "" {
		bubble.Footer = &messaging_api.FlexBox{
			Layout: messaging_api.FlexBoxLAYOUT_VERTICAL,
			Contents: []messaging_api.FlexComponentInterface{
				&messaging_api.FlexButton{
					Style:  messaging_api.FlexButtonSTYLE_LINK,
					Height: "sm",
					Action: &messaging_api.UriAction{
						Label: i18n.T(langCode, "open_dashboard"),
						Uri:   liffURL,
					},
				},
			},
		}
	}

	return &messaging_api.FlexMessage{
		AltText:  title,
		Contents: bubble,
	}
}

func formatAmount(amount float64, decimals int) string {
	if decimals < 0 {
		decimals = 0
	}
	neg := amount < 0
	if neg {
		amount = -amount
	}
	factor := math.Pow10(decimals)
	rounded := math.Round(amount*factor) / factor
	if rounded == 0 {
		neg = false
	}
	formatted := fmt.Sprintf("%.*f", decimals, rounded)
	parts := strings.SplitN(formatted, ".", 2)
	intPart := parts[0]

	var out []byte
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(c))
	}

	res := string(out)
	if len(parts) == 2 && decimals > 0 {
		res += "." + parts[1]
	}
	if neg {
		return "-" + res
	}
	return res
}
