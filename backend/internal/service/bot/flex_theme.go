package bot

import (
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
)

// Flex card palette. These mirror the lmm-light daisyUI theme in
// frontend/src/app.css ([data-theme='lmm-light']) so the LINE cards match the
// web app. Keep them in sync; flex_theme_test.go checks the core colours.
const (
	flexText    = "#17201b" // base-content
	flexMuted   = "#747976" // base-content at 60% over white (the app's muted text)
	flexSurface = "#f3f6f4" // base-200 (soft tiles, secondary buttons)
	flexBorder  = "#e3e9e5" // base-300 (separators)
	flexPrimary = "#06c755" // primary (LINE green, main buttons)
	flexSuccess = "#0a9e4b" // success (income, lent, positive)
	flexError   = "#e5484d" // error (expense, borrowed, negative)
	flexWarning = "#f2a516" // warning
	flexInfo    = "#2f80ed" // info
)

// flexTone is a soft badge or alert pair: a tinted background with darker,
// readable text.
type flexTone struct {
	bg   string
	text string
}

var (
	flexToneSuccess = flexTone{bg: "#e7f5ed", text: "#0a7f3d"}
	flexToneError   = flexTone{bg: "#fceded", text: "#c4373c"}
	flexToneWarning = flexTone{bg: "#fdf4e3", text: "#9a6400"}
	flexToneInfo    = flexTone{bg: "#e8f1fd", text: "#1f63c6"}
)

// flexCategoryColors matches the order of the app's Spending Breakdown
// (frontend/src/lib/chartColors.ts, light theme).
var flexCategoryColors = []string{
	flexPrimary, flexInfo, flexError, flexWarning, "#8e6ad8", "#14b8a6", "#979b98",
}

// flexCategoryColor returns the colour for category index i, cycling past the end.
func flexCategoryColor(i int) string {
	return flexCategoryColors[i%len(flexCategoryColors)]
}

// formatFlexAmount renders an amount the way the app shows it, e.g. "NT$300".
func formatFlexAmount(symbol string, amount float64, decimals int) string {
	return symbol + money.Format(amount, decimals)
}

// flexBadge is a centred pill label with a tinted background.
func flexBadge(text string, tone flexTone) messaging_api.FlexComponentInterface {
	return &messaging_api.FlexBox{
		Layout: messaging_api.FlexBoxLAYOUT_HORIZONTAL,
		Contents: []messaging_api.FlexComponentInterface{
			&messaging_api.FlexFiller{Flex: 1},
			&messaging_api.FlexBox{
				Layout:          messaging_api.FlexBoxLAYOUT_VERTICAL,
				Flex:            0,
				BackgroundColor: tone.bg,
				CornerRadius:    "xxl",
				PaddingTop:      "xs",
				PaddingBottom:   "xs",
				PaddingStart:    "md",
				PaddingEnd:      "md",
				Contents: []messaging_api.FlexComponentInterface{
					&messaging_api.FlexText{
						Text:   text,
						Size:   "xs",
						Weight: messaging_api.FlexTextWEIGHT_BOLD,
						Color:  tone.text,
						Align:  messaging_api.FlexTextALIGN_CENTER,
					},
				},
			},
			&messaging_api.FlexFiller{Flex: 1},
		},
	}
}

// flexAlert is a soft warning or error banner with no border.
func flexAlert(text string, tone flexTone) *messaging_api.FlexBox {
	return &messaging_api.FlexBox{
		Layout:          messaging_api.FlexBoxLAYOUT_VERTICAL,
		BackgroundColor: tone.bg,
		CornerRadius:    "md",
		PaddingAll:      "md",
		Contents: []messaging_api.FlexComponentInterface{
			&messaging_api.FlexText{
				Text:   text,
				Size:   "xs",
				Color:  tone.text,
				Wrap:   true,
				Weight: messaging_api.FlexTextWEIGHT_REGULAR,
			},
		},
	}
}

// flexDetailRow is a muted label beside a value, aligned on the baseline.
func flexDetailRow(label, value string) messaging_api.FlexComponentInterface {
	return &messaging_api.FlexBox{
		Layout:  messaging_api.FlexBoxLAYOUT_BASELINE,
		Spacing: "sm",
		Contents: []messaging_api.FlexComponentInterface{
			&messaging_api.FlexText{Text: label, Size: "sm", Color: flexMuted, Flex: 2},
			&messaging_api.FlexText{
				Text:  value,
				Size:  "sm",
				Color: flexText,
				Flex:  4,
				Wrap:  true,
				Align: messaging_api.FlexTextALIGN_END,
			},
		},
	}
}

// flexAmountRow is a label beside a bold, coloured amount.
func flexAmountRow(label, value, color string) messaging_api.FlexComponentInterface {
	return flexAmountRowWithLabel(label, flexMuted, value, color)
}

// flexAmountRowWithLabel is flexAmountRow with a caller-chosen label colour
// (used for person names, which are drawn in the main text colour).
func flexAmountRowWithLabel(label, labelColor, value, color string) messaging_api.FlexComponentInterface {
	return &messaging_api.FlexBox{
		Layout:  messaging_api.FlexBoxLAYOUT_BASELINE,
		Spacing: "sm",
		Contents: []messaging_api.FlexComponentInterface{
			&messaging_api.FlexText{Text: label, Size: "sm", Color: labelColor, Flex: 1, Wrap: true},
			&messaging_api.FlexText{
				Text:   value,
				Size:   "sm",
				Color:  color,
				Weight: messaging_api.FlexTextWEIGHT_BOLD,
				Align:  messaging_api.FlexTextALIGN_END,
				Flex:   1,
			},
		},
	}
}

// flexPrimaryButton is the main call to action (LINE green).
func flexPrimaryButton(action messaging_api.ActionInterface) *messaging_api.FlexButton {
	return &messaging_api.FlexButton{
		Style:  messaging_api.FlexButtonSTYLE_PRIMARY,
		Color:  flexPrimary,
		Height: "sm",
		Action: action,
	}
}

// flexSecondaryButton is a soft, low-emphasis button.
func flexSecondaryButton(action messaging_api.ActionInterface) *messaging_api.FlexButton {
	return &messaging_api.FlexButton{
		Style:  messaging_api.FlexButtonSTYLE_SECONDARY,
		Color:  flexSurface,
		Height: "sm",
		Action: action,
	}
}

// flexFooterButtons lays buttons out side by side. Width follows emphasis so
// the main action's longer label is not cut off: primary 3, secondary 2,
// link 1. A single button fills the full width.
func flexFooterButtons(buttons ...*messaging_api.FlexButton) *messaging_api.FlexBox {
	contents := make([]messaging_api.FlexComponentInterface, 0, len(buttons))
	for _, btn := range buttons {
		switch btn.Style {
		case messaging_api.FlexButtonSTYLE_PRIMARY:
			btn.Flex = 3
		case messaging_api.FlexButtonSTYLE_SECONDARY:
			btn.Flex = 2
		default:
			btn.Flex = 1
		}
		contents = append(contents, btn)
	}
	return &messaging_api.FlexBox{
		Layout:   messaging_api.FlexBoxLAYOUT_HORIZONTAL,
		Spacing:  "sm",
		Contents: contents,
	}
}
