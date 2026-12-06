package bot

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/internal/i18n"
	"github.com/atRestaurant/line-money-manager/backend/internal/metrics"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
	"gorm.io/gorm"
)

type Service struct {
	cfg       *config.Config
	api       *messaging_api.MessagingApiAPI
	userRepo  *repository.UserRepository
	txRepo    *repository.TransactionRepository
	refRepo   *repository.ReferenceRepository
	searchSvc *service.SearchService
}

func NewService(
	cfg *config.Config,
	api *messaging_api.MessagingApiAPI,
	userRepo *repository.UserRepository,
	txRepo *repository.TransactionRepository,
	refRepo *repository.ReferenceRepository,
) *Service {
	return &Service{
		cfg:      cfg,
		api:      api,
		userRepo: userRepo,
		txRepo:   txRepo,
		refRepo:  refRepo,
	}
}

// SetSearchService wires optional Meilisearch indexing into the bot service.
func (s *Service) SetSearchService(searchSvc *service.SearchService) {
	s.searchSvc = searchSvc
}

func (s *Service) HandleEvents(ctx context.Context, events []webhook.EventInterface) {
	for _, ev := range events {
		var (
			eventType string
			err       error
		)
		switch e := ev.(type) {
		case webhook.FollowEvent:
			eventType = "follow"
			err = s.handleFollow(ctx, e)
		case webhook.UnfollowEvent:
			eventType = "unfollow"
			err = s.handleUnfollow(ctx, e)
		case webhook.PostbackEvent:
			eventType = "postback"
			err = s.handlePostback(ctx, e)
		case webhook.MessageEvent:
			eventType = "message"
			err = s.handleMessage(ctx, e)
		default:
			continue
		}
		status := "ok"
		if err != nil {
			status = "error"
			slog.Error("bot event failed", "event_type", eventType, "error", err)
		}
		metrics.IncBotEvent(eventType, status)
	}
}

func extractUserID(src webhook.SourceInterface) string {
	if u, ok := src.(webhook.UserSource); ok {
		return u.UserId
	}
	return ""
}

func (s *Service) reply(replyToken string, messages ...messaging_api.MessageInterface) error {
	if s.api == nil || replyToken == "" || len(messages) == 0 {
		return nil
	}
	_, err := s.api.ReplyMessage(&messaging_api.ReplyMessageRequest{
		ReplyToken: replyToken,
		Messages:   messages,
	})
	return err
}

func (s *Service) handleFollow(ctx context.Context, e webhook.FollowEvent) error {
	lineUserID := extractUserID(e.Source)
	if lineUserID == "" {
		return nil
	}

	displayName := "there"
	pictureURL := ""
	if s.api != nil {
		if profile, err := s.api.GetProfile(lineUserID); err == nil && profile != nil {
			displayName = profile.DisplayName
			pictureURL = profile.PictureUrl
		}
	}

	user, err := s.userRepo.CreateOrGetByLineID(ctx, lineUserID, displayName, pictureURL)
	if err != nil {
		return err
	}

	welcome := &messaging_api.TextMessage{
		Text: i18n.T(user.LanguageCode(), "welcome", displayName),
	}
	return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, welcome)
}

func (s *Service) handleUnfollow(ctx context.Context, e webhook.UnfollowEvent) error {
	lineUserID := extractUserID(e.Source)
	if lineUserID == "" {
		return nil
	}
	var userID uint64
	if s.searchSvc != nil {
		if user, err := s.userRepo.FindByLineID(ctx, lineUserID); err == nil && user != nil {
			userID = user.ID
		}
	}
	if err := s.userRepo.DeleteByLineID(ctx, lineUserID); err != nil {
		return err
	}
	if s.searchSvc != nil && userID > 0 {
		s.searchSvc.DeleteUserTransactionsAsync(userID)
	}
	return nil
}

func (s *Service) sendOnboardingPrompt(ctx context.Context, replyToken string, user *model.User, prefix messaging_api.MessageInterface) error {
	msgs := make([]messaging_api.MessageInterface, 0, 2)
	if prefix != nil {
		msgs = append(msgs, prefix)
	}

	langCode := user.LanguageCode()
	switch user.OnboardingStep {
	case model.OnboardingLanguage:
		langs, err := s.refRepo.ListLanguages(ctx)
		if err != nil {
			return err
		}
		msgs = append(msgs, buildLanguagePrompt(langCode, langs))
	case model.OnboardingCurrency:
		curs, err := s.refRepo.ListCurrencies(ctx)
		if err != nil {
			return err
		}
		msgs = append(msgs, buildCurrencyPrompt(langCode, curs))
	default:
		return nil
	}
	return s.reply(replyToken, msgs...)
}

func (s *Service) handlePostback(ctx context.Context, e webhook.PostbackEvent) error {
	lineUserID := extractUserID(e.Source)
	if lineUserID == "" || e.Postback == nil {
		return nil
	}

	var data map[string]any
	if err := json.Unmarshal([]byte(e.Postback.Data), &data); err != nil {
		return err
	}

	user, err := s.userRepo.FindByLineID(ctx, lineUserID)
	if err != nil {
		return err
	}

	// Onboarding: Language
	if langRaw, ok := data["language"]; ok {
		if user.OnboardingStep != model.OnboardingLanguage {
			return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, nil)
		}
		langFloat, ok := langRaw.(float64)
		if !ok {
			return nil
		}
		langID := uint64(langFloat)
		lang, err := s.refRepo.FindLanguageByID(ctx, langID)
		if err != nil {
			return err
		}
		if err := s.userRepo.UpdateFields(ctx, lineUserID, map[string]any{
			"language_id":     langID,
			"onboarding_step": model.OnboardingCurrency,
		}); err != nil {
			return err
		}
		user.OnboardingStep = model.OnboardingCurrency
		user.Language = &model.Language{Code: lang.Code}
		return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, &messaging_api.TextMessage{
			Text: i18n.T(user.LanguageCode(), "language_set", lang.Name),
		})
	}

	// Onboarding: Currency
	if curRaw, ok := data["currency"]; ok {
		if user.OnboardingStep != model.OnboardingCurrency {
			return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, nil)
		}
		curFloat, ok := curRaw.(float64)
		if !ok {
			return nil
		}
		curID := uint64(curFloat)
		cur, err := s.refRepo.FindCurrencyByID(ctx, curID)
		if err != nil {
			return err
		}
		if err := s.userRepo.UpdateFields(ctx, lineUserID, map[string]any{
			"currency_id":     curID,
			"onboarding_step": model.OnboardingCompleted,
		}); err != nil {
			return err
		}
		if s.api != nil && s.cfg.LineRichMenuID != "" {
			_, _ = s.api.LinkRichMenuIdToUser(lineUserID, s.cfg.LineRichMenuID)
		}
		langCode := user.LanguageCode()
		return s.reply(
			e.ReplyToken,
			&messaging_api.TextMessage{Text: i18n.T(langCode, "currency_set", cur.Name, cur.Symbol)},
			&messaging_api.TextMessage{Text: i18n.T(langCode, "account_setup_done")},
		)
	}

	// Transaction actions
	action, _ := data["action"].(string)
	langCode := user.LanguageCode()
	switch action {
	case "income", "expense":
		txType := model.TypeIncome
		if action == "expense" {
			txType = model.TypeExpense
		}
		return s.startGuidedTransaction(ctx, e.ReplyToken, user, txType)

	case "date-select":
		running, err := s.txRepo.FindRunning(ctx, user.ID)
		if err != nil {
			return nil
		}
		if running.Step != model.StepSelectDate {
			return s.promptTransactionStep(ctx, e.ReplyToken, user, running, &messaging_api.TextMessage{
				Text: i18n.T(langCode, "date_already_selected"),
			})
		}
		dateStr, _ := data["date"].(string)
		if e.Postback.Params != nil {
			if pDate, ok := e.Postback.Params["date"]; ok && pDate != "" {
				dateStr = pDate
			}
		}
		parsedDate, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			return err
		}
		if err := s.txRepo.UpdateFields(ctx, running.ID, map[string]any{
			"date": parsedDate,
			"step": model.StepSelectCategory,
		}); err != nil {
			return err
		}
		running.Step = model.StepSelectCategory
		return s.promptTransactionStep(ctx, e.ReplyToken, user, running, &messaging_api.TextMessage{
			Text: i18n.T(langCode, "date_selected", dateStr),
		})

	case "category-select":
		running, err := s.txRepo.FindRunning(ctx, user.ID)
		if err != nil {
			return nil
		}
		catRaw, ok := data["category"].(float64)
		if !ok {
			return nil
		}
		catID := uint64(catRaw)
		cat, err := s.refRepo.FindCategoryByID(ctx, catID)
		if err != nil {
			return err
		}
		if err := s.txRepo.UpdateFields(ctx, running.ID, map[string]any{
			"category_id": catID,
			"step":        model.StepEnterAmount,
		}); err != nil {
			return err
		}
		running.Step = model.StepEnterAmount
		return s.promptTransactionStep(ctx, e.ReplyToken, user, running, &messaging_api.TextMessage{
			Text: i18n.T(langCode, "category_selected", i18n.CategoryLabel(langCode, cat.Name)),
		})

	case "report":
		return s.sendMonthlyReport(ctx, e.ReplyToken, user)

	case "undo":
		txIDFloat, ok := data["tx_id"].(float64)
		if !ok || txIDFloat <= 0 {
			return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "tx_undo_not_found")})
		}
		txID := uint64(txIDFloat)
		tx, err := s.txRepo.FindByID(ctx, txID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "tx_undo_not_found")})
			}
			return err
		}
		if tx.UserID != user.ID {
			return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "tx_undo_not_found")})
		}
		deleted, err := s.txRepo.DeleteByID(ctx, txID)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "tx_undo_not_found")})
		}
		if s.searchSvc != nil {
			s.searchSvc.DeleteTransactionAsync(tx.ID)
		}
		return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "tx_undone")})
	}

	return nil
}

func (s *Service) startGuidedTransaction(ctx context.Context, replyToken string, user *model.User, txType model.TransactionType) error {
	langCode := user.LanguageCode()
	running, err := s.txRepo.FindRunning(ctx, user.ID)
	if err == nil && running != nil {
		typeKey := "type_expense"
		if running.Type == model.TypeIncome {
			typeKey = "type_income"
		}
		return s.promptTransactionStep(ctx, replyToken, user, running, &messaging_api.TextMessage{
			Text: i18n.T(langCode, "unfinished_tx", i18n.T(langCode, typeKey)),
		})
	}

	tx := &model.Transaction{
		UserID: user.ID,
		Type:   txType,
		Step:   model.StepSelectDate,
	}
	if err := s.txRepo.Create(ctx, tx); err != nil {
		return err
	}
	return s.promptTransactionStep(ctx, replyToken, user, tx, &messaging_api.TextMessage{
		Text: i18n.T(langCode, "cancel_hint"),
	})
}

func (s *Service) promptTransactionStep(ctx context.Context, replyToken string, user *model.User, tx *model.Transaction, prefix messaging_api.MessageInterface) error {
	msgs := make([]messaging_api.MessageInterface, 0, 2)
	if prefix != nil {
		msgs = append(msgs, prefix)
	}

	langCode := user.LanguageCode()
	switch tx.Step {
	case model.StepSelectDate:
		msgs = append(msgs, buildDatePrompt(langCode, user.Now()))
	case model.StepSelectCategory:
		cats, err := s.refRepo.ListCategoriesForUser(ctx, user.ID, &tx.Type)
		if err != nil {
			return err
		}
		msgs = append(msgs, buildCategoryQuickReply(langCode, cats))
	case model.StepEnterAmount:
		msgs = append(msgs, &messaging_api.TextMessage{Text: i18n.T(langCode, "prompt_amount")})
	case model.StepEnterNote:
		msgs = append(msgs, &messaging_api.TextMessage{Text: i18n.T(langCode, "prompt_note")})
	}

	return s.reply(replyToken, msgs...)
}

func (s *Service) handleMessage(ctx context.Context, e webhook.MessageEvent) error {
	lineUserID := extractUserID(e.Source)
	if lineUserID == "" {
		return nil
	}

	user, err := s.userRepo.FindByLineID(ctx, lineUserID)
	if err != nil {
		return err
	}
	if user.OnboardingStep != model.OnboardingCompleted {
		return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, nil)
	}

	textMsg, ok := e.Message.(webhook.TextMessageContent)
	if !ok {
		return nil
	}
	text := strings.TrimSpace(textMsg.Text)

	langCode := user.LanguageCode()
	if text == "!cancel" {
		deleted, err := s.txRepo.DeleteRunning(ctx, user.ID)
		if err != nil {
			return err
		}
		if deleted > 0 {
			return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "cancelled_tx")})
		}
		return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "no_running_tx")})
	}

	running, err := s.txRepo.FindRunning(ctx, user.ID)
	if err == nil && running != nil {
		return s.handleGuidedMessage(ctx, e.ReplyToken, user, running, text)
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	if isHelpCommand(text) {
		return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "help_message")})
	}

	if isReportCommand(text) {
		return s.sendMonthlyReport(ctx, e.ReplyToken, user)
	}

	// Quick-entry free-text parsing
	entry, ok := ParseQuickEntry(text)
	if !ok {
		return nil
	}

	var matchedCat *model.Category
	for _, kw := range entry.CandidateKeywords {
		cat, err := s.refRepo.FindNearestCategoryForUser(ctx, user.ID, kw)
		if err == nil && cat != nil {
			matchedCat = cat
			break
		}
	}
	if matchedCat == nil {
		return nil
	}

	now := user.Now()
	localDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	catID := matchedCat.ID
	tx := &model.Transaction{
		UserID:     user.ID,
		Type:       matchedCat.Type,
		CategoryID: &catID,
		Category:   matchedCat,
		Amount:     entry.Amount,
		Date:       &localDate,
		Note:       entry.Note,
		Step:       model.StepCompleteQuick,
	}
	if err := s.txRepo.Create(ctx, tx); err != nil {
		return err
	}
	if s.searchSvc != nil {
		s.searchSvc.IndexTransactionAsync(tx)
	}

	return s.reply(
		e.ReplyToken,
		&messaging_api.TextMessage{Text: i18n.T(langCode, "tx_saved")},
		buildReceiptFlex(langCode, tx, user.CurrencySymbol(), user.CurrencyDecimals(), s.cfg.LineLiffURL),
	)
}

func (s *Service) handleGuidedMessage(ctx context.Context, replyToken string, user *model.User, running *model.Transaction, text string) error {
	langCode := user.LanguageCode()
	switch running.Step {
	case model.StepEnterAmount:
		cleaned := strings.ReplaceAll(text, ",", "")
		parsed, err := strconv.ParseFloat(cleaned, 64)
		if err != nil || parsed <= 0 || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "invalid_amount")})
		}
		amount := math.Round(parsed*100) / 100
		if amount <= 0 {
			return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "invalid_amount")})
		}
		if err := s.txRepo.UpdateFields(ctx, running.ID, map[string]any{
			"amount": amount,
			"step":   model.StepEnterNote,
		}); err != nil {
			return err
		}
		running.Step = model.StepEnterNote
		return s.promptTransactionStep(ctx, replyToken, user, running, &messaging_api.TextMessage{
			Text: i18n.T(langCode, "tx_amount_echo", user.CurrencySymbol(), formatAmount(amount, user.CurrencyDecimals())),
		})

	case model.StepEnterNote:
		if text == "" {
			return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "prompt_note")})
		}
		if err := s.txRepo.UpdateFields(ctx, running.ID, map[string]any{
			"note": text,
			"step": model.StepCompleteGuided,
		}); err != nil {
			return err
		}
		saved, err := s.txRepo.FindByID(ctx, running.ID)
		if err != nil {
			return err
		}
		if s.searchSvc != nil {
			s.searchSvc.IndexTransactionAsync(saved)
		}
		return s.reply(
			replyToken,
			&messaging_api.TextMessage{Text: i18n.T(langCode, "tx_saved")},
			buildReceiptFlex(langCode, saved, user.CurrencySymbol(), user.CurrencyDecimals(), s.cfg.LineLiffURL),
		)
	}
	return nil
}

func isHelpCommand(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "help", "!help", "/help", "幫助", "說明", "bantuan":
		return true
	default:
		return false
	}
}

func isReportCommand(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "!report", "!summary", "/report", "/summary", "report", "summary", "報表", "laporan":
		return true
	default:
		return false
	}
}

func (s *Service) sendMonthlyReport(ctx context.Context, replyToken string, user *model.User) error {
	now := user.Now()
	year, month := now.Year(), int(now.Month())
	txs, err := s.txRepo.ListCompletedByMonth(ctx, user.ID, year, month)
	if err != nil {
		return err
	}

	langCode := user.LanguageCode()
	var income, expense float64
	catTotals := make(map[string]float64)

	for _, tx := range txs {
		switch tx.Type {
		case model.TypeIncome:
			income += tx.Amount
		case model.TypeExpense:
			expense += tx.Amount
			catName := i18n.CategoryLabel(langCode, "other expense")
			if tx.Category != nil && tx.Category.Name != "" {
				catName = i18n.CategoryLabel(langCode, tx.Category.Name)
			}
			catTotals[catName] += tx.Amount
		}
	}

	balance := income - expense
	breakdown := make([]CategoryBreakdown, 0, len(catTotals))
	for name, amt := range catTotals {
		pct := 0.0
		if expense > 0 {
			pct = (amt / expense) * 100
		}
		breakdown = append(breakdown, CategoryBreakdown{
			Name:    name,
			Amount:  amt,
			Percent: pct,
		})
	}
	sort.Slice(breakdown, func(i, j int) bool {
		if breakdown[i].Amount == breakdown[j].Amount {
			return breakdown[i].Name < breakdown[j].Name
		}
		return breakdown[i].Amount > breakdown[j].Amount
	})
	if len(breakdown) > 5 {
		breakdown = breakdown[:5]
	}

	liffURL := ""
	if s.cfg != nil {
		liffURL = s.cfg.LineLiffURL
	}

	return s.reply(
		replyToken,
		buildMonthlyReportFlex(
			langCode,
			year,
			month,
			income,
			expense,
			balance,
			breakdown,
			user.CurrencySymbol(),
			user.CurrencyDecimals(),
			liffURL,
		),
	)
}
