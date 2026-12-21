package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/testutil"
	"golang.org/x/text/encoding/traditionalchinese"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type fakeInvoiceTxWriter struct {
	existingByInv map[string]*model.Transaction
	created       []*model.Transaction
	findErr       error
	createErr     error
	nextID        int
}

func (f *fakeInvoiceTxWriter) FindByUserAndInvoiceNumber(_ context.Context, _ uuid.UUID, invoiceNumber string) (*model.Transaction, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	if tx, ok := f.existingByInv[invoiceNumber]; ok {
		return tx, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeInvoiceTxWriter) Create(_ context.Context, tx *model.Transaction) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.nextID++
	tx.ID = testutil.UUID(f.nextID)
	f.created = append(f.created, tx)
	return nil
}

type fakeInvoiceFullTxRepo struct {
	fakeInvoiceTxRepo
	fakeInvoiceTxWriter
}

type fakeInvoiceCategoryLister struct {
	cats []model.Category
	err  error
}

func (f *fakeInvoiceCategoryLister) ListCategoriesForUser(_ context.Context, _ uuid.UUID, _ *model.TransactionType) ([]model.Category, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.cats, nil
}

func TestParseTaiwanCarrierCSV_FormatA(t *testing.T) {
	raw := strings.Join([]string{
		"\xEF\xBB\xBFM|手機條碼|/ABC1234|20260315|12345678|統一超商|ab12345678|155|正常",
		"D|ab12345678|65|美式咖啡",
		"D|AB12345678|90|三明治",
		"M|手機條碼|/ABC1234|115/03/16|87654321|全家便利商店|CD22334455|80|作廢",
		"D|CD22334455|80|礦泉水",
		"M|手機條碼|/ABC1234|1150317|11112222|星巴克|EF33445566|145|VOID",
		"M|手機條碼|/ABC1234|2026-03-18|33334444|Taiwan Taxi|GH44556677|320|開立",
		"M|手機條碼|/ABC1234|2026/03/19|33334444|BadInv|BAD123|100|正常",
		"M|手機條碼|/ABC1234|2026/03/19|33334444|ZeroAmt|IJ55667788|0|正常",
		"M|手機條碼|/ABC1234|2026/03/19|33334444|TooBig|KL66778899|1000000001|正常",
		"M|手機條碼|/ABC1234|bad-date|33334444|BadDate|MN77889900|50|正常",
		"M|short|row",
	}, "\r\n")

	parsed, skippedInvalid, err := ParseTaiwanCarrierCSV([]byte(raw))
	if err != nil {
		t.Fatalf("ParseTaiwanCarrierCSV Format A failed: %v", err)
	}
	if skippedInvalid != 5 {
		t.Fatalf("skippedInvalid = %d, want 5", skippedInvalid)
	}
	if len(parsed) != 2 {
		t.Fatalf("len(parsed) = %d, want 2: %+v", len(parsed), parsed)
	}

	first := parsed[0]
	if first.InvoiceNumber != "AB12345678" || first.Date.Format("2006-01-02") != "2026-03-15" ||
		first.Amount != 155 || first.StoreName != "統一超商" {
		t.Fatalf("unexpected first parsed invoice: %+v", first)
	}
	if len(first.Items) != 2 || first.Items[0] != "美式咖啡" || first.Items[1] != "三明治" {
		t.Fatalf("unexpected first items: %+v", first.Items)
	}

	second := parsed[1]
	if second.InvoiceNumber != "GH44556677" || second.Date.Format("2006-01-02") != "2026-03-18" ||
		second.Amount != 320 || second.StoreName != "Taiwan Taxi" || len(second.Items) != 0 {
		t.Fatalf("unexpected second parsed invoice: %+v", second)
	}
}

func TestParseTaiwanCarrierCSV_FormatB_ChineseAndEnglishAndROCDates(t *testing.T) {
	csvChinese := strings.Join([]string{
		"發票號碼,發票日期,商店名稱,品項,總金額,發票狀態",
		`AA11223344,115/03/05,"7-ELEVEN","拿鐵, 茶葉蛋","1,250",正常`,
		"BB22334455,1150306,全家,便當,95,已作廢",
		"CC33445566,2026/03/07,MRT,,35,",
		"INVALID,2026-03-08,Shop,Item,50,正常",
	}, "\n")

	parsed, skippedInvalid, err := ParseTaiwanCarrierCSV([]byte(csvChinese))
	if err != nil {
		t.Fatalf("Format B Chinese failed: %v", err)
	}
	if skippedInvalid != 1 {
		t.Fatalf("skippedInvalid = %d, want 1", skippedInvalid)
	}
	if len(parsed) != 2 {
		t.Fatalf("len(parsed) = %d, want 2", len(parsed))
	}
	if parsed[0].InvoiceNumber != "AA11223344" || parsed[0].Date.Format("2006-01-02") != "2026-03-05" ||
		parsed[0].Amount != 1250 || parsed[0].StoreName != "7-ELEVEN" ||
		len(parsed[0].Items) != 2 || parsed[0].Items[0] != "拿鐵" || parsed[0].Items[1] != "茶葉蛋" {
		t.Fatalf("unexpected Chinese row 0: %+v", parsed[0])
	}
	if parsed[1].InvoiceNumber != "CC33445566" || parsed[1].Date.Format("2006-01-02") != "2026-03-07" ||
		parsed[1].Amount != 35 || parsed[1].StoreName != "MRT" {
		t.Fatalf("unexpected Chinese row 1: %+v", parsed[1])
	}

	csvEnglish := strings.Join([]string{
		"invoice_number,date,merchant,items,total,status",
		"dd44556677,2026-04-01,Starbucks,Americano,135,Issued",
		"EE55667788,20260402,Uber,Ride,250,Voided",
	}, "\n")

	parsedEn, skippedEn, err := ParseTaiwanCarrierCSV([]byte(csvEnglish))
	if err != nil {
		t.Fatalf("Format B English failed: %v", err)
	}
	if skippedEn != 0 || len(parsedEn) != 1 {
		t.Fatalf("expected 1 valid English row and 0 invalid, got len=%d skipped=%d", len(parsedEn), skippedEn)
	}
	if parsedEn[0].InvoiceNumber != "DD44556677" || parsedEn[0].Date.Format("2006-01-02") != "2026-04-01" ||
		parsedEn[0].StoreName != "Starbucks" || parsedEn[0].Amount != 135 {
		t.Fatalf("unexpected English row: %+v", parsedEn[0])
	}
}

func TestParseTaiwanCarrierCSV_Big5EncodingAndLimits(t *testing.T) {
	utf8Text := "發票號碼,消費日期,商店店名,消費明細,發票金額,狀態\nZZ12345678,2026/05/01,統一超商,珍珠奶茶,65,開立\n"
	big5Bytes, err := traditionalchinese.Big5.NewEncoder().Bytes([]byte(utf8Text))
	if err != nil {
		t.Fatalf("encode Big5: %v", err)
	}

	parsed, skipped, err := ParseTaiwanCarrierCSV(big5Bytes)
	if err != nil {
		t.Fatalf("ParseTaiwanCarrierCSV Big5 failed: %v", err)
	}
	if skipped != 0 || len(parsed) != 1 {
		t.Fatalf("expected 1 parsed Big5 row, got len=%d skipped=%d", len(parsed), skipped)
	}
	if parsed[0].StoreName != "統一超商" || len(parsed[0].Items) != 1 || parsed[0].Items[0] != "珍珠奶茶" {
		t.Fatalf("unexpected decoded Big5 fields: %+v", parsed[0])
	}

	// Empty file rejected
	if _, _, err := ParseTaiwanCarrierCSV([]byte("\xEF\xBB\xBF   \n\r\n")); !errors.Is(err, ErrInvalidInvoiceCSV) {
		t.Fatalf("expected ErrInvalidInvoiceCSV for empty file, got %v", err)
	}

	// Header-only Format B rejected
	if _, _, err := ParseTaiwanCarrierCSV([]byte("invoice_number,date,amount\n")); !errors.Is(err, ErrInvalidInvoiceCSV) {
		t.Fatalf("expected ErrInvalidInvoiceCSV for header-only file, got %v", err)
	}

	// Exceeding MaxInvoiceCSVRows rejected (Format B)
	var sb strings.Builder
	sb.WriteString("invoice_number,date,amount\n")
	for i := 0; i < MaxInvoiceCSVRows+1; i++ {
		fmt.Fprintf(&sb, "AA%08d,2026-03-01,100\n", i)
	}
	if _, _, err := ParseTaiwanCarrierCSV([]byte(sb.String())); !errors.Is(err, ErrInvalidInvoiceCSV) {
		t.Fatalf("expected ErrInvalidInvoiceCSV for >MaxInvoiceCSVRows in Format B, got %v", err)
	}

	// Exceeding MaxInvoiceCSVRows rejected (Format A)
	var pipeSB strings.Builder
	for i := 0; i < MaxInvoiceCSVRows+1; i++ {
		fmt.Fprintf(&pipeSB, "M|條碼|/ABC|20260301|12345678|Shop|AA%08d|100|正常\n", i)
	}
	if _, _, err := ParseTaiwanCarrierCSV([]byte(pipeSB.String())); !errors.Is(err, ErrInvalidInvoiceCSV) {
		t.Fatalf("expected ErrInvalidInvoiceCSV for >MaxInvoiceCSVRows in Format A, got %v", err)
	}
}

func TestInvoiceService_ImportCarrierCSV_TWDGatingDedupeCategoriesAndSearch(t *testing.T) {
	ctx := context.Background()

	// Non-TWD user rejected with ErrCurrencyNotTWD
	usdUser := newTestUser("en", "$", 2, "UTC")
	usdUser.Currency.Code = "USD"
	usdSvc := newInvoiceServiceWithDeps(&fakeInvoiceFullTxRepo{}, &fakeUserRepo{user: usdUser})
	if _, err := usdSvc.ImportCarrierCSV(ctx, testutil.UUID(7), []byte("invoice_number,date,amount\nAA12345678,2026-03-01,100\n")); !errors.Is(err, ErrCurrencyNotTWD) {
		t.Fatalf("expected ErrCurrencyNotTWD for USD user, got %v", err)
	}

	// TWD user end-to-end import
	twdUser := newTestUser("zh-TW", "NT$", 0, "Asia/Taipei")
	twdUser.Currency.Code = "TWD"

	var indexedCount atomic.Int32
	meiliSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/indexes/transactions/documents" {
			indexedCount.Add(1)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer meiliSrv.Close()

	searchSvc := NewSearchService(&config.Config{MeiliHost: meiliSrv.URL}, nil)

	uid := testutil.UUID(7)
	txRepo := &fakeInvoiceFullTxRepo{
		fakeInvoiceTxWriter: fakeInvoiceTxWriter{
			existingByInv: map[string]*model.Transaction{
				"AA11111111": {ID: testutil.UUID(99), UserID: testutil.UUID(7)},
			},
		},
	}
	catLister := &fakeInvoiceCategoryLister{
		cats: []model.Category{
			{ID: testutil.UUID(1), Type: model.TypeExpense, Name: "food", Aliases: datatypes.JSON(`["coffee","lunch","7-eleven"]`)},
			{ID: testutil.UUID(2), Type: model.TypeExpense, Name: "transport", Aliases: datatypes.JSON(`["uber","mrt","taxi"]`)},
			{ID: testutil.UUID(3), UserID: &uid, Type: model.TypeExpense, Name: "Bubble Tea", Aliases: datatypes.JSON(`["boba","珍珠奶茶"]`)},
			{ID: testutil.UUID(4), Type: model.TypeExpense, Name: "other expense", Aliases: datatypes.JSON(`["misc","other"]`)},
		},
	}

	svc := newInvoiceServiceWithDeps(txRepo, &fakeUserRepo{user: twdUser})
	svc.SetCategoryLister(catLister)
	svc.SetSearchService(searchSvc)

	csvPayload := strings.Join([]string{
		"M|手機條碼|/ABC|20260310|11111111|OldStore|AA11111111|100|正常", // DB duplicate
		"M|手機條碼|/ABC|20260311|22222222|7-ELEVEN|BB22222222|120|正常",
		"D|BB22222222|60|Coffee",
		"D|BB22222222|60|Sandwich",
		"M|手機條碼|/ABC|20260311|22222222|7-ELEVEN|BB22222222|120|正常", // In-file duplicate
		"M|手機條碼|/ABC|20260312|33333333|50嵐|CC33333333|65|正常",
		"D|CC33333333|65|珍珠奶茶",
		"M|手機條碼|/ABC|20260313|44444444|Mystery Shop|DD44444444|500|正常",
		"M|手機條碼|/ABC|20260314|55555555||EE55555555|88|正常",
		"M|手機條碼|/ABC|20260315|66666666|Bad|INVALID|50|正常", // Invalid
		"M|手機條碼|/ABC|20260315|66666666|Voided|FF66666666|50|作廢",
	}, "\n")

	resp, err := svc.ImportCarrierCSV(ctx, testutil.UUID(7), []byte(csvPayload))
	if err != nil {
		t.Fatalf("ImportCarrierCSV failed: %v", err)
	}

	if resp.Imported != 4 || resp.SkippedDuplicates != 2 || resp.SkippedInvalid != 1 || resp.TotalRows != 7 {
		t.Fatalf("unexpected ImportInvoicesResponse: %+v", resp)
	}
	if len(txRepo.created) != 4 {
		t.Fatalf("created txs = %d, want 4", len(txRepo.created))
	}

	// Verify tx 0: 7-ELEVEN - Coffee, Sandwich -> food (ID 1)
	tx0 := txRepo.created[0]
	if tx0.Type != model.TypeExpense || tx0.Step != model.StepCompleteQuick ||
		tx0.InvoiceNumber == nil || *tx0.InvoiceNumber != "BB22222222" ||
		tx0.CategoryID == nil || *tx0.CategoryID != testutil.UUID(1) ||
		tx0.Note != "7-ELEVEN - Coffee, Sandwich" || tx0.Amount != 120 {
		t.Fatalf("unexpected tx0: %+v", tx0)
	}

	// Verify tx 1: 50嵐 - 珍珠奶茶 -> user custom category Bubble Tea (ID 3)
	tx1 := txRepo.created[1]
	if tx1.CategoryID == nil || *tx1.CategoryID != testutil.UUID(3) || tx1.Note != "50嵐 - 珍珠奶茶" {
		t.Fatalf("unexpected tx1: %+v", tx1)
	}

	// Verify tx 2: Mystery Shop -> fallback other expense (ID 4)
	tx2 := txRepo.created[2]
	if tx2.CategoryID == nil || *tx2.CategoryID != testutil.UUID(4) || tx2.Note != "Mystery Shop" {
		t.Fatalf("unexpected tx2: %+v", tx2)
	}

	// Verify tx 3: no store name & no items -> "Invoice EE55555555"
	tx3 := txRepo.created[3]
	if tx3.Note != "Invoice EE55555555" || tx3.CategoryID == nil || *tx3.CategoryID != testutil.UUID(4) {
		t.Fatalf("unexpected tx3: %+v", tx3)
	}

	// Wait briefly for async search indexing calls
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && indexedCount.Load() < 4 {
		time.Sleep(10 * time.Millisecond)
	}
	if indexedCount.Load() != 4 {
		t.Fatalf("expected 4 async Meilisearch index calls, got %d", indexedCount.Load())
	}
}

func TestParseTaiwanCarrierCSV_RealMOFItemizedExport(t *testing.T) {
	realCSV := "\xEF\xBB\xBF" + strings.Join([]string{
		"載具自訂名稱,發票日期,發票號碼,發票金額,發票狀態,折讓,賣方統一編號,賣方名稱,賣方地址,買方統編,消費明細_數量,消費明細_單價,消費明細_金額,消費明細_品名",
		"手機條碼,20261207,HA05336652,99,開立已確認,否,54913854,統一超商股份有限公司新竹市第一五七分公司,新竹市東區大學路1001-2號,,1,99,99,波隆那風肉醬焗烤麵",
		"手機條碼,20261207,HA05336652,-12,開立已確認,否,54913854,統一超商股份有限公司新竹市第一五七分公司,新竹市東區大學路1001-2號,,1,-12,-12,折扣（12％）",
		"手機條碼,20261206,HZ57082934,80,開立已確認,否,92622862,龍禾餐飲館,新竹市東區軍功里建功一路３８―１號,,1,80,80,17.皮蛋肉燥麵",
		"手機條碼,20261206,HZ57082934,120,開立已確認,否,92622862,龍禾餐飲館,新竹市東區軍功里建功一路３８―１號,,1,120,120,4.韭黃鮮蝦煎餃",
		"手機條碼,20261205,HU00733084,150,開立已確認,否,19651039,包先生小館,新竹縣竹東鎮北興路3段160號,,1,150,150,餐飲費",
		"手機條碼,20261205,HM57428488,50,開立已確認,否,28435913,好市多股份有限公司新竹分公司,慈雲路188號東區,,1,50,50,豬肉熱狗&汽水",
		"手機條碼,20261205,GV80951038,149,開立已確認,否,82348654,迪卡儂運動有限公司新竹營業所,新竹市東區埔頂里慈雲路126號,,1,149,149,CN SHAKER S 500ML GRAY 500 ML",
		"手機條碼,20261205,GN91957177,39,開立已確認,否,90728538,全家便利商店股份有限公司新竹縣第一三九分公司,新竹縣北埔鄉仁愛路３９號,,1,39,39,福樂超能蛋白牛乳奶茶風味",
		"手機條碼,20261202,HM57391265,1999,開立已確認,否,28435913,好市多股份有限公司新竹分公司,慈雲路188號東區,,1,1999,1999,紅牛乳清烏龍奶茶",
		"手機條碼,20261202,HM57391265,-400,開立已確認,否,28435913,好市多股份有限公司新竹分公司,慈雲路188號東區,,1,-400,-400,營養品回饋金",
		"手機條碼,20261202,HM57391265,-500,開立已確認,否,28435913,好市多股份有限公司新竹分公司,慈雲路188號東區,,1,-500,-500,RAF FY27 P1-P3 EM",
		"手機條碼,20261202,HM57391265,-500,開立已確認,否,28435913,好市多股份有限公司新竹分公司,慈雲路188號東區,,1,-500,-500,RAF FY27 P1-P3 EM",
		"手機條碼,20261202,HM57389493,99,開立已確認,否,28435913,好市多股份有限公司新竹分公司,慈雲路188號東區,,1,99,99,鮑魚粥",
		"手機條碼,20261202,HM57389493,299,開立已確認,否,28435913,好市多股份有限公司新竹分公司,慈雲路188號東區,,1,299,299,18吋夏威夷披薩",
		"手機條碼,20261202,HM57389493,-299,開立已確認,否,28435913,好市多股份有限公司新竹分公司,慈雲路188號東區,,1,-299,-299,18吋夏威夷披薩",
		"手機條碼,20261202,HM57389493,59,開立已確認,否,28435913,好市多股份有限公司新竹分公司,慈雲路188號東區,,1,59,59,夏威夷披薩單片",
		"手機條碼,20261202,HA05330173,59,開立已確認,否,54913854,統一超商股份有限公司新竹市第一五七分公司,新竹市東區大學路1001-2號,,1,59,59,(吊)21Plus椒麻雞胸肉",
		"手機條碼,20261202,HA05330173,-7,開立已確認,否,54913854,統一超商股份有限公司新竹市第一五七分公司,新竹市東區大學路1001-2號,,1,-7,-7,折扣（12％）",
		"手機條碼,20261201,HS59080328,210,開立已確認,否,56801904,新加坡商蝦皮娛樂電商有限公司台灣分公司,臺北市信義區忠孝東路四段５５５號十七樓,87557573,1,210,210,POLYWELL USB3.1 Type-C 3A 0.5~3米 高速傳輸充電線 5Gbps 60W 寶利威爾 台灣現貨",
		"手機條碼,20261201,HS59080328,195,開立已確認,否,56801904,新加坡商蝦皮娛樂電商有限公司台灣分公司,臺北市信義區忠孝東路四段５５５號十七樓,87557573,1,195,195,POLYWELL DP線 1.2版 1米~5米 4K60Hz UHD Displayport 傳輸線 寶利威爾 台灣現貨",
		"手機條碼,20261201,HS59080328,-19,開立已確認,否,56801904,新加坡商蝦皮娛樂電商有限公司台灣分公司,臺北市信義區忠孝東路四段５５５號十七樓,87557573,1,-19,-19,賣家折扣",
		"手機條碼,20261201,HS59080328,1785,開立已確認,否,56801904,新加坡商蝦皮娛樂電商有限公司台灣分公司,臺北市信義區忠孝東路四段５５５號十七樓,87557573,1,1785,1785,POLYWELL USB3.0 Type-A公對A母 5米~20米 5Gbps 主動式增益延長線 寶利威爾 台灣現貨",
		"手機條碼,20261201,HA05329525,99,開立已確認,否,54913854,統一超商股份有限公司新竹市第一五七分公司,新竹市東區大學路1001-2號,,1,99,99,21Plus主廚烤雞時蔬餐",
		"手機條碼,20261201,HA05329525,-12,開立已確認,否,54913854,統一超商股份有限公司新竹市第一五七分公司,新竹市東區大學路1001-2號,,1,-12,-12,折扣（12％）",
		"手機條碼,20261201,HA05329198,59,開立已確認,否,54913854,統一超商股份有限公司新竹市第一五七分公司,新竹市東區大學路1001-2號,,1,59,59,(吊)21Plus椒麻雞胸肉",
		"手機條碼,20261201,HA05329198,-7,開立已確認,否,54913854,統一超商股份有限公司新竹市第一五七分公司,新竹市東區大學路1001-2號,,1,-7,-7,折扣（12％）",
		"捐贈或作廢之發票，字軌號碼均會隱末3碼",
		"注意：本功能所下載之雲端發票明細檔案可能因賣方營業人後續作廢或折讓等原因而產生誤差。",
	}, "\n")

	invoices, skippedInvalid, err := ParseTaiwanCarrierCSV([]byte(realCSV))
	if err != nil {
		t.Fatalf("ParseTaiwanCarrierCSV(realCSV) unexpected error: %v", err)
	}
	if skippedInvalid != 0 {
		t.Errorf("expected 0 skippedInvalid, got %d", skippedInvalid)
	}
	if len(invoices) != 12 {
		t.Fatalf("expected 12 unique invoices, got %d", len(invoices))
	}

	wantTotals := map[string]float64{
		"HA05336652": 87,
		"HZ57082934": 200,
		"HU00733084": 150,
		"HM57428488": 50,
		"GV80951038": 149,
		"GN91957177": 39,
		"HM57391265": 599,
		"HM57389493": 158,
		"HA05330173": 52,
		"HS59080328": 2171,
		"HA05329525": 87,
		"HA05329198": 52,
	}
	totalSum := 0.0
	for _, inv := range invoices {
		want, ok := wantTotals[inv.InvoiceNumber]
		if !ok {
			t.Fatalf("unexpected invoice number %s", inv.InvoiceNumber)
		}
		if inv.Amount != want {
			t.Errorf("invoice %s amount = %v, want %v", inv.InvoiceNumber, inv.Amount, want)
		}
		totalSum += inv.Amount
	}
	if totalSum != 3794 {
		t.Errorf("total sum = %v, want 3794", totalSum)
	}
}

type fakeInvoiceLedgerFinder struct {
	ledger    *model.Ledger
	gotPrefer uuid.UUID
}

func (f *fakeInvoiceLedgerFinder) FindByCurrencyCode(_ context.Context, _ uuid.UUID, code string, preferID uuid.UUID) (*model.Ledger, error) {
	f.gotPrefer = preferID
	if f.ledger == nil || code != "TWD" {
		return nil, gorm.ErrRecordNotFound
	}
	return f.ledger, nil
}

func TestInvoiceService_ImportCarrierCSV_UsesTWDLedgerWhenAnotherIsActive(t *testing.T) {
	ctx := context.Background()
	csvPayload := []byte("M|手機條碼|/ABC|20260311|22222222|7-ELEVEN|BB22222222|120|正常\n")

	idrUser := newTestUser("en", "Rp", 0, "Asia/Jakarta")
	idrUser.Currency.Code = "IDR"
	idrUser.ActiveLedgerID = ptrUUID(testutil.UUID(5))

	// No TWD ledger at all: invoices stay unavailable.
	noTWD := newInvoiceServiceWithDeps(&fakeInvoiceFullTxRepo{}, &fakeUserRepo{user: idrUser})
	noTWD.SetLedgerFinder(&fakeInvoiceLedgerFinder{})
	if _, err := noTWD.ImportCarrierCSV(ctx, testutil.UUID(7), csvPayload); !errors.Is(err, ErrCurrencyNotTWD) {
		t.Fatalf("without a TWD ledger: err = %v, want ErrCurrencyNotTWD", err)
	}

	// With a TWD ledger: invoices go there, not to the active IDR ledger.
	txRepo := &fakeInvoiceFullTxRepo{}
	finder := &fakeInvoiceLedgerFinder{ledger: &model.Ledger{
		ID: testutil.UUID(9), UserID: testutil.UUID(7), Currency: &model.Currency{Code: "TWD", Symbol: "NT$"},
	}}
	svc := newInvoiceServiceWithDeps(txRepo, &fakeUserRepo{user: idrUser})
	svc.SetLedgerFinder(finder)
	resp, err := svc.ImportCarrierCSV(ctx, testutil.UUID(7), csvPayload)
	if err != nil {
		t.Fatalf("ImportCarrierCSV: %v", err)
	}
	if resp.Imported != 1 || len(txRepo.created) != 1 {
		t.Fatalf("imported = %d, created = %d, want 1", resp.Imported, len(txRepo.created))
	}
	if got := txRepo.created[0].LedgerID; got != testutil.UUID(9) {
		t.Fatalf("invoice saved to ledger %d, want the TWD ledger 9", got)
	}
	if finder.gotPrefer != testutil.UUID(5) {
		t.Fatalf("lookup preferred ledger %d, want the active ledger 5", finder.gotPrefer)
	}
}
