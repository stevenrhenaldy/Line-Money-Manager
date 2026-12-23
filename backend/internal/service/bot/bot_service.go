package bot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"io"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
	"github.com/redis/go-redis/v9"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/dto"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/i18n"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/match"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/metrics"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/money"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/safe"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/receipt"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/richmenu"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/textutil"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	receiptDraftTTL             = 15 * time.Minute
	receiptRateLimitMax         = 10
	receiptRateLimitTTL         = 10 * time.Minute
	maxConcurrentWebhookBatches = 32
)

const consumeDraftLuaScript = `
local val = redis.call("GET", KEYS[1])
if not val then
  return nil
end
local ok, obj = pcall(cjson.decode, val)
if not ok or tostring(obj["user_id"]) ~= ARGV[1] then
  return nil
end
redis.call("DEL", KEYS[1])
return val
`

const receiptRateLimitScript = `
local count = redis.call("INCR", KEYS[1])
if count == 1 then
	redis.call("EXPIRE", KEYS[1], ARGV[1])
elseif redis.call("TTL", KEYS[1]) < 0 then
	redis.call("EXPIRE", KEYS[1], ARGV[1])
end
return count
`

// ReceiptDraft stores a pending scanned receipt awaiting user confirmation.
type ReceiptDraft struct {
	ID              string    `json:"id"`
	UserID          uuid.UUID `json:"user_id"`
	Amount          float64   `json:"amount"`
	Date            string    `json:"date"`
	Note            string    `json:"note"`
	CategoryID      uuid.UUID `json:"category_id"`
	CategoryName    string    `json:"category_name"`
	Source          string    `json:"source"`
	InvoiceNumber   string    `json:"invoice_number,omitempty"`
	DuplicateOfDate string    `json:"duplicate_of_date,omitempty"`
	Merchant        string    `json:"merchant,omitempty"`
	SellerTaxID     string    `json:"seller_tax_id,omitempty"`
	CategoryChanged bool      `json:"category_changed,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// MerchantRuleStore provides learned merchant-to-category rules for receipt matching and auto-learning.
type MerchantRuleStore interface {
	ListLookups(ctx context.Context, userID uuid.UUID) ([]match.MerchantRuleLookup, error)
	LearnBestEffort(ctx context.Context, userID uuid.UUID, rawPattern string, categoryID uuid.UUID)
}

// DebtStore provides IOU ledger operations for LINE bot quick prompts. Methods taking a
// user work in that user's active ledger, which for LINE chat is the LINE ledger.
type DebtStore interface {
	ListFor(ctx context.Context, user *model.User, status string) (*dto.DebtListResponse, error)
	CreateFor(ctx context.Context, user *model.User, req dto.CreateDebtRequest) (*dto.DebtItem, error)
	Delete(ctx context.Context, userID, debtID uuid.UUID) error
	SplitBillFor(ctx context.Context, user *model.User, req dto.SplitBillRequest) (*dto.SplitBillResponse, error)
	UndoSplit(ctx context.Context, userID, expenseID uuid.UUID) error
	ApplyBotPayment(ctx context.Context, user *model.User, counterparty string, amount *float64) (float64, int, float64, string, error)
}

// BudgetChecker evaluates whether a newly created expense approaches or exceeds a budget
// of the user's active ledger.
type BudgetChecker interface {
	CheckExpenseBudgetWarning(ctx context.Context, user *model.User, categoryID *uuid.UUID, txDate time.Time, langCode string) string
}

type Service struct {
	cfg            *config.Config
	api            *messaging_api.MessagingApiAPI
	blobAPI        *messaging_api.MessagingApiBlobAPI
	userRepo       *repository.UserRepository
	txRepo         *repository.TransactionRepository
	refRepo        *repository.ReferenceRepository
	searchSvc      *service.SearchService
	cache          *database.Cache
	receiptScanner *receipt.Scanner
	budgetChecker  BudgetChecker
	merchantRules  MerchantRuleStore
	debtStore      DebtStore
	ledgerStore    LedgerStore
	noteStore      NoteStore
	richMenu       *richmenu.Linker
	draftMu        sync.Mutex
	receiptDrafts  map[string]ReceiptDraft
	sem            chan struct{}
	semOnce        sync.Once
	wg             sync.WaitGroup
	shuttingDown   atomic.Bool
	shutdownMu     sync.RWMutex
}

func NewService(
	cfg *config.Config,
	api *messaging_api.MessagingApiAPI,
	userRepo *repository.UserRepository,
	txRepo *repository.TransactionRepository,
	refRepo *repository.ReferenceRepository,
	richMenu *richmenu.Linker,
) *Service {
	return &Service{
		cfg:           cfg,
		api:           api,
		userRepo:      userRepo,
		txRepo:        txRepo,
		refRepo:       refRepo,
		richMenu:      richMenu,
		receiptDrafts: make(map[string]ReceiptDraft),
		sem:           make(chan struct{}, maxConcurrentWebhookBatches),
	}
}

// SetSearchService wires optional Meilisearch indexing into the bot service.
func (s *Service) SetSearchService(searchSvc *service.SearchService) {
	s.searchSvc = searchSvc
}

// SetBlobAPI wires the LINE Messaging Blob API client used to download image messages.
func (s *Service) SetBlobAPI(blob *messaging_api.MessagingApiBlobAPI) {
	s.blobAPI = blob
}

// SetCache wires the optional Redis cache for receipt drafts and rate limiting.
func (s *Service) SetCache(cache *database.Cache) {
	s.cache = cache
}

// SetReceiptScanner wires the optional two-tier receipt scanner into the bot service.
func (s *Service) SetReceiptScanner(scanner *receipt.Scanner) {
	s.receiptScanner = scanner
}

// SetBudgetChecker wires the optional budget checker for zero-push expense warnings.
func (s *Service) SetBudgetChecker(c BudgetChecker) {
	s.budgetChecker = c
}

// SetMerchantRuleService wires learned merchant-to-category rules into the bot service.
func (s *Service) SetMerchantRuleService(mr MerchantRuleStore) {
	s.merchantRules = mr
}

// SetDebtService wires the IOU ledger service into the bot service.
func (s *Service) SetDebtService(ds DebtStore) {
	s.debtStore = ds
}

func (s *Service) expenseBudgetWarning(ctx context.Context, user *model.User, tx *model.Transaction, langCode string) string {
	if s.budgetChecker == nil || tx == nil || tx.Type != model.TypeExpense || tx.Date == nil {
		return ""
	}
	return s.budgetChecker.CheckExpenseBudgetWarning(ctx, user, tx.CategoryID, *tx.Date, langCode)
}

func (s *Service) semaphore() chan struct{} {
	s.semOnce.Do(func() {
		if s.sem == nil {
			s.sem = make(chan struct{}, maxConcurrentWebhookBatches)
		}
	})
	return s.sem
}

// EnqueueEvents schedules a webhook event batch onto a bounded worker pool.
// Returns false if the service is shutting down or the queue is saturated.
func (s *Service) EnqueueEvents(events []webhook.EventInterface) bool {
	if s.shuttingDown.Load() {
		return false
	}
	if len(events) == 0 {
		return true
	}

	sem := s.semaphore()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()

	select {
	case sem <- struct{}{}:
	case <-timer.C:
		return false
	}

	s.shutdownMu.RLock()
	if s.shuttingDown.Load() {
		s.shutdownMu.RUnlock()
		<-sem
		return false
	}
	s.wg.Add(1)
	s.shutdownMu.RUnlock()

	go func() {
		defer func() {
			<-sem
			s.wg.Done()
		}()
		// Registered after the defer above, so it runs first and cannot skip the release.
		defer safe.Recover("bot webhook batch")
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		s.HandleEvents(ctx, events)
	}()
	return true
}

// Shutdown stops accepting new event batches and waits for in-flight batches to finish or ctx to expire.
func (s *Service) Shutdown(ctx context.Context) error {
	s.shutdownMu.Lock()
	s.shuttingDown.Store(true)
	s.shutdownMu.Unlock()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) HandleEvents(ctx context.Context, events []webhook.EventInterface) {
	for _, ev := range events {
		s.handleEvent(ctx, ev)
	}
}

// handleEvent processes one webhook event. A panic is contained here so that one bad event
// does not stop the rest of its batch. A panicking event is counted with status "error".
func (s *Service) handleEvent(ctx context.Context, ev webhook.EventInterface) {
	var eventType string
	switch ev.(type) {
	case webhook.FollowEvent:
		eventType = "follow"
	case webhook.UnfollowEvent:
		eventType = "unfollow"
	case webhook.PostbackEvent:
		eventType = "postback"
	case webhook.MessageEvent:
		eventType = "message"
	default:
		return
	}

	// status stays "error" unless the handler returns normally with no error.
	status := "error"
	// Deferred calls run last-in first-out: the recover runs before the metric is recorded.
	defer func() { metrics.IncBotEvent(eventType, status) }()
	defer safe.Recover("bot event")

	var err error
	switch e := ev.(type) {
	case webhook.FollowEvent:
		err = s.handleFollow(ctx, e)
	case webhook.UnfollowEvent:
		err = s.handleUnfollow(ctx, e)
	case webhook.PostbackEvent:
		err = s.handlePostback(ctx, e)
	case webhook.MessageEvent:
		err = s.handleMessage(ctx, e)
	}
	if err != nil {
		slog.Error("bot event failed", "event_type", eventType, "error", err)
		return
	}
	status = "ok"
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
	if user.OnboardingStep == model.OnboardingCompleted {
		// Always relink on follow and onboarding: LINE may have dropped an earlier link.
		if err := s.richMenu.Apply(ctx, user, true); err != nil {
			slog.Warn("rich menu link failed", "line_user_id", lineUserID, "error", err)
		}
		return s.reply(
			e.ReplyToken,
			welcome,
			&messaging_api.TextMessage{Text: i18n.T(user.LanguageCode(), "help_message")},
		)
	}
	return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, welcome)
}

func (s *Service) handleUnfollow(_ context.Context, e webhook.UnfollowEvent) error {
	lineUserID := extractUserID(e.Source)
	if lineUserID == "" {
		return nil
	}
	// Preserve user account and transactions on unfollow/block; deletion is explicit via LIFF Settings.
	slog.Info("line user unfollowed; preserving account data", "line_user_id", lineUserID)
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
	case model.OnboardingTimezone:
		msgs = append(msgs, buildTimezonePrompt(langCode))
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

	found, err := s.userRepo.FindByLineID(ctx, lineUserID)
	if err != nil {
		return err
	}
	// LINE chat reads and writes the LINE ledger, not the ledger the app is showing.
	user := found.ForLine()

	// Onboarding: Language
	if langRaw, ok := data["language"]; ok {
		if user.OnboardingStep != model.OnboardingLanguage {
			return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, nil)
		}
		langID, ok := postbackID(langRaw)
		if !ok {
			return nil
		}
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
		curID, ok := postbackID(curRaw)
		if !ok {
			return nil
		}
		cur, err := s.refRepo.FindCurrencyByID(ctx, curID)
		if err != nil {
			return err
		}
		if err := s.userRepo.UpdateFields(ctx, lineUserID, map[string]any{
			"currency_id":     curID,
			"onboarding_step": model.OnboardingTimezone,
		}); err != nil {
			return err
		}
		user.OnboardingStep = model.OnboardingTimezone
		return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, &messaging_api.TextMessage{
			Text: i18n.T(user.LanguageCode(), "currency_set", cur.Name, cur.Symbol),
		})
	}

	// Onboarding: Timezone
	if tzRaw, ok := data["timezone"]; ok {
		if user.OnboardingStep != model.OnboardingTimezone {
			return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, nil)
		}
		tzStr, ok := tzRaw.(string)
		tzStr = strings.TrimSpace(tzStr)
		if !ok || tzStr == "" || len(tzStr) > 64 {
			return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, nil)
		}
		if _, err := time.LoadLocation(tzStr); err != nil {
			return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, nil)
		}
		if err := s.userRepo.UpdateFields(ctx, lineUserID, map[string]any{
			"timezone":        tzStr,
			"onboarding_step": model.OnboardingCompleted,
		}); err != nil {
			return err
		}
		if err := s.richMenu.Apply(ctx, user, true); err != nil {
			slog.Warn("rich menu link failed", "line_user_id", lineUserID, "error", err)
		}
		langCode := user.LanguageCode()
		return s.reply(
			e.ReplyToken,
			&messaging_api.TextMessage{Text: i18n.T(langCode, "timezone_set", tzStr)},
			&messaging_api.TextMessage{Text: i18n.T(langCode, "account_setup_done")},
			&messaging_api.TextMessage{Text: i18n.T(langCode, "help_message")},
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
		if running.Step != model.StepSelectCategory {
			return s.promptTransactionStep(ctx, e.ReplyToken, user, running, nil)
		}
		catID, ok := postbackID(data["category"])
		if !ok {
			return nil
		}
		cat, err := s.refRepo.FindCategoryByID(ctx, catID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if (cat.UserID != nil && *cat.UserID != user.ID) || cat.Type != running.Type {
			return nil
		}
		if err := s.txRepo.UpdateFields(ctx, running.ID, map[string]any{
			"category_id": catID,
			"reviewed":    true,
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
		txID, ok := postbackID(data["tx_id"])
		if !ok {
			return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "tx_undo_not_found")})
		}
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

	case "receipt_confirm":
		return s.handleReceiptConfirm(ctx, e.ReplyToken, user, data)

	case "receipt_change_cat":
		return s.handleReceiptChangeCategory(ctx, e.ReplyToken, user, data)

	case "receipt_set_cat":
		return s.handleReceiptSetCategory(ctx, e.ReplyToken, user, data)

	case "receipt_cancel":
		return s.handleReceiptCancel(ctx, e.ReplyToken, user, data)

	case ledgerSwitchAction:
		if s.ledgerStore == nil {
			return nil
		}
		return s.handleLedgerSwitch(ctx, e.ReplyToken, user, data)

	case noteUndoAction:
		if s.noteStore == nil {
			return nil
		}
		return s.handleNoteUndo(ctx, e.ReplyToken, user, data)

	case splitUndoAction:
		if s.debtStore == nil {
			return nil
		}
		msgs, err := s.splitUndoMessages(ctx, user, data)
		if err != nil {
			return err
		}
		return s.reply(e.ReplyToken, msgs...)

	case "undo_debt":
		if s.debtStore == nil {
			return nil
		}
		debtID, ok := postbackID(data["debt_id"])
		if !ok {
			return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "debt_undo_not_found")})
		}
		if err := s.debtStore.Delete(ctx, user.ID, debtID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "debt_undo_not_found")})
			}
			return err
		}
		return s.reply(e.ReplyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "debt_undone")})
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
		UserID:   user.ID,
		LedgerID: user.LedgerID(),
		Type:     txType,
		Step:     model.StepSelectDate,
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

	found, err := s.userRepo.FindByLineID(ctx, lineUserID)
	if err != nil {
		return err
	}
	// LINE chat reads and writes the LINE ledger, not the ledger the app is showing.
	user := found.ForLine()
	if user.OnboardingStep != model.OnboardingCompleted {
		return s.sendOnboardingPrompt(ctx, e.ReplyToken, user, nil)
	}

	switch msg := e.Message.(type) {
	case webhook.ImageMessageContent:
		return s.handleImageMessage(ctx, e.ReplyToken, lineUserID, user, msg)
	case webhook.TextMessageContent:
		return s.handleTextMessage(ctx, e.ReplyToken, user, msg)
	default:
		return nil
	}
}

func (s *Service) handleTextMessage(ctx context.Context, replyToken string, user *model.User, textMsg webhook.TextMessageContent) error {
	text := strings.TrimSpace(textMsg.Text)

	langCode := user.LanguageCode()
	if text == "!cancel" {
		deleted, err := s.txRepo.DeleteRunning(ctx, user.ID)
		if err != nil {
			return err
		}
		if deleted > 0 {
			return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "cancelled_tx")})
		}
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "no_running_tx")})
	}

	running, err := s.txRepo.FindRunning(ctx, user.ID)
	if err == nil && running != nil {
		return s.handleGuidedMessage(ctx, replyToken, user, running, text)
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	if isHelpCommand(text) {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "help_message")})
	}

	if isReportCommand(text) {
		return s.sendMonthlyReport(ctx, replyToken, user)
	}

	if s.ledgerStore != nil && isLedgerCommand(text) {
		return s.handleLedgerCommand(ctx, replyToken, user)
	}

	if isLiffSharedMessage(text) {
		return nil
	}

	// Notes come before IOUs and quick entry, so "note lunch with joel 150" is not a 150 expense.
	if s.noteStore != nil {
		msgs, handled, err := s.noteTextMessages(ctx, user, text)
		if err != nil {
			return err
		}
		if handled {
			return s.reply(replyToken, msgs...)
		}
	}

	if s.debtStore != nil {
		msgs, handled, err := s.splitTextMessages(ctx, user, text)
		if err != nil {
			return err
		}
		if handled {
			return s.reply(replyToken, msgs...)
		}

		if isDebtListCommand(text) {
			summary, err := s.debtStore.ListFor(ctx, user, "open")
			if err != nil {
				return err
			}
			return s.reply(replyToken, buildDebtSummaryFlex(langCode, summary, s.liffURL()))
		}

		if settleCmd, ok := ParseDebtSettleCommand(text); ok {
			applied, settledCount, remainingOpen, person, err := s.debtStore.ApplyBotPayment(ctx, user, settleCmd.Counterparty, settleCmd.Amount)
			if err != nil {
				if errors.Is(err, service.ErrNoOpenDebtForPerson) {
					return s.reply(replyToken, &messaging_api.TextMessage{
						Text: i18n.T(langCode, "debt_not_found_person", settleCmd.Counterparty),
					})
				}
				return err
			}
			sym := user.CurrencySymbol()
			dec := user.CurrencyDecimals()
			if settleCmd.Amount == nil {
				return s.reply(replyToken, &messaging_api.TextMessage{
					Text: i18n.T(langCode, "debt_settled_reply", person, sym, money.Format(applied, dec), settledCount),
				})
			}
			return s.reply(replyToken, &messaging_api.TextMessage{
				Text: i18n.T(langCode, "debt_paid_reply", sym, money.Format(applied, dec), person, settledCount, sym, money.Format(remainingOpen, dec)),
			})
		}

		if debtEntry, ok := ParseDebtQuickEntry(text); ok {
			created, err := s.debtStore.CreateFor(ctx, user, dto.CreateDebtRequest{
				Direction:    debtEntry.Direction,
				Counterparty: debtEntry.Counterparty,
				Amount:       debtEntry.Amount,
				Note:         debtEntry.Note,
			})
			if err != nil {
				return err
			}
			return s.reply(
				replyToken,
				&messaging_api.TextMessage{Text: i18n.T(langCode, "debt_saved")},
				buildDebtConfirmationFlex(langCode, created, user.CurrencySymbol(), user.CurrencyDecimals(), s.liffURL()),
			)
		}
	}

	// Quick-entry free-text parsing
	entry, ok := ParseQuickEntry(text)
	if !ok {
		return nil
	}

	categories, err := s.refRepo.ListCategoriesForUser(ctx, user.ID, nil)
	if err != nil {
		return err
	}
	matchedCat := MatchBestCategory(entry, categories)
	if matchedCat == nil {
		return nil
	}

	now := user.Now()
	localDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	catID := matchedCat.ID
	tx := &model.Transaction{
		UserID:     user.ID,
		LedgerID:   user.LedgerID(),
		Type:       matchedCat.Type,
		CategoryID: &catID,
		Category:   matchedCat,
		Amount:     entry.Amount,
		Date:       &localDate,
		Note:       entry.Note,
		Tags:       datatypes.JSON(textutil.EncodeTagsJSON(textutil.ExtractHashtags(entry.Note))),
		Step:       model.StepCompleteQuick,
	}
	if err := s.txRepo.Create(ctx, tx); err != nil {
		return err
	}
	if s.searchSvc != nil {
		s.searchSvc.IndexTransactionAsync(tx)
	}

	warning := s.expenseBudgetWarning(ctx, user, tx, langCode)
	return s.reply(
		replyToken,
		s.savedMessage(ctx, user),
		buildReceiptFlex(langCode, tx, user.CurrencySymbol(), user.CurrencyDecimals(), s.liffURL(), warning),
	)
}

func (s *Service) handleImageMessage(
	ctx context.Context,
	replyToken string,
	lineUserID string,
	user *model.User,
	imgMsg webhook.ImageMessageContent,
) error {
	langCode := user.LanguageCode()
	if s.blobAPI == nil || s.receiptScanner == nil || !s.receiptScanner.Available() {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_unavailable")})
	}

	if s.cache != nil && s.cache.Client != nil {
		allowed, err := s.allowReceiptScan(ctx, user.ID)
		if err != nil {
			slog.Warn("receipt rate limit check failed", "user_id", user.ID, "error", err)
		} else if !allowed {
			return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_rate_limited")})
		}
	}

	if s.api != nil {
		_, _ = s.api.ShowLoadingAnimation(&messaging_api.ShowLoadingAnimationRequest{
			ChatId:         lineUserID,
			LoadingSeconds: 20,
		})
	}

	resp, err := s.blobAPI.GetMessageContent(imgMsg.Id)
	if err != nil {
		_ = s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_scan_failed")})
		return err
	}
	if resp == nil || resp.Body == nil {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_scan_failed")})
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_scan_failed")})
		return fmt.Errorf("line blob get content status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, receipt.MaxReceiptBytes+1))
	if err != nil {
		_ = s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_scan_failed")})
		return err
	}
	if len(data) > receipt.MaxReceiptBytes {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_too_large")})
	}

	allCats, err := s.refRepo.ListCategoriesForUser(ctx, user.ID, nil)
	if err != nil {
		return err
	}
	expenseCats := make([]model.Category, 0, len(allCats))
	catNames := make([]string, 0, len(allCats))
	for _, cat := range allCats {
		if cat.Type == model.TypeExpense {
			expenseCats = append(expenseCats, cat)
			catNames = append(catNames, cat.Name)
		}
	}

	res, err := s.receiptScanner.ScanWithOptions(ctx, data, catNames, user.Now(), user.CurrencyCode() == "TWD")
	if err != nil {
		switch {
		case errors.Is(err, receipt.ErrScannerUnavailable):
			return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_unavailable")})
		case errors.Is(err, receipt.ErrReceiptTooLarge):
			return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_too_large")})
		case errors.Is(err, receipt.ErrNoReceiptDetected), errors.Is(err, receipt.ErrUnsupportedImage):
			return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_scan_failed")})
		default:
			_ = s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_scan_failed")})
			return err
		}
	}
	if res == nil || res.Amount <= 0 || math.IsNaN(res.Amount) || math.IsInf(res.Amount, 0) {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_scan_failed")})
	}

	amount := money.Round2(res.Amount)
	note := buildReceiptNote(res.Merchant, res.Note)

	expType := model.TypeExpense
	var matchedCat *model.Category
	if s.merchantRules != nil {
		var rules []match.MerchantRuleLookup
		if loadedRules, ruleErr := s.merchantRules.ListLookups(ctx, user.ID); ruleErr == nil {
			rules = loadedRules
		}
		items := res.Items
		if len(items) == 0 && strings.TrimSpace(res.Note) != "" {
			for _, part := range strings.Split(res.Note, ",") {
				if clean := strings.TrimSpace(part); clean != "" {
					items = append(items, clean)
				}
			}
		}
		matchedCat = match.MatchExpenseCategoryWithRules(match.ExpenseCategorizeInput{
			SellerTaxID:       res.SellerTaxID,
			Merchant:          res.Merchant,
			Items:             items,
			SuggestedCategory: res.SuggestedCategory,
		}, expenseCats, rules)
	} else {
		matchedCat = MatchBestCategory(&QuickEntry{
			ExplicitType:      &expType,
			HasCurrencySymbol: true,
			CandidateKeywords: buildReceiptMatchCandidates(res.SuggestedCategory, res.Note, res.Merchant),
			Amount:            amount,
			Note:              note,
		}, expenseCats)
	}

	var catID uuid.UUID
	catName := "other expense"
	if matchedCat != nil {
		catID = matchedCat.ID
		catName = matchedCat.Name
	} else {
		for _, c := range expenseCats {
			if strings.EqualFold(c.Name, "other expense") {
				catID = c.ID
				catName = c.Name
				break
			}
		}
	}

	txDate := user.Now()
	if !res.Date.IsZero() {
		txDate = res.Date
	}
	dateStr := txDate.Format("2006-01-02")

	var dupDate string
	invNum := strings.TrimSpace(res.InvoiceNumber)
	if invNum != "" {
		existing, err := s.txRepo.FindByUserAndInvoiceNumber(ctx, user.ID, invNum)
		if err == nil && existing != nil {
			if existing.Date != nil {
				dupDate = existing.Date.Format("2006-01-02")
			} else {
				dupDate = existing.CreatedAt.Format("2006-01-02")
			}
		} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Warn("duplicate invoice lookup failed", "user_id", user.ID, "invoice_number", invNum, "error", err)
		}
	}

	draftID, err := generateDraftID()
	if err != nil {
		return err
	}
	draft := ReceiptDraft{
		ID:              draftID,
		UserID:          user.ID,
		Amount:          amount,
		Date:            dateStr,
		Note:            note,
		CategoryID:      catID,
		CategoryName:    catName,
		Source:          res.Source,
		InvoiceNumber:   invNum,
		DuplicateOfDate: dupDate,
		Merchant:        strings.TrimSpace(res.Merchant),
		SellerTaxID:     strings.TrimSpace(res.SellerTaxID),
		CreatedAt:       time.Now().UTC(),
	}
	if err := s.saveReceiptDraft(ctx, draft); err != nil {
		return err
	}

	return s.reply(
		replyToken,
		buildReceiptConfirmationFlex(langCode, &draft, user.CurrencySymbol(), user.CurrencyDecimals()),
	)
}

func (s *Service) handleReceiptConfirm(ctx context.Context, replyToken string, user *model.User, data map[string]any) error {
	langCode := user.LanguageCode()
	draftID, _ := data["draft_id"].(string)
	draft, ok, err := s.consumeReceiptDraft(ctx, draftID, user.ID)
	if err != nil {
		return err
	}
	if !ok {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_expired")})
	}

	parsedDate, err := time.Parse("2006-01-02", draft.Date)
	if err != nil {
		now := user.Now()
		parsedDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	} else {
		parsedDate = time.Date(parsedDate.Year(), parsedDate.Month(), parsedDate.Day(), 0, 0, 0, 0, time.UTC)
	}

	var cat *model.Category
	var catIDPtr *uuid.UUID
	if draft.CategoryID != uuid.Nil {
		if foundCat, err := s.refRepo.FindCategoryByID(ctx, draft.CategoryID); err == nil &&
			(foundCat.UserID == nil || *foundCat.UserID == user.ID) &&
			foundCat.Type == model.TypeExpense {
			cat = foundCat
			cid := foundCat.ID
			catIDPtr = &cid
		}
	}
	if cat == nil {
		expType := model.TypeExpense
		if cats, err := s.refRepo.ListCategoriesForUser(ctx, user.ID, &expType); err == nil {
			for i := range cats {
				if strings.EqualFold(cats[i].Name, "other expense") {
					c := cats[i]
					cat = &c
					cid := c.ID
					catIDPtr = &cid
					break
				}
			}
		}
	}

	txType := model.TypeExpense

	tx := &model.Transaction{
		UserID:     user.ID,
		LedgerID:   user.LedgerID(),
		Type:       txType,
		CategoryID: catIDPtr,
		Category:   cat,
		Amount:     draft.Amount,
		Date:       &parsedDate,
		Note:       draft.Note,
		Reviewed:   draft.CategoryChanged,
		Step:       model.StepCompleteQuick,
	}
	if draft.InvoiceNumber != "" {
		inv := draft.InvoiceNumber
		tx.InvoiceNumber = &inv
	}

	if err := s.txRepo.Create(ctx, tx); err != nil {
		_ = s.saveReceiptDraft(ctx, *draft)
		return err
	}

	if draft.CategoryChanged && s.merchantRules != nil && catIDPtr != nil {
		if tax := strings.TrimSpace(draft.SellerTaxID); tax != "" {
			s.merchantRules.LearnBestEffort(ctx, user.ID, "tax:"+tax, *catIDPtr)
		}
		merchant := strings.TrimSpace(draft.Merchant)
		if merchant == "" {
			merchant = textutil.ExtractMerchantFromNote(draft.Note)
		}
		if merchant != "" {
			s.merchantRules.LearnBestEffort(ctx, user.ID, merchant, *catIDPtr)
		}
	}

	if s.searchSvc != nil {
		s.searchSvc.IndexTransactionAsync(tx)
	}

	warning := s.expenseBudgetWarning(ctx, user, tx, langCode)
	return s.reply(
		replyToken,
		s.savedMessage(ctx, user),
		buildReceiptFlex(langCode, tx, user.CurrencySymbol(), user.CurrencyDecimals(), s.liffURL(), warning),
	)
}

func (s *Service) handleReceiptChangeCategory(ctx context.Context, replyToken string, user *model.User, data map[string]any) error {
	langCode := user.LanguageCode()
	draftID, _ := data["draft_id"].(string)
	draft, ok, err := s.loadReceiptDraft(ctx, draftID, user.ID)
	if err != nil {
		return err
	}
	if !ok {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_expired")})
	}

	expType := model.TypeExpense
	cats, err := s.refRepo.ListCategoriesForUser(ctx, user.ID, &expType)
	if err != nil {
		return err
	}
	return s.reply(replyToken, buildReceiptCategoryQuickReply(langCode, draft.ID, cats))
}

func (s *Service) handleReceiptSetCategory(ctx context.Context, replyToken string, user *model.User, data map[string]any) error {
	langCode := user.LanguageCode()
	draftID, _ := data["draft_id"].(string)
	draft, ok, err := s.loadReceiptDraft(ctx, draftID, user.ID)
	if err != nil {
		return err
	}
	if !ok {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_expired")})
	}

	catID, ok := postbackID(data["category_id"])
	if !ok {
		return nil
	}
	cat, err := s.refRepo.FindCategoryByID(ctx, catID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if cat.UserID != nil && *cat.UserID != user.ID {
		return nil
	}

	draft.CategoryID = cat.ID
	draft.CategoryName = cat.Name
	draft.CategoryChanged = true
	if err := s.saveReceiptDraft(ctx, *draft); err != nil {
		return err
	}

	return s.reply(
		replyToken,
		buildReceiptConfirmationFlex(langCode, draft, user.CurrencySymbol(), user.CurrencyDecimals()),
	)
}

func (s *Service) handleReceiptCancel(ctx context.Context, replyToken string, user *model.User, data map[string]any) error {
	langCode := user.LanguageCode()
	draftID, _ := data["draft_id"].(string)
	draft, ok, err := s.loadReceiptDraft(ctx, draftID, user.ID)
	if err != nil {
		return err
	}
	if !ok {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_expired")})
	}

	if err := s.deleteReceiptDraft(ctx, draft.ID, user.ID); err != nil {
		return err
	}
	return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "receipt_cancelled")})
}

func (s *Service) allowReceiptScan(ctx context.Context, userID uuid.UUID) (bool, error) {
	if s.cache == nil || s.cache.Client == nil {
		return true, nil
	}
	key := fmt.Sprintf("rl:receipt:%s", userID)
	count, err := s.cache.Client.Eval(ctx, receiptRateLimitScript, []string{key}, int64(receiptRateLimitTTL.Seconds())).Int64()
	if err != nil {
		return true, err
	}
	return count <= receiptRateLimitMax, nil
}

func receiptDraftCacheKey(draftID string) string {
	return "receipt:draft:" + draftID
}

func (s *Service) saveReceiptDraft(ctx context.Context, draft ReceiptDraft) error {
	if draft.ID == "" {
		return errors.New("draft id is required")
	}
	if draft.CreatedAt.IsZero() {
		draft.CreatedAt = time.Now().UTC()
	}
	if s.cache != nil && s.cache.Client != nil {
		return s.cache.SetJSON(ctx, receiptDraftCacheKey(draft.ID), draft, receiptDraftTTL)
	}
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if s.receiptDrafts == nil {
		s.receiptDrafts = make(map[string]ReceiptDraft)
	}
	now := time.Now().UTC()
	for id, existing := range s.receiptDrafts {
		if !existing.CreatedAt.IsZero() && now.Sub(existing.CreatedAt) > receiptDraftTTL {
			delete(s.receiptDrafts, id)
		}
	}
	s.receiptDrafts[draft.ID] = draft
	return nil
}

func (s *Service) consumeReceiptDraft(ctx context.Context, draftID string, userID uuid.UUID) (*ReceiptDraft, bool, error) {
	if strings.TrimSpace(draftID) == "" || userID == uuid.Nil {
		return nil, false, nil
	}
	if s.cache != nil && s.cache.Client != nil {
		res, err := s.cache.Client.Eval(
			ctx,
			consumeDraftLuaScript,
			[]string{receiptDraftCacheKey(draftID)},
			userID.String(),
		).Result()
		if err != nil {
			if errors.Is(err, redis.Nil) {
				return nil, false, nil
			}
			return nil, false, err
		}
		raw, ok := res.(string)
		if !ok || raw == "" {
			return nil, false, nil
		}
		var draft ReceiptDraft
		if err := json.Unmarshal([]byte(raw), &draft); err != nil {
			return nil, false, err
		}
		return &draft, true, nil
	}

	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if s.receiptDrafts == nil {
		return nil, false, nil
	}
	draft, ok := s.receiptDrafts[draftID]
	if !ok {
		return nil, false, nil
	}
	if !draft.CreatedAt.IsZero() && time.Since(draft.CreatedAt) > receiptDraftTTL {
		delete(s.receiptDrafts, draftID)
		return nil, false, nil
	}
	if draft.UserID != userID {
		return nil, false, nil
	}
	delete(s.receiptDrafts, draftID)
	copyDraft := draft
	return &copyDraft, true, nil
}

func (s *Service) loadReceiptDraft(ctx context.Context, draftID string, userID uuid.UUID) (*ReceiptDraft, bool, error) {
	if strings.TrimSpace(draftID) == "" || userID == uuid.Nil {
		return nil, false, nil
	}
	if s.cache != nil && s.cache.Client != nil {
		var draft ReceiptDraft
		found, err := s.cache.GetJSON(ctx, receiptDraftCacheKey(draftID), &draft)
		if err != nil || !found {
			return nil, false, err
		}
		if draft.UserID != userID {
			return nil, false, nil
		}
		return &draft, true, nil
	}

	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if s.receiptDrafts == nil {
		return nil, false, nil
	}
	draft, ok := s.receiptDrafts[draftID]
	if !ok {
		return nil, false, nil
	}
	if !draft.CreatedAt.IsZero() && time.Since(draft.CreatedAt) > receiptDraftTTL {
		delete(s.receiptDrafts, draftID)
		return nil, false, nil
	}
	if draft.UserID != userID {
		return nil, false, nil
	}
	copyDraft := draft
	return &copyDraft, true, nil
}

func (s *Service) deleteReceiptDraft(ctx context.Context, draftID string, userID uuid.UUID) error {
	if strings.TrimSpace(draftID) == "" || userID == uuid.Nil {
		return nil
	}
	if s.cache != nil && s.cache.Client != nil {
		var draft ReceiptDraft
		found, err := s.cache.GetJSON(ctx, receiptDraftCacheKey(draftID), &draft)
		if err != nil || !found {
			return err
		}
		if draft.UserID != userID {
			return nil
		}
		return s.cache.Delete(ctx, receiptDraftCacheKey(draftID))
	}

	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if s.receiptDrafts == nil {
		return nil
	}
	if draft, ok := s.receiptDrafts[draftID]; ok && draft.UserID == userID {
		delete(s.receiptDrafts, draftID)
	}
	return nil
}

func generateDraftID() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func buildReceiptNote(merchant, note string) string {
	m := strings.TrimSpace(merchant)
	n := strings.TrimSpace(note)
	switch {
	case m != "" && n != "":
		if strings.Contains(strings.ToLower(n), strings.ToLower(m)) {
			return n
		}
		return m + " - " + n
	case m != "":
		return m
	default:
		return n
	}
}

func buildReceiptMatchCandidates(suggestedCategory, note, merchant string) []string {
	seen := make(map[string]struct{})
	var candidates []string
	add := func(s string) {
		k := strings.ToLower(strings.TrimSpace(s))
		if k == "" {
			return
		}
		if _, exists := seen[k]; !exists {
			seen[k] = struct{}{}
			candidates = append(candidates, k)
		}
	}

	add(suggestedCategory)
	for _, w := range strings.Fields(suggestedCategory) {
		add(w)
	}
	add(note)
	add(merchant)
	for _, w := range strings.Fields(note) {
		add(w)
	}
	for _, w := range strings.Fields(merchant) {
		add(w)
	}
	return candidates
}

func (s *Service) liffURL() string {
	if s.cfg != nil {
		return s.cfg.LineLiffURL
	}
	return ""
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
		amount := money.Round2(parsed)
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
			Text: i18n.T(langCode, "tx_amount_echo", user.CurrencySymbol(), money.Format(amount, user.CurrencyDecimals())),
		})

	case model.StepEnterNote:
		if text == "" {
			return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "prompt_note")})
		}
		if err := s.txRepo.UpdateFields(ctx, running.ID, map[string]any{
			"note": text,
			"tags": datatypes.JSON(textutil.EncodeTagsJSON(textutil.ExtractHashtags(text))),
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
		warning := s.expenseBudgetWarning(ctx, user, saved, langCode)
		return s.reply(
			replyToken,
			s.savedMessage(ctx, user),
			buildReceiptFlex(langCode, saved, user.CurrencySymbol(), user.CurrencyDecimals(), s.liffURL(), warning),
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

func isLiffSharedMessage(text string) bool {
	trimmed := strings.TrimSpace(text)
	for _, prefix := range []string{
		"Money Manager —",
		"記帳管家 —",
		"Recorded ",
		"已記錄",
		"Tercatat: ",
	} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func (s *Service) sendMonthlyReport(ctx context.Context, replyToken string, user *model.User) error {
	now := user.Now()
	year, month := now.Year(), int(now.Month())
	txs, err := s.txRepo.ListCompletedByMonth(ctx, user.ID, user.LedgerID(), year, month)
	if err != nil {
		return err
	}

	langCode := user.LanguageCode()
	var incomeCents, expenseCents money.Cents
	catTotals := make(map[string]money.Cents)

	for _, tx := range txs {
		amtCents := money.FromFloat(tx.Amount)
		switch tx.Type {
		case model.TypeIncome:
			incomeCents += amtCents
		case model.TypeExpense:
			expenseCents += amtCents
			catName := i18n.CategoryLabel(langCode, "other expense")
			if tx.Category != nil && tx.Category.Name != "" {
				catName = i18n.CategoryLabel(langCode, tx.Category.Name)
			}
			catTotals[catName] += amtCents
		}
	}

	balanceCents := incomeCents - expenseCents
	income := incomeCents.Float64()
	expense := expenseCents.Float64()
	balance := balanceCents.Float64()

	breakdown := make([]CategoryBreakdown, 0, len(catTotals))
	for name, amtCents := range catTotals {
		pct := 0.0
		if expenseCents > 0 {
			pct = (float64(amtCents) / float64(expenseCents)) * 100
		}
		breakdown = append(breakdown, CategoryBreakdown{
			Name:    name,
			Amount:  amtCents.Float64(),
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

// postbackID reads a record id from LINE postback data. Ids are sent as UUID strings.
// Cards sent before the UUID migration carry JSON numbers, which are not valid ids, so
// they report false and the handler treats the record as not found.
func postbackID(v any) (uuid.UUID, bool) {
	raw, ok := v.(string)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, false
	}
	return id, true
}
