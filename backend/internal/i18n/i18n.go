package i18n

import (
	"fmt"
	"strings"

	"github.com/atRestaurant/line-money-manager/backend/internal/textutil"
)

const defaultLang = "en"

var translations = map[string]map[string]string{
	"en": {
		"welcome":                "Hi %s,\nMy name is Money Manager!\nI will help you track your income and expenses.\nFirst, let's set up your account.",
		"prompt_language_title":  "Language",
		"prompt_language_text":   "Please select your language",
		"prompt_currency_title":  "Currency",
		"prompt_currency_text":   "Please select your currency",
		"prompt_timezone_text":   "Please select your timezone (you can change this later in Settings)",
		"language_set":           "Your language has been set to %s",
		"currency_set":           "Your currency has been set to %s (%s)",
		"timezone_set":           "Your timezone has been set to %s",
		"account_setup_done":     "Your account has been set up!",
		"type_income":            "Income",
		"type_expense":           "Expense",
		"unfinished_tx":          "Another unfinished %s transaction is still running.\nSend \"!cancel\" to discard.",
		"cancel_hint":            "Send \"!cancel\" anytime to discard.",
		"cancelled_tx":           "Running transaction has been cancelled.",
		"no_running_tx":          "No running transaction!",
		"date_already_selected":  "Date has already been selected.\nSend \"!cancel\" to discard.",
		"date_selected":          "Transaction Date: %s",
		"category_selected":      "Category: %s",
		"prompt_date_alt":        "Select transaction date",
		"prompt_date_title":      "Select Date",
		"prompt_date_text":       "Please select your transaction date",
		"btn_today":              "Today (%s)",
		"btn_select_date":        "Select date",
		"prompt_category":        "Please select the transaction category",
		"prompt_amount":          "Please enter the amount",
		"invalid_amount":         "Please enter a valid positive amount",
		"prompt_note":            "Please enter a note:",
		"tx_amount_echo":         "Transaction Amount: %s %s",
		"tx_saved":               "Your transaction has been saved",
		"label_date":             "Date",
		"label_category":         "Category",
		"label_amount":           "Amount",
		"label_note":             "Note",
		"open_dashboard":         "Open Dashboard",
		"btn_undo":               "Undo",
		"tx_undone":              "Transaction has been undone and deleted.",
		"tx_undo_not_found":      "Transaction not found or already deleted.",
		"report_title":           "Monthly Report (%s)",
		"report_income":          "Income",
		"report_expense":         "Expense",
		"report_balance":         "Balance",
		"report_top_categories":  "Top Spending Categories",
		"report_no_expenses":     "No expenses recorded this month.",
		"btn_monthly_report":     "Monthly Report",
		"help_message":           "Quick Entry (Natural Language):\nSend any one-line message with an amount and description or category:\n\nExamples:\n• lunch 12.50\n• +salary 4500\n• NT$150 beef noodles\n• 150 午餐 / 午餐150\n\nCommands:\n• report / summary — monthly report\n• !cancel — cancel guided entry\n• help — show this guide\n• Tap Undo on any receipt to delete it",
		"receipt_confirm_title":  "Confirm Receipt",
		"receipt_source_qr":      "Taiwan e-Invoice QR",
		"receipt_source_ai":      "AI Receipt Scan",
		"receipt_duplicate_warn": "⚠️ Duplicate warning: Invoice %s was already logged on %s.",
		"receipt_confirm_btn":    "Confirm & Save",
		"receipt_change_cat_btn": "Change Category",
		"receipt_cancel_btn":     "Cancel",
		"receipt_cancelled":      "Receipt scan cancelled.",
		"receipt_expired":        "This receipt draft has expired. Please send the receipt photo again.",
		"receipt_scan_failed":    "Could not read this receipt. Please try a clearer photo or enter the expense manually.",
		"receipt_unavailable":    "Receipt scanning is currently unavailable.",
		"receipt_rate_limited":   "Too many receipt scans in a short time. Please try again in a few minutes.",
		"receipt_too_large":      "Receipt image is too large. Please send a smaller photo.",
		"receipt_pick_category":  "Please choose a category for this receipt:",
		"budget_warning_near":    "⚠️ Budget alert: %s is at %.0f%% (%s%s / %s%s)",
		"budget_warning_over":    "🚨 Over budget: %s reached %.0f%% (%s%s / %s%s)",
	},
	"zh-TW": {
		"welcome":                "嗨 %s，\n我是 Money Manager！\n我會協助您記錄每天的收入與支出。\n首先，讓我們先完成帳戶設定。",
		"prompt_language_title":  "語言設定",
		"prompt_language_text":   "請選擇您的語言",
		"prompt_currency_title":  "幣別設定",
		"prompt_currency_text":   "請選擇您的幣別",
		"prompt_timezone_text":   "請選擇您的時區（之後可在設定中更改）",
		"language_set":           "您的語言已設定為 %s",
		"currency_set":           "您的幣別已設定為 %s (%s)",
		"timezone_set":           "您的時區已設定為 %s",
		"account_setup_done":     "您的帳戶已完成設定！",
		"type_income":            "收入",
		"type_expense":           "支出",
		"unfinished_tx":          "您還有一筆未完成的%s紀錄正在進行中。\n輸入「!cancel」可取消該筆紀錄。",
		"cancel_hint":            "隨時輸入「!cancel」即可取消紀錄。",
		"cancelled_tx":           "進行中的交易紀錄已取消。",
		"no_running_tx":          "目前沒有進行中的交易紀錄！",
		"date_already_selected":  "已經選擇過日期了。\n輸入「!cancel」可取消紀錄。",
		"date_selected":          "交易日期：%s",
		"category_selected":      "分類：%s",
		"prompt_date_alt":        "選擇交易日期",
		"prompt_date_title":      "選擇日期",
		"prompt_date_text":       "請選擇交易日期",
		"btn_today":              "今天 (%s)",
		"btn_select_date":        "選擇其他日期",
		"prompt_category":        "請選擇交易分類",
		"prompt_amount":          "請輸入金額",
		"invalid_amount":         "請輸入有效的正數金額",
		"prompt_note":            "請輸入備註：",
		"tx_amount_echo":         "交易金額：%s %s",
		"tx_saved":               "您的交易紀錄已儲存",
		"label_date":             "日期",
		"label_category":         "分類",
		"label_amount":           "金額",
		"label_note":             "備註",
		"open_dashboard":         "開啟儀表板",
		"btn_undo":               "復原此筆",
		"tx_undone":              "已復原並刪除此筆交易。",
		"tx_undo_not_found":      "找不到該筆交易或已被刪除。",
		"report_title":           "每月收支報表 (%s)",
		"report_income":          "收入",
		"report_expense":         "支出",
		"report_balance":         "結餘",
		"report_top_categories":  "主要支出分類",
		"report_no_expenses":     "本月尚無支出紀錄。",
		"btn_monthly_report":     "每月報表",
		"help_message":           "快速記帳（自然語言）：\n直接傳送單行訊息即可自動配對分類並記帳：\n\n範例：\n• lunch 12.50 / 午餐150\n• +salary 4500 / +薪水 45000\n• NT$150 牛肉麵\n• coffee 12.50 oat latte\n\n指令：\n• report / summary / 報表 — 查看每月報表\n• !cancel — 取消進行中的引導記帳\n• help / 幫助 / 說明 — 顯示此說明\n• 點擊收據上的「復原此筆」即可刪除此筆紀錄",
		"receipt_confirm_title":  "確認收據紀錄",
		"receipt_source_qr":      "台灣電子發票 QR",
		"receipt_source_ai":      "AI 收據辨識",
		"receipt_duplicate_warn": "⚠️ 重複提醒：發票 %s 已於 %s 記錄過。",
		"receipt_confirm_btn":    "確認並儲存",
		"receipt_change_cat_btn": "變更分類",
		"receipt_cancel_btn":     "取消",
		"receipt_cancelled":      "已取消收據記帳。",
		"receipt_expired":        "此收據草稿已過期，請重新傳送收據照片。",
		"receipt_scan_failed":    "無法辨識此收據內容，請拍攝更清晰的照片或手動輸入記帳。",
		"receipt_unavailable":    "目前無法使用收據掃描功能。",
		"receipt_rate_limited":   "短時間內掃描過多收據，請稍候幾分鐘再試。",
		"receipt_too_large":      "收據圖片過大，請傳送較小的照片。",
		"receipt_pick_category":  "請為此筆收據選擇分類：",
		"budget_warning_near":    "⚠️ 預算提醒：%s 已達 %.0f%%（%s%s / %s%s）",
		"budget_warning_over":    "🚨 超出預算：%s 已達 %.0f%%（%s%s / %s%s）",
	},
	"id": {
		"welcome":                "Hai %s,\nSaya Money Manager!\nSaya akan membantu Anda mencatat pemasukan dan pengeluaran.\nPertama, mari atur akun Anda.",
		"prompt_language_title":  "Bahasa",
		"prompt_language_text":   "Silakan pilih bahasa Anda",
		"prompt_currency_title":  "Mata Uang",
		"prompt_currency_text":   "Silakan pilih mata uang Anda",
		"prompt_timezone_text":   "Silakan pilih zona waktu Anda (dapat diubah nanti di Pengaturan)",
		"language_set":           "Bahasa Anda telah diatur ke %s",
		"currency_set":           "Mata uang Anda telah diatur ke %s (%s)",
		"timezone_set":           "Zona waktu Anda telah diatur ke %s",
		"account_setup_done":     "Akun Anda telah selesai diatur!",
		"type_income":            "Pemasukan",
		"type_expense":           "Pengeluaran",
		"unfinished_tx":          "Transaksi %s lain yang belum selesai masih berlangsung.\nKirim \"!cancel\" untuk membatalkan.",
		"cancel_hint":            "Kirim \"!cancel\" kapan saja untuk membatalkan.",
		"cancelled_tx":           "Transaksi yang sedang berjalan telah dibatalkan.",
		"no_running_tx":          "Tidak ada transaksi yang sedang berjalan!",
		"date_already_selected":  "Tanggal sudah dipilih.\nKirim \"!cancel\" untuk membatalkan.",
		"date_selected":          "Tanggal Transaksi: %s",
		"category_selected":      "Kategori: %s",
		"prompt_date_alt":        "Pilih tanggal transaksi",
		"prompt_date_title":      "Pilih Tanggal",
		"prompt_date_text":       "Silakan pilih tanggal transaksi Anda",
		"btn_today":              "Hari ini (%s)",
		"btn_select_date":        "Pilih tanggal",
		"prompt_category":        "Silakan pilih kategori transaksi",
		"prompt_amount":          "Silakan masukkan jumlah",
		"invalid_amount":         "Silakan masukkan jumlah positif yang valid",
		"prompt_note":            "Silakan masukkan catatan:",
		"tx_amount_echo":         "Jumlah Transaksi: %s %s",
		"tx_saved":               "Transaksi Anda telah disimpan",
		"label_date":             "Tanggal",
		"label_category":         "Kategori",
		"label_amount":           "Jumlah",
		"label_note":             "Catatan",
		"open_dashboard":         "Buka Dasbor",
		"btn_undo":               "Batalkan",
		"tx_undone":              "Transaksi telah dibatalkan dan dihapus.",
		"tx_undo_not_found":      "Transaksi tidak ditemukan atau sudah dihapus.",
		"report_title":           "Laporan Bulanan (%s)",
		"report_income":          "Pemasukan",
		"report_expense":         "Pengeluaran",
		"report_balance":         "Saldo",
		"report_top_categories":  "Kategori Pengeluaran Teratas",
		"report_no_expenses":     "Belum ada pengeluaran bulan ini.",
		"btn_monthly_report":     "Laporan Bulanan",
		"help_message":           "Catat Cepat (Bahasa Alami):\nKirim satu baris pesan berisi nominal dan keterangan atau kategori:\n\nContoh:\n• lunch 12.50\n• +salary 4500\n• Rp50000 makan siang\n• coffee 12.50 oat latte\n\nPerintah:\n• report / summary / laporan — laporan bulanan\n• !cancel — batalkan entri terpandu\n• help / bantuan — tampilkan panduan ini\n• Ketuk Batalkan pada struk untuk menghapus transaksi",
		"receipt_confirm_title":  "Konfirmasi Struk",
		"receipt_source_qr":      "QR e-Invoice Taiwan",
		"receipt_source_ai":      "Pindai Struk AI",
		"receipt_duplicate_warn": "⚠️ Peringatan duplikat: Faktur %s sudah dicatat pada %s.",
		"receipt_confirm_btn":    "Konfirmasi & Simpan",
		"receipt_change_cat_btn": "Ubah Kategori",
		"receipt_cancel_btn":     "Batal",
		"receipt_cancelled":      "Pemindaian struk dibatalkan.",
		"receipt_expired":        "Draf struk ini sudah kedaluwarsa. Silakan kirim ulang foto struk.",
		"receipt_scan_failed":    "Gagal membaca struk ini. Silakan coba foto yang lebih jelas atau catat secara manual.",
		"receipt_unavailable":    "Pemindaian struk saat ini tidak tersedia.",
		"receipt_rate_limited":   "Terlalu banyak pemindaian struk dalam waktu singkat. Silakan coba lagi beberapa menit lagi.",
		"receipt_too_large":      "Gambar struk terlalu besar. Silakan kirim foto yang lebih kecil.",
		"receipt_pick_category":  "Silakan pilih kategori untuk struk ini:",
		"budget_warning_near":    "⚠️ Peringatan anggaran: %s mencapai %.0f%% (%s%s / %s%s)",
		"budget_warning_over":    "🚨 Melebihi anggaran: %s mencapai %.0f%% (%s%s / %s%s)",
	},
}

var categoryLabels = map[string]map[string]string{
	"en": {
		"salary":        "Salary",
		"bonus":         "Bonus",
		"investment":    "Investment",
		"other income":  "Other Income",
		"food":          "Food",
		"transport":     "Transport",
		"shopping":      "Shopping",
		"bills":         "Bills",
		"entertainment": "Entertainment",
		"health":        "Health",
		"other expense": "Other Expense",
	},
	"zh-TW": {
		"salary":        "薪資",
		"bonus":         "獎金",
		"investment":    "投資",
		"other income":  "其他收入",
		"food":          "餐飲",
		"transport":     "交通",
		"shopping":      "購物",
		"bills":         "帳單",
		"entertainment": "娛樂",
		"health":        "醫療健康",
		"other expense": "其他支出",
	},
	"id": {
		"salary":        "Gaji",
		"bonus":         "Bonus",
		"investment":    "Investasi",
		"other income":  "Pemasukan Lainnya",
		"food":          "Makanan",
		"transport":     "Transportasi",
		"shopping":      "Belanja",
		"bills":         "Tagihan",
		"entertainment": "Hiburan",
		"health":        "Kesehatan",
		"other expense": "Pengeluaran Lainnya",
	},
}

// T returns the localized string for langCode and key, falling back to English
// when the language or key is missing. If args are provided, it formats the
// string using fmt.Sprintf.
func T(langCode, key string, args ...any) string {
	tmpl, ok := lookupTranslation(langCode, key)
	if !ok {
		tmpl, ok = lookupTranslation(defaultLang, key)
	}
	if !ok {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(tmpl, args...)
	}
	return tmpl
}

func lookupTranslation(langCode, key string) (string, bool) {
	langMap, ok := translations[langCode]
	if !ok {
		return "", false
	}
	val, ok := langMap[key]
	return val, ok
}

// CategoryLabel returns the localized label for a seeded category name,
// falling back to English and then to the capitalized category name.
func CategoryLabel(langCode, name string) string {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if langMap, ok := categoryLabels[langCode]; ok {
		if label, ok := langMap[normalized]; ok {
			return label
		}
	}
	if enMap, ok := categoryLabels[defaultLang]; ok {
		if label, ok := enMap[normalized]; ok {
			return label
		}
	}
	return textutil.Capitalize(name)
}
