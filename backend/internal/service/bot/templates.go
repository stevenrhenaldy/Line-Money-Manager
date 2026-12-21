package bot

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/receipt"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
)

func buildLanguagePrompt(langCode string, languages []model.Language) messaging_api.MessageInterface {
	text := i18n.T(langCode, "prompt_language_text")
	if len(languages) == 0 {
		return &messaging_api.TextMessage{Text: text}
	}
	limit := len(languages)
	if limit > 4 {
		limit = 4
	}
	actions := make([]messaging_api.ActionInterface, 0, limit)
	for i := 0; i < limit; i++ {
		lang := languages[i]
		data, _ := json.Marshal(map[string]any{"language": lang.ID})
		actions = append(actions, &messaging_api.PostbackAction{
			Label: lang.Name,
			Data:  string(data),
		})
	}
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
	text := i18n.T(langCode, "prompt_currency_text")
	if len(currencies) == 0 {
		return &messaging_api.TextMessage{Text: text}
	}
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
		Text: text,
		QuickReply: &messaging_api.QuickReply{
			Items: items,
		},
	}
}

type timezoneOption struct {
	ID    string
	Label string
}

// 13 curated IANA zones (LINE QuickReply maximum) with <= 20-char labels.
var onboardingTimezones = []timezoneOption{
	{ID: "Asia/Taipei", Label: "Taipei (UTC+8)"},
	{ID: "Asia/Jakarta", Label: "Jakarta (UTC+7)"},
	{ID: "Asia/Tokyo", Label: "Tokyo (UTC+9)"},
	{ID: "Asia/Singapore", Label: "Singapore (UTC+8)"},
	{ID: "Asia/Kuala_Lumpur", Label: "Kuala Lumpur (+8)"},
	{ID: "Asia/Bangkok", Label: "Bangkok (UTC+7)"},
	{ID: "Asia/Seoul", Label: "Seoul (UTC+9)"},
	{ID: "Asia/Hong_Kong", Label: "Hong Kong (UTC+8)"},
	{ID: "Asia/Shanghai", Label: "Shanghai (UTC+8)"},
	{ID: "Australia/Sydney", Label: "Sydney (AEST)"},
	{ID: "Europe/London", Label: "London (GMT/BST)"},
	{ID: "America/New_York", Label: "New York (EST)"},
	{ID: "UTC", Label: "UTC"},
}

func buildTimezonePrompt(langCode string) messaging_api.MessageInterface {
	items := make([]messaging_api.QuickReplyItem, 0, len(onboardingTimezones))
	for _, tz := range onboardingTimezones {
		data, _ := json.Marshal(map[string]any{"timezone": tz.ID})
		items = append(items, messaging_api.QuickReplyItem{
			Type: "action",
			Action: &messaging_api.PostbackAction{
				Label: tz.Label,
				Data:  string(data),
			},
		})
	}
	return &messaging_api.TextMessage{
		Text: i18n.T(langCode, "prompt_timezone_text"),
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
	text := i18n.T(langCode, "prompt_category")
	if len(categories) == 0 {
		return &messaging_api.TextMessage{Text: text}
	}
	limit := len(categories)
	if limit > 13 {
		limit = 13
	}
	items := make([]messaging_api.QuickReplyItem, 0, limit)
	for i := 0; i < limit; i++ {
		cat := categories[i]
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
		Text: text,
		QuickReply: &messaging_api.QuickReply{
			Items: items,
		},
	}
}

func buildReceiptFlex(langCode string, tx *model.Transaction, currencySymbol string, decimals int, liffURL string, budgetWarning ...string) messaging_api.MessageInterface {
	dateStr := ""
	if tx.Date != nil {
		dateStr = tx.Date.Format("2006/01/02")
	}
	catName := ""
	if tx.Category != nil {
		catName = i18n.CategoryLabel(langCode, tx.Category.Name)
	}
	typeKey := "type_expense"
	tone := flexToneError
	amountColor := flexError
	if tx.Type == model.TypeIncome {
		typeKey = "type_income"
		tone = flexToneSuccess
		amountColor = flexSuccess
	}
	typeLabel := i18n.T(langCode, typeKey)
	badgeText := typeLabel
	if catName != "" {
		badgeText = typeLabel + " · " + catName
	}

	bodyContents := []messaging_api.FlexComponentInterface{
		flexBadge(badgeText, tone),
		&messaging_api.FlexText{
			Text:       formatFlexAmount(currencySymbol, tx.Amount, decimals),
			Size:       "xxl",
			Weight:     messaging_api.FlexTextWEIGHT_BOLD,
			Color:      amountColor,
			Align:      messaging_api.FlexTextALIGN_CENTER,
			Margin:     "md",
			AdjustMode: messaging_api.FlexTextADJUST_MODE_SHRINK_TO_FIT,
		},
	}
	if strings.TrimSpace(tx.Note) != "" {
		bodyContents = append(bodyContents, &messaging_api.FlexText{
			Text:   tx.Note,
			Size:   "md",
			Color:  flexText,
			Align:  messaging_api.FlexTextALIGN_CENTER,
			Wrap:   true,
			Margin: "sm",
		})
	}
	if dateStr != "" {
		bodyContents = append(bodyContents, &messaging_api.FlexText{
			Text:   dateStr,
			Size:   "sm",
			Color:  flexMuted,
			Align:  messaging_api.FlexTextALIGN_CENTER,
			Margin: "xs",
		})
	}
	if len(budgetWarning) > 0 && strings.TrimSpace(budgetWarning[0]) != "" {
		warn := strings.TrimSpace(budgetWarning[0])
		alertTone := flexToneWarning
		if strings.HasPrefix(warn, "🚨") {
			alertTone = flexToneError
		}
		alert := flexAlert(warn, alertTone)
		alert.Margin = "lg"
		bodyContents = append(bodyContents, alert)
	}

	body := &messaging_api.FlexBox{
		Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
		Contents: bodyContents,
	}
	if liffURL != "" {
		body.Action = &messaging_api.UriAction{Label: i18n.T(langCode, "open_dashboard"), Uri: liffURL}
	}

	undoBytes, _ := json.Marshal(map[string]any{
		"action": "undo",
		"tx_id":  tx.ID,
	})
	undo := flexSecondaryButton(&messaging_api.PostbackAction{
		Label: i18n.T(langCode, "btn_undo"),
		Data:  string(undoBytes),
	})
	footer := flexFooterButtons(undo)
	if liffURL != "" {
		footer = flexFooterButtons(undo, flexPrimaryButton(&messaging_api.UriAction{
			Label: i18n.T(langCode, "open_dashboard"),
			Uri:   liffURL,
		}))
	}

	return &messaging_api.FlexMessage{
		AltText: typeLabel,
		Contents: &messaging_api.FlexBubble{
			Body:   body,
			Footer: footer,
		},
	}
}

type CategoryBreakdown struct {
	Name    string
	Amount  float64
	Percent float64
}

// flexSegmentWeight converts a category percentage into a Flex weight for the
// stacked bar, so segments are proportional with a minimum of 1.
func flexSegmentWeight(percent float64) int32 {
	w := int32(math.Round(percent * 10))
	if w < 1 {
		w = 1
	}
	return w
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

	statTile := func(label, value, color string) messaging_api.FlexComponentInterface {
		return &messaging_api.FlexBox{
			Layout:          messaging_api.FlexBoxLAYOUT_VERTICAL,
			Flex:            1,
			BackgroundColor: flexSurface,
			CornerRadius:    "lg",
			PaddingAll:      "md",
			Spacing:         "xs",
			Contents: []messaging_api.FlexComponentInterface{
				&messaging_api.FlexText{
					Text:  label,
					Size:  "xxs",
					Color: flexMuted,
					Align: messaging_api.FlexTextALIGN_CENTER,
					Wrap:  true,
				},
				&messaging_api.FlexText{
					Text:       value,
					Size:       "sm",
					Weight:     messaging_api.FlexTextWEIGHT_BOLD,
					Color:      color,
					Align:      messaging_api.FlexTextALIGN_CENTER,
					AdjustMode: messaging_api.FlexTextADJUST_MODE_SHRINK_TO_FIT,
				},
			},
		}
	}

	balanceColor := flexSuccess
	if balance < 0 {
		balanceColor = flexError
	}

	contents := []messaging_api.FlexComponentInterface{
		&messaging_api.FlexText{
			Text:   title,
			Weight: messaging_api.FlexTextWEIGHT_BOLD,
			Size:   "lg",
			Color:  flexText,
			Wrap:   true,
		},
		&messaging_api.FlexBox{
			Layout:  messaging_api.FlexBoxLAYOUT_HORIZONTAL,
			Margin:  "lg",
			Spacing: "sm",
			Contents: []messaging_api.FlexComponentInterface{
				statTile(i18n.T(langCode, "report_income"), formatFlexAmount(currencySymbol, income, decimals), flexSuccess),
				statTile(i18n.T(langCode, "report_expense"), formatFlexAmount(currencySymbol, expense, decimals), flexError),
				statTile(i18n.T(langCode, "report_balance"), formatFlexAmount(currencySymbol, balance, decimals), balanceColor),
			},
		},
		&messaging_api.FlexText{
			Text:   i18n.T(langCode, "report_top_categories"),
			Weight: messaging_api.FlexTextWEIGHT_BOLD,
			Size:   "sm",
			Color:  flexText,
			Margin: "xl",
		},
	}

	if len(topCategories) == 0 {
		contents = append(contents, &messaging_api.FlexText{
			Text:   i18n.T(langCode, "report_no_expenses"),
			Size:   "sm",
			Color:  flexMuted,
			Wrap:   true,
			Margin: "md",
		})
	} else {
		limit := len(topCategories)
		if limit > 5 {
			limit = 5
		}

		segments := make([]messaging_api.FlexComponentInterface, 0, limit)
		rows := make([]messaging_api.FlexComponentInterface, 0, limit)
		for i := 0; i < limit; i++ {
			cat := topCategories[i]
			color := flexCategoryColor(i)
			segments = append(segments, &messaging_api.FlexBox{
				Layout:          messaging_api.FlexBoxLAYOUT_VERTICAL,
				Flex:            flexSegmentWeight(cat.Percent),
				BackgroundColor: color,
				Contents:        []messaging_api.FlexComponentInterface{&messaging_api.FlexFiller{Flex: 1}},
			})
			rows = append(rows, &messaging_api.FlexBox{
				Layout:     messaging_api.FlexBoxLAYOUT_HORIZONTAL,
				AlignItems: messaging_api.FlexBoxALIGN_ITEMS_CENTER,
				Contents: []messaging_api.FlexComponentInterface{
					&messaging_api.FlexBox{
						Layout:          messaging_api.FlexBoxLAYOUT_VERTICAL,
						Width:           "8px",
						Height:          "8px",
						CornerRadius:    "xxl",
						BackgroundColor: color,
						Flex:            0,
						Contents:        []messaging_api.FlexComponentInterface{&messaging_api.FlexFiller{Flex: 1}},
					},
					&messaging_api.FlexText{
						Text:   cat.Name,
						Size:   "sm",
						Color:  flexText,
						Wrap:   true,
						Flex:   4,
						Margin: "md",
					},
					&messaging_api.FlexText{
						Text:   formatFlexAmount(currencySymbol, cat.Amount, decimals),
						Size:   "sm",
						Weight: messaging_api.FlexTextWEIGHT_BOLD,
						Color:  flexText,
						Align:  messaging_api.FlexTextALIGN_END,
						Flex:   4,
					},
					&messaging_api.FlexText{
						Text:   fmt.Sprintf("%.1f%%", cat.Percent),
						Size:   "xs",
						Color:  flexMuted,
						Align:  messaging_api.FlexTextALIGN_END,
						Flex:   2,
						Margin: "md",
					},
				},
			})
		}
		contents = append(contents,
			&messaging_api.FlexBox{
				Layout:       messaging_api.FlexBoxLAYOUT_HORIZONTAL,
				Height:       "8px",
				CornerRadius: "xs",
				Margin:       "md",
				Contents:     segments,
			},
			&messaging_api.FlexBox{
				Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
				Margin:   "md",
				Spacing:  "sm",
				Contents: rows,
			},
		)
	}

	bubble := &messaging_api.FlexBubble{
		Body: &messaging_api.FlexBox{
			Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
			Contents: contents,
		},
	}
	if liffURL != "" {
		bubble.Footer = flexFooterButtons(flexPrimaryButton(&messaging_api.UriAction{
			Label: i18n.T(langCode, "open_dashboard"),
			Uri:   liffURL,
		}))
	}

	return &messaging_api.FlexMessage{
		AltText:  title,
		Contents: bubble,
	}
}

func buildReceiptConfirmationFlex(langCode string, draft *ReceiptDraft, currencySymbol string, decimals int) messaging_api.MessageInterface {
	isQR := draft.Source == receipt.SourceTaiwanQR || strings.Contains(strings.ToLower(draft.Source), "qr")
	sourceLabel := i18n.T(langCode, "receipt_source_ai")
	tone := flexToneInfo
	if isQR {
		sourceLabel = i18n.T(langCode, "receipt_source_qr")
		tone = flexToneSuccess
	}

	title := i18n.T(langCode, "receipt_confirm_title")

	orDash := func(value string) string {
		if strings.TrimSpace(value) == "" {
			return "-"
		}
		return value
	}

	catLabel := "-"
	if strings.TrimSpace(draft.CategoryName) != "" {
		catLabel = i18n.CategoryLabel(langCode, draft.CategoryName)
	}

	detailRows := []messaging_api.FlexComponentInterface{
		flexDetailRow(i18n.T(langCode, "label_date"), orDash(draft.Date)),
		flexDetailRow(i18n.T(langCode, "label_category"), orDash(catLabel)),
		flexDetailRow(i18n.T(langCode, "label_note"), orDash(draft.Note)),
	}
	if strings.TrimSpace(draft.InvoiceNumber) != "" {
		detailRows = append(detailRows, flexDetailRow(invoiceLabel(langCode), orDash(draft.InvoiceNumber)))
	}

	bodyContents := make([]messaging_api.FlexComponentInterface, 0, 3)
	if strings.TrimSpace(draft.DuplicateOfDate) != "" {
		bodyContents = append(bodyContents, flexAlert(
			i18n.T(langCode, "receipt_duplicate_warn", draft.InvoiceNumber, draft.DuplicateOfDate),
			flexToneError,
		))
	}
	bodyContents = append(bodyContents,
		&messaging_api.FlexText{
			Text:       formatFlexAmount(currencySymbol, draft.Amount, decimals),
			Size:       "xxl",
			Weight:     messaging_api.FlexTextWEIGHT_BOLD,
			Color:      flexError,
			Align:      messaging_api.FlexTextALIGN_CENTER,
			Margin:     "md",
			AdjustMode: messaging_api.FlexTextADJUST_MODE_SHRINK_TO_FIT,
		},
		&messaging_api.FlexBox{
			Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
			Margin:   "lg",
			Spacing:  "sm",
			Contents: detailRows,
		},
	)

	confirmData, _ := json.Marshal(map[string]any{
		"action":   "receipt_confirm",
		"draft_id": draft.ID,
	})
	changeCatData, _ := json.Marshal(map[string]any{
		"action":   "receipt_change_cat",
		"draft_id": draft.ID,
	})
	cancelData, _ := json.Marshal(map[string]any{
		"action":   "receipt_cancel",
		"draft_id": draft.ID,
	})

	confirmBtn := flexPrimaryButton(&messaging_api.PostbackAction{
		Label: textutil.TruncateRunes(i18n.T(langCode, "receipt_confirm_btn"), 20, false),
		Data:  string(confirmData),
	})
	changeBtn := flexSecondaryButton(&messaging_api.PostbackAction{
		Label: textutil.TruncateRunes(i18n.T(langCode, "receipt_change_cat_btn"), 20, false),
		Data:  string(changeCatData),
	})
	cancelBtn := &messaging_api.FlexButton{
		Style:  messaging_api.FlexButtonSTYLE_LINK,
		Color:  flexMuted,
		Height: "sm",
		Action: &messaging_api.PostbackAction{
			Label: textutil.TruncateRunes(i18n.T(langCode, "receipt_cancel_btn"), 20, false),
			Data:  string(cancelData),
		},
	}

	return &messaging_api.FlexMessage{
		AltText: fmt.Sprintf("%s: %s %s", title, currencySymbol, money.Format(draft.Amount, decimals)),
		Contents: &messaging_api.FlexBubble{
			Header: &messaging_api.FlexBox{
				Layout:        messaging_api.FlexBoxLAYOUT_VERTICAL,
				Spacing:       "sm",
				PaddingBottom: "none",
				Contents: []messaging_api.FlexComponentInterface{
					flexBadge(sourceLabel, tone),
					&messaging_api.FlexText{
						Text:   title,
						Weight: messaging_api.FlexTextWEIGHT_BOLD,
						Size:   "lg",
						Color:  flexText,
						Align:  messaging_api.FlexTextALIGN_CENTER,
						Wrap:   true,
						Margin: "md",
					},
				},
			},
			Body: &messaging_api.FlexBox{
				Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
				Contents: bodyContents,
			},
			Footer: &messaging_api.FlexBox{
				Layout:  messaging_api.FlexBoxLAYOUT_VERTICAL,
				Spacing: "sm",
				Contents: []messaging_api.FlexComponentInterface{
					confirmBtn,
					flexFooterButtons(changeBtn, cancelBtn),
				},
			},
		},
	}
}

func buildReceiptCategoryQuickReply(langCode string, draftID string, categories []model.Category) messaging_api.MessageInterface {
	limit := len(categories)
	if limit > 13 {
		limit = 13
	}
	items := make([]messaging_api.QuickReplyItem, 0, limit)
	for i := 0; i < limit; i++ {
		cat := categories[i]
		data, _ := json.Marshal(map[string]any{
			"action":      "receipt_set_cat",
			"draft_id":    draftID,
			"category_id": cat.ID,
		})
		items = append(items, messaging_api.QuickReplyItem{
			Type: "action",
			Action: &messaging_api.PostbackAction{
				Label: textutil.TruncateRunes(i18n.CategoryLabel(langCode, cat.Name), 20, false),
				Data:  string(data),
			},
		})
	}
	return &messaging_api.TextMessage{
		Text: i18n.T(langCode, "receipt_pick_category"),
		QuickReply: &messaging_api.QuickReply{
			Items: items,
		},
	}
}

func invoiceLabel(langCode string) string {
	switch langCode {
	case "zh-TW":
		return "發票號碼"
	case "id":
		return "Faktur"
	default:
		return "Invoice"
	}
}

func buildDebtConfirmationFlex(
	langCode string,
	debt *dto.DebtItem,
	currencySymbol string,
	decimals int,
	liffURL string,
) messaging_api.MessageInterface {
	dirLabel := i18n.T(langCode, "debt_lent")
	tone := flexToneSuccess
	amountColor := flexSuccess
	if debt.Direction == model.DebtDirectionBorrowed {
		dirLabel = i18n.T(langCode, "debt_borrowed")
		tone = flexToneError
		amountColor = flexError
	}

	bodyContents := []messaging_api.FlexComponentInterface{
		flexBadge(dirLabel, tone),
		&messaging_api.FlexText{
			Text:       formatFlexAmount(currencySymbol, debt.Amount, decimals),
			Size:       "xxl",
			Weight:     messaging_api.FlexTextWEIGHT_BOLD,
			Color:      amountColor,
			Align:      messaging_api.FlexTextALIGN_CENTER,
			Margin:     "md",
			AdjustMode: messaging_api.FlexTextADJUST_MODE_SHRINK_TO_FIT,
		},
		&messaging_api.FlexText{
			Text:   debt.Counterparty,
			Size:   "md",
			Weight: messaging_api.FlexTextWEIGHT_BOLD,
			Color:  flexText,
			Align:  messaging_api.FlexTextALIGN_CENTER,
			Wrap:   true,
			Margin: "sm",
		},
		&messaging_api.FlexText{
			Text:   strings.ReplaceAll(debt.Date, "-", "/"),
			Size:   "sm",
			Color:  flexMuted,
			Align:  messaging_api.FlexTextALIGN_CENTER,
			Margin: "xs",
		},
	}
	if strings.TrimSpace(debt.Note) != "" {
		bodyContents = append(bodyContents, &messaging_api.FlexText{
			Text:   debt.Note,
			Size:   "sm",
			Color:  flexMuted,
			Align:  messaging_api.FlexTextALIGN_CENTER,
			Wrap:   true,
			Margin: "xs",
		})
	}

	undoBytes, _ := json.Marshal(map[string]any{
		"action":  "undo_debt",
		"debt_id": debt.ID,
	})
	undo := flexSecondaryButton(&messaging_api.PostbackAction{
		Label: textutil.TruncateRunes(i18n.T(langCode, "btn_undo"), 20, false),
		Data:  string(undoBytes),
	})
	footer := flexFooterButtons(undo)
	if liffURL != "" {
		debtsURL := strings.TrimRight(liffURL, "/") + "/#/debts"
		footer = flexFooterButtons(undo, flexPrimaryButton(&messaging_api.UriAction{
			Label: textutil.TruncateRunes(i18n.T(langCode, "debt_open_debts"), 20, false),
			Uri:   debtsURL,
		}))
	}

	return &messaging_api.FlexMessage{
		AltText: dirLabel,
		Contents: &messaging_api.FlexBubble{
			Body: &messaging_api.FlexBox{
				Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
				Contents: bodyContents,
			},
			Footer: footer,
		},
	}
}

func buildDebtSummaryFlex(
	langCode string,
	summary *dto.DebtListResponse,
	liffURL string,
) messaging_api.MessageInterface {
	title := i18n.T(langCode, "debt_summary_title")
	sym := summary.CurrencySymbol
	dec := summary.CurrencyDecimals

	netPrefix := "+"
	netColor := flexSuccess
	if summary.NetBalance < 0 {
		netPrefix = "-"
		netColor = flexError
	}

	tileRows := []messaging_api.FlexComponentInterface{
		flexAmountRow(i18n.T(langCode, "debt_owed_to_you"), "+"+formatFlexAmount(sym, summary.TotalOwedToYou, dec), flexSuccess),
		flexAmountRow(i18n.T(langCode, "debt_you_owe"), "-"+formatFlexAmount(sym, summary.TotalYouOwe, dec), flexError),
		flexAmountRow(i18n.T(langCode, "debt_net_balance"), netPrefix+formatFlexAmount(sym, math.Abs(summary.NetBalance), dec), netColor),
	}

	bodyContents := []messaging_api.FlexComponentInterface{
		&messaging_api.FlexText{
			Text:   title,
			Weight: messaging_api.FlexTextWEIGHT_BOLD,
			Size:   "lg",
			Color:  flexText,
			Wrap:   true,
		},
		&messaging_api.FlexBox{
			Layout:          messaging_api.FlexBoxLAYOUT_VERTICAL,
			Margin:          "lg",
			Spacing:         "sm",
			BackgroundColor: flexSurface,
			CornerRadius:    "lg",
			PaddingAll:      "md",
			Contents:        tileRows,
		},
	}

	if len(summary.People) > 0 {
		bodyContents = append(bodyContents, &messaging_api.FlexSeparator{Margin: "lg", Color: flexBorder})
		limit := len(summary.People)
		if limit > 5 {
			limit = 5
		}
		personRows := make([]messaging_api.FlexComponentInterface, 0, limit)
		for i := 0; i < limit; i++ {
			p := summary.People[i]
			pPrefix := "+"
			pColor := flexSuccess
			if p.Net < 0 {
				pPrefix = "-"
				pColor = flexError
			}
			personRows = append(personRows, flexAmountRowWithLabel(
				p.Counterparty,
				flexText,
				pPrefix+formatFlexAmount(sym, math.Abs(p.Net), dec),
				pColor,
			))
		}
		bodyContents = append(bodyContents, &messaging_api.FlexBox{
			Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
			Spacing:  "sm",
			Contents: personRows,
		})
	} else {
		bodyContents = append(bodyContents, &messaging_api.FlexText{
			Text:   i18n.T(langCode, "debt_none_open"),
			Size:   "xs",
			Color:  flexMuted,
			Margin: "md",
			Wrap:   true,
		})
	}

	bubble := &messaging_api.FlexBubble{
		Body: &messaging_api.FlexBox{
			Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
			Contents: bodyContents,
		},
	}
	if liffURL != "" {
		debtsURL := strings.TrimRight(liffURL, "/") + "/#/debts"
		bubble.Footer = flexFooterButtons(flexPrimaryButton(&messaging_api.UriAction{
			Label: textutil.TruncateRunes(i18n.T(langCode, "debt_open_debts"), 20, false),
			Uri:   debtsURL,
		}))
	}

	return &messaging_api.FlexMessage{
		AltText:  title,
		Contents: bubble,
	}
}
