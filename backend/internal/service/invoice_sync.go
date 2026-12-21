package service

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/safe"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const DefaultMOFFeedURL = "https://invoice.etax.nat.gov.tw/invoice.xml"

var (
	rocPeriodPattern      = regexp.MustCompile(`(\d{2,3})\s*年\s*(\d{1,2})\s*[~～\-－—、,]\s*(\d{1,2})\s*月`)
	htmlTagPattern        = regexp.MustCompile(`<[^>]+>`)
	specialPrizePattern   = regexp.MustCompile(`特別獎\s*[:：]\s*(\d{8})`)
	grandPrizePattern     = regexp.MustCompile(`特獎\s*[:：]\s*(\d{8})`)
	firstPrizeLinePattern = regexp.MustCompile(`頭獎\s*[:：]\s*([0-9\s,、;/]+)`)
	eightDigitsPattern    = regexp.MustCompile(`\d{8}`)
)

type InvoiceDrawStore interface {
	Upsert(ctx context.Context, draw *model.InvoiceDraw) error
	FindByPeriod(ctx context.Context, year, startMonth int) (*model.InvoiceDraw, error)
}

type InvoiceDrawSyncer struct {
	store      InvoiceDrawStore
	feedURL    string
	httpClient *http.Client
}

func NewInvoiceDrawSyncer(store InvoiceDrawStore, feedURL string) *InvoiceDrawSyncer {
	resolvedURL := strings.TrimSpace(feedURL)
	if resolvedURL == "" {
		resolvedURL = DefaultMOFFeedURL
	}
	return &InvoiceDrawSyncer{
		store:      store,
		feedURL:    resolvedURL,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

type mofRSSFeed struct {
	XMLName xml.Name      `xml:"rss"`
	Channel mofRSSChannel `xml:"channel"`
}

type mofRSSChannel struct {
	Items []mofRSSItem `xml:"item"`
}

type mofRSSItem struct {
	Title       string `xml:"title"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
}

func ParseMOFFeedXML(xmlBytes []byte) ([]model.InvoiceDraw, error) {
	var feed mofRSSFeed
	if err := xml.Unmarshal(xmlBytes, &feed); err != nil {
		return nil, fmt.Errorf("parse mof rss xml: %w", err)
	}

	draws := make([]model.InvoiceDraw, 0, len(feed.Channel.Items))
	for _, item := range feed.Channel.Items {
		year, startMonth, ok := parseROCPeriod(item.Title)
		if !ok {
			continue
		}

		specialPrize, grandPrize, firstPrizes := parsePrizeNumbers(item.Description)
		if specialPrize == "" && grandPrize == "" && len(firstPrizes) == 0 {
			continue
		}

		firstPrizesJSON, err := json.Marshal(firstPrizes)
		if err != nil {
			return nil, fmt.Errorf("marshal first prizes: %w", err)
		}

		draws = append(draws, model.InvoiceDraw{
			Year:         year,
			StartMonth:   int16(startMonth),
			SpecialPrize: specialPrize,
			GrandPrize:   grandPrize,
			FirstPrizes:  datatypes.JSON(firstPrizesJSON),
			PublishedAt:  parsePubDate(item.PubDate),
		})
	}

	return draws, nil
}

func (s *InvoiceDrawSyncer) Sync(ctx context.Context) (int, error) {
	if s.store == nil {
		return 0, errors.New("invoice draw store is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.feedURL, nil)
	if err != nil {
		return 0, fmt.Errorf("build mof feed request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("fetch mof feed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("mof feed returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, fmt.Errorf("read mof feed: %w", err)
	}

	draws, err := ParseMOFFeedXML(body)
	if err != nil {
		return 0, err
	}

	synced := 0
	for i := range draws {
		if err := s.store.Upsert(ctx, &draws[i]); err != nil {
			return synced, fmt.Errorf("upsert invoice draw %d-%02d: %w", draws[i].Year, draws[i].StartMonth, err)
		}
		synced++
	}

	return synced, nil
}

func ShouldPollAnnouncement(nowTaipei time.Time) (year int, startMonth int, should bool) {
	t := nowTaipei.In(taipeiLocation())
	month := int(t.Month())
	minuteOfDay := t.Hour()*60 + t.Minute()

	if t.Day() == 25 && month%2 == 1 && minuteOfDay >= 13*60+30 && minuteOfDay <= 18*60 {
		if month == 1 {
			return t.Year() - 1, 11, true
		}
		return t.Year(), month - 2, true
	}

	if t.Hour() == 14 && t.Minute() < 30 {
		return 0, 0, true
	}

	return 0, 0, false
}

func (s *InvoiceDrawSyncer) RunScheduledSync(ctx context.Context) {
	s.syncAndLog(ctx, "initial")

	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()

	loc := taipeiLocation()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.pollAnnouncement(ctx, time.Now().In(loc))
		}
	}
}

// pollAnnouncement syncs around the draw announcement, unless that period is already stored.
func (s *InvoiceDrawSyncer) pollAnnouncement(ctx context.Context, now time.Time) {
	// Contain a panic to this run so the schedule keeps going.
	defer safe.Recover("invoice draw poll")

	year, startMonth, should := ShouldPollAnnouncement(now)
	if !should {
		return
	}
	if year > 0 && startMonth > 0 {
		existing, err := s.store.FindByPeriod(ctx, year, startMonth)
		if err == nil && existing != nil {
			return
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Warn("check existing invoice draw failed", "year", year, "start_month", startMonth, "error", err)
		}
	}
	s.syncAndLog(ctx, "scheduled")
}

// syncAndLog runs one sync. A failure or panic is logged and never ends the schedule.
func (s *InvoiceDrawSyncer) syncAndLog(ctx context.Context, trigger string) {
	defer safe.Recover("invoice draw sync")

	count, err := s.Sync(ctx)
	if err != nil {
		slog.Warn("invoice draw sync failed", "trigger", trigger, "error", err)
		return
	}
	slog.Info("invoice draw sync completed", "trigger", trigger, "count", count)
}

func parseROCPeriod(title string) (int, int, bool) {
	m := rocPeriodPattern.FindStringSubmatch(strings.TrimSpace(title))
	if len(m) != 4 {
		return 0, 0, false
	}

	rocYear, err1 := strconv.Atoi(m[1])
	startMonth, err2 := strconv.Atoi(m[2])
	endMonth, err3 := strconv.Atoi(m[3])
	if err1 != nil || err2 != nil || err3 != nil || rocYear <= 0 {
		return 0, 0, false
	}

	switch startMonth {
	case 1, 3, 5, 7, 9, 11:
	default:
		return 0, 0, false
	}
	if endMonth != startMonth+1 {
		return 0, 0, false
	}

	return rocYear + 1911, startMonth, true
}

func parsePrizeNumbers(description string) (string, string, []string) {
	cleaned := htmlTagPattern.ReplaceAllString(description, "\n")
	cleaned = html.UnescapeString(cleaned)

	var specialPrize string
	if m := specialPrizePattern.FindStringSubmatch(cleaned); len(m) == 2 {
		specialPrize = m[1]
	}

	var grandPrize string
	if m := grandPrizePattern.FindStringSubmatch(cleaned); len(m) == 2 {
		grandPrize = m[1]
	}

	firstPrizes := make([]string, 0, 3)
	if m := firstPrizeLinePattern.FindStringSubmatch(cleaned); len(m) == 2 {
		firstPrizes = append(firstPrizes, eightDigitsPattern.FindAllString(m[1], -1)...)
	}

	return specialPrize, grandPrize, firstPrizes
}

func parsePubDate(raw string) *time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	layouts := []string{
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		time.RFC3339,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"2 Jan 2006 15:04:05 -0700",
		"02 Jan 2006 15:04:05 -0700",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			utc := parsed.UTC()
			return &utc
		}
	}
	return nil
}

func taipeiLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		return time.FixedZone("Asia/Taipei", 8*3600)
	}
	return loc
}
