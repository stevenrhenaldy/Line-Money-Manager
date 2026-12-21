package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
)

type fakeInvoiceDrawStore struct {
	upserted  []model.InvoiceDraw
	byPeriod  map[[2]int]*model.InvoiceDraw
	upsertErr error
	findErr   error
}

func (f *fakeInvoiceDrawStore) Upsert(_ context.Context, draw *model.InvoiceDraw) error {
	if f.upsertErr != nil {
		return f.upsertErr
	}
	f.upserted = append(f.upserted, *draw)
	if f.byPeriod == nil {
		f.byPeriod = make(map[[2]int]*model.InvoiceDraw)
	}
	copyDraw := *draw
	f.byPeriod[[2]int{draw.Year, int(draw.StartMonth)}] = &copyDraw
	return nil
}

func (f *fakeInvoiceDrawStore) FindByPeriod(_ context.Context, year, startMonth int) (*model.InvoiceDraw, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	if d, ok := f.byPeriod[[2]int{year, startMonth}]; ok {
		return d, nil
	}
	return nil, gorm.ErrRecordNotFound
}

const sampleMOFFeedXML = `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0">
  <channel>
    <title>統一發票中獎號碼</title>
    <item>
      <title>115年09~10月</title>
      <link>https://invoice.etax.nat.gov.tw/</link>
      <description><![CDATA[<p>特別獎：28630525</p><p>特獎：90028580</p><p>頭獎：27438703、27813731、31836776</p>]]></description>
      <pubDate>Wed, 25 Nov 2026 14:00:00 +0800</pubDate>
    </item>
    <item>
      <title>115年07~08月</title>
      <link>https://invoice.etax.nat.gov.tw/</link>
      <description><![CDATA[<p>特別獎：11112222</p><p>特獎：33334444</p><p>頭獎：55556666、77778888、99990000</p>]]></description>
      <pubDate>Fri, 25 Sep 2026 06:00:00 GMT</pubDate>
    </item>
  </channel>
</rss>`

func TestParseMOFFeedXML(t *testing.T) {
	draws, err := ParseMOFFeedXML([]byte(sampleMOFFeedXML))
	if err != nil {
		t.Fatalf("ParseMOFFeedXML failed: %v", err)
	}
	if len(draws) != 2 {
		t.Fatalf("expected 2 draws, got %d", len(draws))
	}

	first := draws[0]
	if first.Year != 2026 || first.StartMonth != 9 {
		t.Fatalf("unexpected period: year=%d start_month=%d", first.Year, first.StartMonth)
	}
	if first.SpecialPrize != "28630525" || first.GrandPrize != "90028580" {
		t.Fatalf("unexpected special/grand: %s / %s", first.SpecialPrize, first.GrandPrize)
	}

	var firstPrizes []string
	if err := json.Unmarshal(first.FirstPrizes, &firstPrizes); err != nil {
		t.Fatalf("unmarshal FirstPrizes failed: %v", err)
	}
	wantFirst := []string{"27438703", "27813731", "31836776"}
	if len(firstPrizes) != len(wantFirst) {
		t.Fatalf("expected %d first prizes, got %d (%v)", len(wantFirst), len(firstPrizes), firstPrizes)
	}
	for i, w := range wantFirst {
		if firstPrizes[i] != w {
			t.Fatalf("first prize[%d]: want %s, got %s", i, w, firstPrizes[i])
		}
	}

	if first.PublishedAt == nil {
		t.Fatal("expected PublishedAt to be parsed for RFC1123Z")
	}
	wantPub := time.Date(2026, 11, 25, 6, 0, 0, 0, time.UTC)
	if !first.PublishedAt.Equal(wantPub) {
		t.Fatalf("PublishedAt: want %v, got %v", wantPub, *first.PublishedAt)
	}

	second := draws[1]
	if second.Year != 2026 || second.StartMonth != 7 {
		t.Fatalf("unexpected second period: year=%d start_month=%d", second.Year, second.StartMonth)
	}
	if second.PublishedAt == nil {
		t.Fatal("expected PublishedAt to be parsed for RFC1123")
	}
}

func TestParseMOFFeedXML_InvalidXML(t *testing.T) {
	if _, err := ParseMOFFeedXML([]byte("<rss><broken")); err == nil {
		t.Fatal("expected error for invalid XML")
	}
}

func TestInvoiceDrawSyncer_Sync(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, _ = w.Write([]byte(sampleMOFFeedXML))
	}))
	defer srv.Close()

	store := &fakeInvoiceDrawStore{}
	syncer := NewInvoiceDrawSyncer(store, srv.URL)

	count, err := syncer.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 synced draws, got %d", count)
	}
	if len(store.upserted) != 2 {
		t.Fatalf("expected 2 stored draws, got %d", len(store.upserted))
	}
	if store.upserted[0].Year != 2026 || store.upserted[0].StartMonth != 9 {
		t.Fatalf("unexpected stored draw[0]: %+v", store.upserted[0])
	}
}

func TestInvoiceDrawSyncer_SyncHTTPErrorAndStoreError(t *testing.T) {
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer errSrv.Close()

	store := &fakeInvoiceDrawStore{}
	syncer := NewInvoiceDrawSyncer(store, errSrv.URL)
	if _, err := syncer.Sync(context.Background()); err == nil {
		t.Fatal("expected error on 502 response")
	}

	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sampleMOFFeedXML))
	}))
	defer okSrv.Close()

	storeErr := &fakeInvoiceDrawStore{upsertErr: errors.New("db down")}
	syncer2 := NewInvoiceDrawSyncer(storeErr, okSrv.URL)
	if _, err := syncer2.Sync(context.Background()); err == nil {
		t.Fatal("expected error on store upsert failure")
	}
}

func TestShouldPollAnnouncement(t *testing.T) {
	loc := taipeiLocation()

	cases := []struct {
		name           string
		ts             time.Time
		wantYear       int
		wantStartMonth int
		wantShould     bool
	}{
		{
			name:           "25th odd month at 13:30",
			ts:             time.Date(2026, 11, 25, 13, 30, 0, 0, loc),
			wantYear:       2026,
			wantStartMonth: 9,
			wantShould:     true,
		},
		{
			name:           "25th odd month at 15:00",
			ts:             time.Date(2026, 11, 25, 15, 0, 0, 0, loc),
			wantYear:       2026,
			wantStartMonth: 9,
			wantShould:     true,
		},
		{
			name:           "25th odd month at 19:00 outside window",
			ts:             time.Date(2026, 11, 25, 19, 0, 0, 0, loc),
			wantYear:       0,
			wantStartMonth: 0,
			wantShould:     false,
		},
		{
			name:           "Jan 25 wraps to previous year Nov-Dec",
			ts:             time.Date(2027, 1, 25, 14, 15, 0, 0, loc),
			wantYear:       2026,
			wantStartMonth: 11,
			wantShould:     true,
		},
		{
			name:           "non-25th at 14:10 safety net",
			ts:             time.Date(2026, 11, 26, 14, 10, 0, 0, loc),
			wantYear:       0,
			wantStartMonth: 0,
			wantShould:     true,
		},
		{
			name:           "non-25th at 15:00 outside safety net",
			ts:             time.Date(2026, 11, 26, 15, 0, 0, 0, loc),
			wantYear:       0,
			wantStartMonth: 0,
			wantShould:     false,
		},
		{
			name:           "25th even month at 15:00 is not draw day",
			ts:             time.Date(2026, 10, 25, 15, 0, 0, 0, loc),
			wantYear:       0,
			wantStartMonth: 0,
			wantShould:     false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			year, startMonth, should := ShouldPollAnnouncement(tc.ts)
			if year != tc.wantYear || startMonth != tc.wantStartMonth || should != tc.wantShould {
				t.Fatalf("got (%d, %d, %v), want (%d, %d, %v)",
					year, startMonth, should, tc.wantYear, tc.wantStartMonth, tc.wantShould)
			}
		})
	}
}
