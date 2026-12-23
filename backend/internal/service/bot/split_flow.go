package bot

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/match"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/gorm"
)

const (
	splitUndoAction = "undo_split"
	// maxSplitCardPeople keeps the card short; the rest are counted on one line.
	maxSplitCardPeople = 10
)

// splitTextMessages answers a "split a bill" message. handled is false for any other text.
func (s *Service) splitTextMessages(ctx context.Context, user *model.User, text string) (msgs []messaging_api.MessageInterface, handled bool, err error) {
	// Most messages are not splits, so check before reading the categories.
	if _, ok := cutSplitVerb(strings.Fields(text)); !ok {
		return nil, false, nil
	}
	expenseType := model.TypeExpense
	categories, err := s.refRepo.ListCategoriesForUser(ctx, user.ID, &expenseType)
	if err != nil {
		return nil, true, err
	}

	cmd, isSplit := ParseSplitCommand(text, func(phrase string) bool {
		return namesCategory(phrase, categories)
	})
	if !isSplit {
		return nil, false, nil
	}
	langCode := user.LanguageCode()
	if cmd == nil {
		return textReply(i18n.T(langCode, "split_hint")), true, nil
	}

	req := dto.SplitBillRequest{Total: cmd.Total, People: cmd.People, Note: cmd.Note, GuessedCategory: true}
	if category := matchSplitCategory(cmd.Note, categories); category != nil {
		req.CategoryID = &category.ID
	}
	split, err := s.debtStore.SplitBillFor(ctx, user, req)
	switch {
	case errors.Is(err, service.ErrSplitTooSmall):
		return textReply(i18n.T(langCode, "split_too_small")), true, nil
	case errors.Is(err, service.ErrSplitAmounts):
		return textReply(i18n.T(langCode, "split_bad_amounts")), true, nil
	case errors.Is(err, service.ErrTooManyPeople):
		return textReply(i18n.T(langCode, "split_too_many")), true, nil
	case err != nil:
		return nil, true, err
	}

	warning := s.expenseBudgetWarning(ctx, user, split.Expense, langCode)
	return []messaging_api.MessageInterface{
		s.savedMessage(ctx, user),
		buildSplitFlex(langCode, split, user.CurrencySymbol(), user.CurrencyDecimals(), s.liffURL(), warning),
	}, true, nil
}

// namesCategory reports whether phrase is exactly the name or an alias of a category. Close
// matches do not count, as a short name like "Bus" or "Dan" could pass for one.
func namesCategory(phrase string, categories []model.Category) bool {
	phrase = strings.ToLower(strings.TrimSpace(phrase))
	for i := range categories {
		for _, target := range match.CategoryTargets(&categories[i]) {
			if target == phrase {
				return true
			}
		}
	}
	return false
}

// matchSplitCategory guesses the category from what the bill was for: first by category names and
// aliases, then by what was bought (火鍋, pizza). It returns nil when nothing fits.
func matchSplitCategory(note string, categories []model.Category) *model.Category {
	words := cleanWords(strings.Fields(note))
	if len(words) == 0 {
		return nil
	}
	if category := MatchBestCategory(&QuickEntry{CandidateKeywords: buildCandidates(words, nil)}, categories); category != nil {
		return category
	}
	category := match.MatchExpenseCategoryWithRules(match.ExpenseCategorizeInput{Items: []string{note}}, categories, nil)
	if category == nil || strings.EqualFold(category.Name, "other expense") {
		return nil
	}
	return category
}

// splitUndoMessages answers the Undo button of a split card.
func (s *Service) splitUndoMessages(ctx context.Context, user *model.User, data map[string]any) ([]messaging_api.MessageInterface, error) {
	langCode := user.LanguageCode()
	expenseID, ok := postbackID(data["tx_id"])
	if !ok {
		return textReply(i18n.T(langCode, "split_undo_not_found")), nil
	}
	err := s.debtStore.UndoSplit(ctx, user.ID, expenseID)
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return textReply(i18n.T(langCode, "split_undo_not_found")), nil
	case errors.Is(err, repository.ErrSplitHasPayments):
		return textReply(i18n.T(langCode, "split_undo_paid")), nil
	case err != nil:
		return nil, err
	}
	return textReply(i18n.T(langCode, "split_undone")), nil
}

func textReply(text string) []messaging_api.MessageInterface {
	return []messaging_api.MessageInterface{&messaging_api.TextMessage{Text: text}}
}

func buildSplitFlex(langCode string, split *dto.SplitBillResponse, symbol string, decimals int, liffURL, budgetWarning string) messaging_api.MessageInterface {
	badge := i18n.T(langCode, "split_title")
	note := ""
	if split.Expense != nil {
		note = split.Expense.Note
		if split.Expense.Category != nil {
			badge += " · " + i18n.CategoryLabel(langCode, split.Expense.Category.Name)
		}
	}

	body := []messaging_api.FlexComponentInterface{
		flexBadge(badge, flexToneError),
		&messaging_api.FlexText{
			Text:       formatFlexAmount(symbol, split.Total, decimals),
			Size:       "xxl",
			Weight:     messaging_api.FlexTextWEIGHT_BOLD,
			Color:      flexText,
			Align:      messaging_api.FlexTextALIGN_CENTER,
			Margin:     "md",
			AdjustMode: messaging_api.FlexTextADJUST_MODE_SHRINK_TO_FIT,
		},
	}
	if note != "" {
		body = append(body, &messaging_api.FlexText{
			Text:   note,
			Size:   "md",
			Color:  flexMuted,
			Align:  messaging_api.FlexTextALIGN_CENTER,
			Wrap:   true,
			Margin: "sm",
		})
	}

	rows := []messaging_api.FlexComponentInterface{
		flexAmountRowWithLabel(i18n.T(langCode, "split_your_share"), flexText, "-"+formatFlexAmount(symbol, split.YourShare, decimals), flexError),
	}
	for i, debt := range split.Debts {
		if i == maxSplitCardPeople {
			rows = append(rows, &messaging_api.FlexText{
				Text:  i18n.T(langCode, "split_more_people", len(split.Debts)-i),
				Size:  "sm",
				Color: flexMuted,
			})
			break
		}
		rows = append(rows, flexAmountRowWithLabel(
			i18n.T(langCode, "split_owes_you", debt.Counterparty),
			flexText,
			"+"+formatFlexAmount(symbol, debt.Amount, decimals),
			flexSuccess,
		))
	}
	body = append(body, &messaging_api.FlexBox{
		Layout:   messaging_api.FlexBoxLAYOUT_VERTICAL,
		Margin:   "lg",
		Spacing:  "sm",
		Contents: rows,
	})
	if warning := strings.TrimSpace(budgetWarning); warning != "" {
		tone := flexToneWarning
		if strings.HasPrefix(warning, "🚨") {
			tone = flexToneError
		}
		alert := flexAlert(warning, tone)
		alert.Margin = "lg"
		body = append(body, alert)
	}

	undoData, _ := json.Marshal(map[string]any{"action": splitUndoAction, "tx_id": split.TransactionID})
	buttons := []*messaging_api.FlexButton{
		flexSecondaryButton(&messaging_api.PostbackAction{
			Label: textutil.TruncateRunes(i18n.T(langCode, "btn_undo"), 20, false),
			Data:  string(undoData),
		}),
	}
	if liffURL != "" {
		buttons = append(buttons, flexPrimaryButton(&messaging_api.UriAction{
			Label: textutil.TruncateRunes(i18n.T(langCode, "debt_open_debts"), 20, false),
			Uri:   strings.TrimRight(liffURL, "/") + "/#/debts",
		}))
	}

	return &messaging_api.FlexMessage{
		AltText: badge,
		Contents: &messaging_api.FlexBubble{
			Body:   &messaging_api.FlexBox{Layout: messaging_api.FlexBoxLAYOUT_VERTICAL, Contents: body},
			Footer: flexFooterButtons(buttons...),
		},
	}
}
