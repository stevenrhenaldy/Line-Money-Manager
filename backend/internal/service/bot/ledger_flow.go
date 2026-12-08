package bot

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/i18n"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/atRestaurant/line-money-manager/backend/internal/textutil"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"gorm.io/gorm"
)

// LINE caps quick replies at 13 items and action labels at 20 characters.
const (
	maxQuickReplyItems  = 13
	maxQuickReplyLabel  = 20
	ledgerSwitchAction  = "ledger_switch"
	ledgerSwitchIDField = "ledger_id"
)

// LedgerStore lists and switches the user's ledgers (separate books, one currency each).
type LedgerStore interface {
	List(ctx context.Context, userID uint64) (*dto.LedgerListResponse, error)
	Activate(ctx context.Context, userID, ledgerID uint64) (*dto.LedgerItem, error)
}

// SetLedgerService enables the "ledger" command and ledger names in save confirmations.
func (s *Service) SetLedgerService(ls LedgerStore) {
	s.ledgerStore = ls
}

func isLedgerCommand(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "ledger", "!ledger", "/ledger", "帳本", "buku":
		return true
	default:
		return false
	}
}

// ledgerDisplayName is a ledger's name or currency code, or the localized default.
func ledgerDisplayName(langCode, name string) string {
	if name != "" {
		return name
	}
	return i18n.T(langCode, "ledger_default_name")
}

// openLedgers returns the user's unarchived ledgers.
func (s *Service) openLedgers(ctx context.Context, userID uint64) ([]dto.LedgerItem, error) {
	resp, err := s.ledgerStore.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	open := make([]dto.LedgerItem, 0, len(resp.Ledgers))
	for _, l := range resp.Ledgers {
		if !l.Archived {
			open = append(open, l)
		}
	}
	return open, nil
}

// handleLedgerCommand replies with the current ledger and quick replies to switch.
func (s *Service) handleLedgerCommand(ctx context.Context, replyToken string, user *model.User) error {
	langCode := user.LanguageCode()
	ledgers, err := s.openLedgers(ctx, user.ID)
	if err != nil {
		return err
	}
	current := ledgerDisplayName(langCode, user.ActiveLedger.DisplayName())
	if len(ledgers) < 2 {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "ledger_only_one", current)})
	}
	return s.reply(replyToken, buildLedgerSwitchMessage(langCode, current, ledgers))
}

func buildLedgerSwitchMessage(langCode, current string, ledgers []dto.LedgerItem) *messaging_api.TextMessage {
	items := make([]messaging_api.QuickReplyItem, 0, maxQuickReplyItems)
	for _, l := range ledgers {
		if l.Active {
			continue
		}
		if len(items) == maxQuickReplyItems {
			break
		}
		data, _ := json.Marshal(map[string]any{"action": ledgerSwitchAction, ledgerSwitchIDField: l.ID})
		items = append(items, messaging_api.QuickReplyItem{
			Type: "action",
			Action: &messaging_api.PostbackAction{
				Label: textutil.TruncateRunes(ledgerDisplayName(langCode, l.DisplayName), maxQuickReplyLabel, false),
				Data:  string(data),
			},
		})
	}
	return &messaging_api.TextMessage{
		Text:       i18n.T(langCode, "ledger_current", current),
		QuickReply: &messaging_api.QuickReply{Items: items},
	}
}

// handleLedgerSwitch activates the ledger picked from the quick replies. The ledger
// service checks that it belongs to the user and is not archived.
func (s *Service) handleLedgerSwitch(ctx context.Context, replyToken string, user *model.User, data map[string]any) error {
	langCode := user.LanguageCode()
	idFloat, ok := data[ledgerSwitchIDField].(float64)
	if !ok || idFloat <= 0 {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "ledger_not_found")})
	}
	item, err := s.ledgerStore.Activate(ctx, user.ID, uint64(idFloat))
	if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, service.ErrLedgerArchived) {
		return s.reply(replyToken, &messaging_api.TextMessage{Text: i18n.T(langCode, "ledger_not_found")})
	}
	if err != nil {
		return err
	}
	return s.reply(replyToken, &messaging_api.TextMessage{
		Text: i18n.T(langCode, "ledger_switched", ledgerDisplayName(langCode, item.DisplayName)),
	})
}

// savedMessage confirms a saved transaction, naming the ledger only when the user has
// more than one, so single-ledger users see exactly what they saw before ledgers existed.
func (s *Service) savedMessage(ctx context.Context, user *model.User) *messaging_api.TextMessage {
	langCode := user.LanguageCode()
	if s.ledgerStore != nil {
		if ledgers, err := s.openLedgers(ctx, user.ID); err == nil && len(ledgers) > 1 {
			name := ledgerDisplayName(langCode, user.ActiveLedger.DisplayName())
			return &messaging_api.TextMessage{Text: i18n.T(langCode, "tx_saved_ledger", name)}
		}
	}
	return &messaging_api.TextMessage{Text: i18n.T(langCode, "tx_saved")}
}
