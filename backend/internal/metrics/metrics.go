package metrics

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const contentTypePrometheus = "text/plain; version=0.0.4; charset=utf-8"

var httpDurationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

var labelValueEscaper = strings.NewReplacer(
	`\`, `\\`,
	`"`, `\"`,
	"\n", `\n`,
)

type httpRequestKey struct {
	method string
	route  string
	status string
}

type botEventKey struct {
	eventType string
	status    string
}

const dbStatsCacheTTL = 30 * time.Second

type httpRouteKey struct {
	method string
	route  string
}

type routeHistogram struct {
	buckets []uint64
	count   uint64
	sum     float64
}

// Registry stores in-memory application metrics in a thread-safe manner.
type Registry struct {
	mu                  sync.RWMutex
	httpRequests        map[httpRequestKey]uint64
	httpDurationBuckets []uint64
	httpDurationCount   uint64
	httpDurationSum     float64
	httpRouteDurations  map[httpRouteKey]*routeHistogram
	botEvents           map[botEventKey]uint64

	redisHits   atomic.Uint64
	redisMisses atomic.Uint64
	redisErrors atomic.Uint64
	redisOther  map[string]uint64

	dbStatsMu       sync.Mutex
	dbStatsCachedAt time.Time
	cachedUsers     int64
	cachedHasUsers  bool
	cachedActive30d int64
	cachedHasActive bool
}

// NewRegistry creates an isolated metrics registry.
func NewRegistry() *Registry {
	return &Registry{
		httpRequests:        make(map[httpRequestKey]uint64),
		httpDurationBuckets: make([]uint64, len(httpDurationBuckets)),
		httpRouteDurations:  make(map[httpRouteKey]*routeHistogram),
		botEvents:           make(map[botEventKey]uint64),
		redisOther:          make(map[string]uint64),
	}
}

var defaultRegistry = NewRegistry()

// ObserveHTTPRequest records an HTTP request count and duration observation.
func ObserveHTTPRequest(method, route string, status int, duration time.Duration) {
	defaultRegistry.ObserveHTTPRequest(method, route, status, duration)
}

// IncBotEvent increments the LINE bot event counter for the given event type and status.
func IncBotEvent(eventType, status string) {
	defaultRegistry.IncBotEvent(eventType, status)
}

// IncRedisCache increments the Redis cache operation counter for the given result ("hit", "miss", "error").
func IncRedisCache(result string) {
	defaultRegistry.IncRedisCache(result)
}

// Handler returns a Gin handler that serves Prometheus text exposition format metrics.
func Handler(db *gorm.DB, token string) gin.HandlerFunc {
	return defaultRegistry.Handler(db, token)
}

// knownHTTPMethods are the only methods kept as label values. Any other method is folded
// into "OTHER" so that unauthenticated clients cannot grow the metric maps without bound.
var knownHTTPMethods = map[string]bool{
	http.MethodGet:     true,
	http.MethodHead:    true,
	http.MethodPost:    true,
	http.MethodPut:     true,
	http.MethodPatch:   true,
	http.MethodDelete:  true,
	http.MethodOptions: true,
	http.MethodConnect: true,
	http.MethodTrace:   true,
}

// normalizeHTTPMethod maps a raw request method to a bounded set of label values.
func normalizeHTTPMethod(method string) string {
	if knownHTTPMethods[method] {
		return method
	}
	return "OTHER"
}

// ObserveHTTPRequest records an HTTP request count and duration observation on the registry.
func (r *Registry) ObserveHTTPRequest(method, route string, status int, duration time.Duration) {
	secs := duration.Seconds()
	if secs < 0 {
		secs = 0
	}
	method = normalizeHTTPMethod(method)
	key := httpRequestKey{
		method: method,
		route:  route,
		status: strconv.Itoa(status),
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.httpRequests[key]++
	r.httpDurationCount++
	r.httpDurationSum += secs
	for i, bound := range httpDurationBuckets {
		if secs <= bound {
			r.httpDurationBuckets[i]++
		}
	}

	rkey := httpRouteKey{method: method, route: route}
	rh, ok := r.httpRouteDurations[rkey]
	if !ok {
		rh = &routeHistogram{buckets: make([]uint64, len(httpDurationBuckets))}
		r.httpRouteDurations[rkey] = rh
	}
	rh.count++
	rh.sum += secs
	for i, bound := range httpDurationBuckets {
		if secs <= bound {
			rh.buckets[i]++
		}
	}
}

// IncBotEvent increments the LINE bot event counter on the registry.
func (r *Registry) IncBotEvent(eventType, status string) {
	key := botEventKey{
		eventType: eventType,
		status:    status,
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.botEvents[key]++
}

// IncRedisCache increments the Redis cache operation counter on the registry.
func (r *Registry) IncRedisCache(result string) {
	switch result {
	case "hit":
		r.redisHits.Add(1)
	case "miss":
		r.redisMisses.Add(1)
	case "error":
		r.redisErrors.Add(1)
	default:
		r.mu.Lock()
		r.redisOther[result]++
		r.mu.Unlock()
	}
}

// Handler returns a Gin handler that exports metrics in Prometheus 0.0.4 text format.
func (r *Registry) Handler(db *gorm.DB, token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token != "" && !validBearerToken(c.GetHeader("Authorization"), token) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		var usersTotal, activeUsers30d int64
		var hasUsersTotal, hasActiveUsers30d bool
		if db != nil {
			hasUsersTotal, usersTotal, hasActiveUsers30d, activeUsers30d = r.getDBStats(c.Request.Context(), db)
		}

		body := r.render(hasUsersTotal, usersTotal, hasActiveUsers30d, activeUsers30d)
		c.Data(http.StatusOK, contentTypePrometheus, []byte(body))
	}
}

func validBearerToken(authHeader, expected string) bool {
	const prefix = "Bearer "
	if !strings.HasPrefix(authHeader, prefix) {
		return false
	}
	provided := strings.TrimPrefix(authHeader, prefix)
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func (r *Registry) getDBStats(parentCtx context.Context, db *gorm.DB) (bool, int64, bool, int64) {
	r.dbStatsMu.Lock()
	defer r.dbStatsMu.Unlock()

	if !r.dbStatsCachedAt.IsZero() && time.Since(r.dbStatsCachedAt) < dbStatsCacheTTL {
		return r.cachedHasUsers, r.cachedUsers, r.cachedHasActive, r.cachedActive30d
	}

	ctx, cancel := context.WithTimeout(parentCtx, time.Second)
	defer cancel()

	var usersTotal, activeUsers30d int64
	var hasUsers, hasActive bool
	if err := db.WithContext(ctx).Raw("SELECT COUNT(*) FROM users").Scan(&usersTotal).Error; err == nil {
		hasUsers = true
	}
	if err := db.WithContext(ctx).Raw("SELECT COUNT(DISTINCT user_id) FROM transactions WHERE created_at >= NOW() - INTERVAL '30 days'").Scan(&activeUsers30d).Error; err == nil {
		hasActive = true
	}

	r.dbStatsCachedAt = time.Now()
	r.cachedHasUsers = hasUsers
	r.cachedUsers = usersTotal
	r.cachedHasActive = hasActive
	r.cachedActive30d = activeUsers30d
	return hasUsers, usersTotal, hasActive, activeUsers30d
}

type httpRouteEntry struct {
	key     httpRouteKey
	buckets []uint64
	count   uint64
	sum     float64
}

type httpRequestEntry struct {
	key   httpRequestKey
	value uint64
}

type botEventEntry struct {
	key   botEventKey
	value uint64
}

func (r *Registry) render(hasUsersTotal bool, usersTotal int64, hasActiveUsers30d bool, activeUsers30d int64) string {
	r.mu.RLock()
	httpEntries := make([]httpRequestEntry, 0, len(r.httpRequests))
	for k, v := range r.httpRequests {
		httpEntries = append(httpEntries, httpRequestEntry{key: k, value: v})
	}
	bucketCounts := make([]uint64, len(r.httpDurationBuckets))
	copy(bucketCounts, r.httpDurationBuckets)
	durationCount := r.httpDurationCount
	durationSum := r.httpDurationSum

	routeEntries := make([]httpRouteEntry, 0, len(r.httpRouteDurations))
	for k, rh := range r.httpRouteDurations {
		bc := make([]uint64, len(rh.buckets))
		copy(bc, rh.buckets)
		routeEntries = append(routeEntries, httpRouteEntry{
			key:     k,
			buckets: bc,
			count:   rh.count,
			sum:     rh.sum,
		})
	}

	botEntries := make([]botEventEntry, 0, len(r.botEvents))
	for k, v := range r.botEvents {
		botEntries = append(botEntries, botEventEntry{key: k, value: v})
	}

	redisOps := map[string]uint64{
		"hit":   r.redisHits.Load(),
		"miss":  r.redisMisses.Load(),
		"error": r.redisErrors.Load(),
	}
	for k, v := range r.redisOther {
		redisOps[k] = v
	}
	r.mu.RUnlock()

	sort.Slice(httpEntries, func(i, j int) bool {
		if httpEntries[i].key.method != httpEntries[j].key.method {
			return httpEntries[i].key.method < httpEntries[j].key.method
		}
		if httpEntries[i].key.route != httpEntries[j].key.route {
			return httpEntries[i].key.route < httpEntries[j].key.route
		}
		return httpEntries[i].key.status < httpEntries[j].key.status
	})

	sort.Slice(routeEntries, func(i, j int) bool {
		if routeEntries[i].key.method != routeEntries[j].key.method {
			return routeEntries[i].key.method < routeEntries[j].key.method
		}
		return routeEntries[i].key.route < routeEntries[j].key.route
	})

	sort.Slice(botEntries, func(i, j int) bool {
		if botEntries[i].key.eventType != botEntries[j].key.eventType {
			return botEntries[i].key.eventType < botEntries[j].key.eventType
		}
		return botEntries[i].key.status < botEntries[j].key.status
	})

	redisKeys := make([]string, 0, len(redisOps))
	for k := range redisOps {
		redisKeys = append(redisKeys, k)
	}
	sort.Strings(redisKeys)

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	goroutines := runtime.NumGoroutine()

	var b strings.Builder

	b.WriteString("# HELP lmm_http_requests_total Total number of HTTP requests processed.\n")
	b.WriteString("# TYPE lmm_http_requests_total counter\n")
	for _, entry := range httpEntries {
		labels := formatLabels(map[string]string{
			"method": entry.key.method,
			"route":  entry.key.route,
			"status": entry.key.status,
		})
		fmt.Fprintf(&b, "lmm_http_requests_total%s %d\n", labels, entry.value)
	}

	b.WriteString("# HELP lmm_http_request_duration_seconds HTTP request duration in seconds.\n")
	b.WriteString("# TYPE lmm_http_request_duration_seconds histogram\n")
	for i, bound := range httpDurationBuckets {
		labels := formatLabels(map[string]string{
			"le": strconv.FormatFloat(bound, 'g', -1, 64),
		})
		fmt.Fprintf(&b, "lmm_http_request_duration_seconds_bucket%s %d\n", labels, bucketCounts[i])
	}
	fmt.Fprintf(&b, "lmm_http_request_duration_seconds_bucket%s %d\n", formatLabels(map[string]string{"le": "+Inf"}), durationCount)
	fmt.Fprintf(&b, "lmm_http_request_duration_seconds_sum %s\n", strconv.FormatFloat(durationSum, 'g', -1, 64))
	fmt.Fprintf(&b, "lmm_http_request_duration_seconds_count %d\n", durationCount)

	b.WriteString("# HELP lmm_http_route_duration_seconds HTTP request duration in seconds by method and route.\n")
	b.WriteString("# TYPE lmm_http_route_duration_seconds histogram\n")
	for _, entry := range routeEntries {
		for i, bound := range httpDurationBuckets {
			labels := formatLabels(map[string]string{
				"method": entry.key.method,
				"route":  entry.key.route,
				"le":     strconv.FormatFloat(bound, 'g', -1, 64),
			})
			fmt.Fprintf(&b, "lmm_http_route_duration_seconds_bucket%s %d\n", labels, entry.buckets[i])
		}
		infLabels := formatLabels(map[string]string{
			"method": entry.key.method,
			"route":  entry.key.route,
			"le":     "+Inf",
		})
		fmt.Fprintf(&b, "lmm_http_route_duration_seconds_bucket%s %d\n", infLabels, entry.count)
		baseLabels := formatLabels(map[string]string{
			"method": entry.key.method,
			"route":  entry.key.route,
		})
		fmt.Fprintf(&b, "lmm_http_route_duration_seconds_sum%s %s\n", baseLabels, strconv.FormatFloat(entry.sum, 'g', -1, 64))
		fmt.Fprintf(&b, "lmm_http_route_duration_seconds_count%s %d\n", baseLabels, entry.count)
	}

	b.WriteString("# HELP lmm_bot_events_total Total number of LINE Bot events processed.\n")
	b.WriteString("# TYPE lmm_bot_events_total counter\n")
	for _, entry := range botEntries {
		labels := formatLabels(map[string]string{
			"event_type": entry.key.eventType,
			"status":     entry.key.status,
		})
		fmt.Fprintf(&b, "lmm_bot_events_total%s %d\n", labels, entry.value)
	}

	b.WriteString("# HELP lmm_redis_cache_ops_total Total number of Redis cache lookup operations.\n")
	b.WriteString("# TYPE lmm_redis_cache_ops_total counter\n")
	for _, k := range redisKeys {
		labels := formatLabels(map[string]string{"result": k})
		fmt.Fprintf(&b, "lmm_redis_cache_ops_total%s %d\n", labels, redisOps[k])
	}

	hits := redisOps["hit"]
	misses := redisOps["miss"]
	if hits+misses > 0 {
		ratio := float64(hits) / float64(hits+misses)
		b.WriteString("# HELP lmm_redis_cache_hit_ratio Ratio of Redis cache hits to total lookups.\n")
		b.WriteString("# TYPE lmm_redis_cache_hit_ratio gauge\n")
		fmt.Fprintf(&b, "lmm_redis_cache_hit_ratio %s\n", strconv.FormatFloat(ratio, 'g', -1, 64))
	}

	if hasUsersTotal {
		b.WriteString("# HELP lmm_users_total Total number of registered users.\n")
		b.WriteString("# TYPE lmm_users_total gauge\n")
		fmt.Fprintf(&b, "lmm_users_total %d\n", usersTotal)
	}

	if hasActiveUsers30d {
		b.WriteString("# HELP lmm_active_users_30d Number of distinct users with transactions in the last 30 days.\n")
		b.WriteString("# TYPE lmm_active_users_30d gauge\n")
		fmt.Fprintf(&b, "lmm_active_users_30d %d\n", activeUsers30d)
	}

	b.WriteString("# HELP go_goroutines Number of goroutines that currently exist.\n")
	b.WriteString("# TYPE go_goroutines gauge\n")
	fmt.Fprintf(&b, "go_goroutines %d\n", goroutines)

	b.WriteString("# HELP go_memstats_alloc_bytes Number of bytes allocated and still in use.\n")
	b.WriteString("# TYPE go_memstats_alloc_bytes gauge\n")
	fmt.Fprintf(&b, "go_memstats_alloc_bytes %d\n", mem.Alloc)

	return b.String()
}

func formatLabels(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(k)
		b.WriteString(`="`)
		b.WriteString(labelValueEscaper.Replace(labels[k]))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String()
}
