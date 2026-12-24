package i18n

import (
	"testing"
	"unicode/utf8"
)

var requiredKeys = []string{
	"welcome",
	"prompt_language_title",
	"prompt_language_text",
	"prompt_currency_title",
	"prompt_currency_text",
	"prompt_timezone_text",
	"language_set",
	"currency_set",
	"timezone_set",
	"account_setup_done",
	"type_income",
	"type_expense",
	"unfinished_tx",
	"cancel_hint",
	"cancelled_tx",
	"no_running_tx",
	"date_already_selected",
	"date_selected",
	"category_selected",
	"prompt_date_alt",
	"prompt_date_title",
	"prompt_date_text",
	"btn_today",
	"btn_select_date",
	"prompt_category",
	"prompt_amount",
	"invalid_amount",
	"prompt_note",
	"tx_amount_echo",
	"tx_saved",
	"tx_saved_ledger",
	"ledger_current",
	"ledger_only_one",
	"ledger_switched",
	"ledger_not_found",
	"ledger_default_name",
	"label_date",
	"label_category",
	"label_amount",
	"label_note",
	"open_dashboard",
	"btn_undo",
	"tx_undone",
	"tx_undo_not_found",
	"report_title",
	"email_verify_subject",
	"email_verify_body",
	"email_verify_body_code",
	"email_export_subject",
	"email_export_body",
	"report_income",
	"report_expense",
	"report_balance",
	"report_top_categories",
	"report_no_expenses",
	"btn_monthly_report",
	"help_message",
	"receipt_confirm_title",
	"receipt_source_qr",
	"receipt_source_ai",
	"receipt_duplicate_warn",
	"receipt_confirm_btn",
	"receipt_change_cat_btn",
	"receipt_cancel_btn",
	"receipt_cancelled",
	"receipt_expired",
	"receipt_scan_failed",
	"receipt_unavailable",
	"receipt_rate_limited",
	"receipt_too_large",
	"receipt_pick_category",
	"budget_warning_near",
	"budget_warning_over",
	"debt_lent",
	"debt_borrowed",
	"debt_saved",
	"debt_label_person",
	"debt_open_debts",
	"debt_undone",
	"debt_undo_not_found",
	"debt_summary_title",
	"debt_owed_to_you",
	"debt_you_owe",
	"debt_net_balance",
	"debt_none_open",
	"debt_paid_reply",
	"debt_settled_reply",
	"debt_not_found_person",
	"split_title", "split_your_share", "split_owes_you", "split_more_people", "split_hint", "split_bad_amounts", "split_too_small", "split_too_many", "split_undone", "split_undo_not_found", "split_undo_paid",
	"note_saved",
	"note_empty_hint",
	"note_too_long",
	"note_undone",
	"note_undo_not_found",
	"note_open_notes",
	"note_pinned",
	"notes_list_title",
	"notes_search_title",
	"notes_list_empty",
	"notes_search_empty",
	"notes_list_more",
	"receipt_photo_kept",
	"receipt_photo_failed",
}

var seededCategories = []string{
	"salary",
	"bonus",
	"investment",
	"other income",
	"food",
	"transport",
	"shopping",
	"bills",
	"entertainment",
	"health",
	"other expense",
}

func TestAllKeysExistInAllLanguages(t *testing.T) {
	langs := []string{"en", "zh-TW", "id"}
	for _, lang := range langs {
		langMap, ok := translations[lang]
		if !ok {
			t.Fatalf("missing translation map for language %q", lang)
		}
		for _, key := range requiredKeys {
			val, exists := langMap[key]
			if !exists || val == "" {
				t.Errorf("language %q missing or empty key %q", lang, key)
			}
		}
		if len(langMap) != len(requiredKeys) {
			t.Errorf("language %q has %d keys, expected %d", lang, len(langMap), len(requiredKeys))
		}
	}
}

func TestTFallbackAndFormatting(t *testing.T) {
	got := T("fr", "tx_amount_echo", "$", "12.50")
	want := "Transaction Amount: $ 12.50"
	if got != want {
		t.Errorf("T fallback = %q, want %q", got, want)
	}

	got = T("", "account_setup_done")
	want = "Your account has been set up!"
	if got != want {
		t.Errorf("T empty lang fallback = %q, want %q", got, want)
	}

	got = T("zh-TW", "language_set", "繁體中文")
	if got != "您的語言已設定為 繁體中文" {
		t.Errorf("T zh-TW formatting = %q", got)
	}

	got = T("id", "currency_set", "Indonesian Rupiah", "Rp")
	if got != "Mata uang Anda telah diatur ke Indonesian Rupiah (Rp)" {
		t.Errorf("T id formatting = %q", got)
	}

	if unknown := T("en", "nonexistent_key"); unknown != "nonexistent_key" {
		t.Errorf("T unknown key = %q, want %q", unknown, "nonexistent_key")
	}
}

func TestCategoryLabel(t *testing.T) {
	langs := []string{"en", "zh-TW", "id"}
	for _, lang := range langs {
		for _, cat := range seededCategories {
			label := CategoryLabel(lang, cat)
			if label == "" || label == cat {
				t.Errorf("CategoryLabel(%q, %q) = %q, expected translated/capitalized label", lang, cat, label)
			}
		}
	}

	if got := CategoryLabel("zh-TW", "food"); got != "餐飲" {
		t.Errorf("CategoryLabel(zh-TW, food) = %q, want 餐飲", got)
	}
	if got := CategoryLabel("id", "other expense"); got != "Pengeluaran Lainnya" {
		t.Errorf("CategoryLabel(id, other expense) = %q, want Pengeluaran Lainnya", got)
	}
	if got := CategoryLabel("fr", "salary"); got != "Salary" {
		t.Errorf("CategoryLabel fallback lang = %q, want Salary", got)
	}
	if got := CategoryLabel("zh-TW", "custom"); got != "Custom" {
		t.Errorf("CategoryLabel unknown category = %q, want Custom", got)
	}
	if got := CategoryLabel("en", ""); got != "" {
		t.Errorf("CategoryLabel empty = %q, want empty", got)
	}
	if got := CategoryLabel("zh-TW", "早餐"); got != "早餐" || !utf8.ValidString(got) {
		t.Errorf("CategoryLabel(zh-TW, 早餐) = %q (valid UTF-8: %v), want 早餐", got, utf8.ValidString(got))
	}
}
