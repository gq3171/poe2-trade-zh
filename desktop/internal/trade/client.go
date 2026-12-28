package trade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"poe2-price-checker/internal/meta"
)

const (
	DefaultBaseURL       = "https://www.pathofexile.com"
	DefaultUserAgent     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 PoE2PriceChecker/1.0"
	DefaultFgSpacing     = 1200 * time.Millisecond
	DefaultBgSpacing     = 3500 * time.Millisecond
	DefaultFgYieldWindow = 30 * time.Second
	DefaultMaxRetryAfter = 6 * time.Second
)

// ErrBackgroundYielded is returned when a background Trade2 scan yields to foreground activity.
var ErrBackgroundYielded = errors.New("background trade scan yielded to foreground price check")

type bgContextKey struct{}

// WithBackground marks a context as belonging to a background scan (e.g. market experience refresh)
// so the Trade2 client enforces slower pacing and yields immediately to foreground requests.
func WithBackground(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, bgContextKey{}, true)
}

// IsBackground reports whether ctx was tagged by WithBackground.
func IsBackground(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(bgContextKey{}).(bool)
	return v
}

// BridgeFunc executes a trade2 API call inside the authenticated WebView2 session
// (sharing Chromium's TLS fingerprint, User-Agent, and HttpOnly cf_clearance/POESESSID cookies).
type BridgeFunc func(ctx context.Context, method, pathWithQuery string, body []byte) (status int, contentType string, respBody []byte, err error)

// BridgeWithHeadersFunc is like BridgeFunc but also forwards rate-limit headers
// (Retry-After, X-Rate-Limit-Ip, X-Rate-Limit-Ip-State) from the browser/WebView2 session.
type BridgeWithHeadersFunc func(ctx context.Context, method, pathWithQuery string, body []byte) (status int, contentType string, respBody []byte, headers http.Header, err error)

// Response represents a normalized trade2 API response.
type Response struct {
	Status             int
	ContentType        string
	Body               []byte
	CloudflareRequired bool
}

// Client handles PoE2 trade2 API requests with shared pacing, 429 Retry-After backoff,
// foreground-over-background priority, and optional WebView2/extension bridge fallback.
type Client struct {
	lastVia   string
	lastRoute RouteRecord
	logf      func(format string, args ...any)

	BaseURL    string
	UserAgent  string
	HTTPClient *http.Client

	// Configurable rate-limit and pacing knobs (defaults set in NewClient).
	MinForegroundSpacing  time.Duration
	MinBackgroundSpacing  time.Duration
	ForegroundYieldWindow time.Duration
	MaxRetryAfterWait     time.Duration

	mu               sync.Mutex
	extBridge        BridgeFunc
	extBridgeHdr     BridgeWithHeadersFunc
	extConnected     func() bool
	bridge           BridgeFunc
	bridgeHdr        BridgeWithHeadersFunc
	sessionOK        bool
	blockedUntil     time.Time
	lastForegroundAt time.Time
	foregroundActive atomic.Int32

	paceMu       sync.Mutex
	lastSearchAt time.Time
}

// NewClient constructs a Client targeting the official international PoE2 trade2 API.
func NewClient() *Client {
	return &Client{
		BaseURL:   DefaultBaseURL,
		UserAgent: DefaultUserAgent,
		HTTPClient: &http.Client{
			Timeout:   15 * time.Second,
			Transport: meta.NewSystemProxyTransport(8 * time.Second),
		},
		MinForegroundSpacing:  DefaultFgSpacing,
		MinBackgroundSpacing:  DefaultBgSpacing,
		ForegroundYieldWindow: DefaultFgYieldWindow,
		MaxRetryAfterWait:     DefaultMaxRetryAfter,
	}
}

// BeginForeground marks a foreground user price check or AI Agent run as active.
// Callers MUST invoke the returned release function (typically via defer).
func (c *Client) BeginForeground() func() {
	c.foregroundActive.Add(1)
	c.touchForeground()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.touchForeground()
			c.foregroundActive.Add(-1)
		})
	}
}

func (c *Client) touchForeground() {
	c.mu.Lock()
	c.lastForegroundAt = time.Now()
	c.mu.Unlock()
}

// IsForegroundBusy reports whether a foreground price check/Agent run is currently active
// or completed within ForegroundYieldWindow (default 30s).
func (c *Client) IsForegroundBusy() bool {
	if c.foregroundActive.Load() > 0 {
		return true
	}
	win := c.ForegroundYieldWindow
	if win <= 0 {
		win = DefaultFgYieldWindow
	}
	c.mu.Lock()
	last := c.lastForegroundAt
	c.mu.Unlock()
	return !last.IsZero() && time.Since(last) < win
}

// SetExtensionBridge registers the local browser-extension WebSocket fetch bridge (highest priority).
func (c *Client) SetExtensionBridge(fn BridgeFunc, connected func() bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.extBridge = fn
	c.extConnected = connected
}

// SetBridge registers (or clears, if nil) the WebView2 fetch bridge.
func (c *Client) SetBridge(fn BridgeFunc) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bridge = fn
	c.bridgeHdr = nil
	if fn == nil {
		c.sessionOK = false
	}
}

// SetBridgeWithHeaders attaches a WebView2 bridge that forwards rate-limit headers.
func (c *Client) SetBridgeWithHeaders(fn BridgeWithHeadersFunc) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bridgeHdr = fn
	if fn == nil {
		c.bridge = nil
		c.sessionOK = false
		return
	}
	c.bridge = func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		st, ct, b, _, err := fn(ctx, method, pathWithQuery, body)
		return st, ct, b, err
	}
}

// SetExtensionBridgeWithHeaders attaches a browser extension bridge that forwards rate-limit headers.
func (c *Client) SetExtensionBridgeWithHeaders(fn BridgeWithHeadersFunc, connected func() bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.extBridgeHdr = fn
	c.extConnected = connected
	if fn == nil {
		c.extBridge = nil
		return
	}
	c.extBridge = func(ctx context.Context, method, pathWithQuery string, body []byte) (int, string, []byte, error) {
		st, ct, b, _, err := fn(ctx, method, pathWithQuery, body)
		return st, ct, b, err
	}
}

// HasBridge reports whether a WebView2 fetch bridge is currently registered.
// This is true as soon as the built-in verify WebView2 can execute fetch(); it
// does not mean Cloudflare clearance is valid. See SessionOK.
func (c *Client) HasBridge() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bridge != nil
}

// MarkSessionOK records whether the built-in WebView2 profile recently completed
// a non-challenge Trade2 call. Opening the verify window or finishing a
// NavigationCompleted callback is not enough: a Cloudflare interstitial also
// completes navigation and still returns HTTP 403 for /api/trade2/*.
func (c *Client) MarkSessionOK(ok bool) {
	c.mu.Lock()
	c.sessionOK = ok
	c.mu.Unlock()
}

// SessionOK reports that the WebView2 bridge is registered and the saved
// cf_clearance / POESESSID profile is actually usable (last webview/probe
// response was not a Cloudflare challenge).
func (c *Client) SessionOK() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bridge != nil && c.sessionOK
}

// LastVia returns the transport channel used by the most recent request.
func (c *Client) LastVia() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastVia == "" {
		return "direct"
	}
	return c.lastVia
}

// LastRoute returns the hop trail of the most recent Trade2 call.
func (c *Client) LastRoute() RouteRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastRoute
}

// SetLogger records every Trade2 hop (success and failure) without cookies or tokens.
func (c *Client) SetLogger(fn func(format string, args ...any)) {
	c.mu.Lock()
	c.logf = fn
	c.mu.Unlock()
}

func (c *Client) finishRoute(ctx context.Context, rec RouteRecord) {
	if rec.Src == "" {
		rec.Src = RouteSrc(ctx)
	}
	if rec.Via == "" {
		rec.Via = "direct"
	}
	if rec.Hops != nil {
		rec.Hops = append([]Hop(nil), rec.Hops...)
	}
	c.mu.Lock()
	c.lastVia = rec.Via
	c.lastRoute = rec
	logf := c.logf
	c.mu.Unlock()
	if logf != nil {
		logf("%s", FormatRouteLog(rec))
	}
}

func (c *Client) Mode() string {
	c.mu.Lock()
	ext := c.extBridge
	extConn := c.extConnected
	wv := c.bridge
	c.mu.Unlock()
	if ext != nil && (extConn == nil || extConn()) {
		return "extension"
	}
	if wv != nil {
		return "webview"
	}
	return "direct"
}

// Do executes a GET or POST request against /api/trade2/*.
// Foreground requests enforce MinForegroundSpacing on /search and retry once after HTTP 429
// using Retry-After / X-Rate-Limit-Ip-State backoff (capped at MaxRetryAfterWait).
// Background requests enforce MinBackgroundSpacing and yield immediately when foreground is busy.
func (c *Client) Do(ctx context.Context, method, pathWithQuery string, body []byte) (*Response, error) {
	if !strings.HasPrefix(pathWithQuery, "/api/trade2/") {
		return nil, errors.New("only /api/trade2/ endpoints are allowed")
	}
	if method != http.MethodGet && method != http.MethodPost {
		return nil, fmt.Errorf("unsupported method: %s", method)
	}

	bg := IsBackground(ctx)
	if bg {
		if c.IsForegroundBusy() {
			return nil, ErrBackgroundYielded
		}
	} else {
		c.touchForeground()
	}

	maxAttempts := 2
	if bg {
		maxAttempts = 1
	}

	var resp *Response
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if bg && c.IsForegroundBusy() {
			return nil, ErrBackgroundYielded
		}
		if err := c.waitRateLimit(ctx); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			return &Response{
				Status:      http.StatusTooManyRequests,
				ContentType: "application/json; charset=utf-8",
				Body:        mustJSONError("查詢太頻繁，請稍候幾秒再試（HTTP 429）", false),
			}, nil
		}
		if strings.Contains(pathWithQuery, "/api/trade2/search/") {
			if err := c.paceSearch(ctx, bg); err != nil {
				return nil, err
			}
		}

		var err error
		var retryWait time.Duration
		resp, retryWait, err = c.doOnce(ctx, method, pathWithQuery, body)
		if err != nil {
			return nil, err
		}
		if resp == nil || resp.Status != http.StatusTooManyRequests || attempt+1 >= maxAttempts {
			return resp, nil
		}

		// Automatic single backoff + retry on HTTP 429 for foreground calls.
		// v2.8.2: only retry when the required cooldown is short (<= 6s); a longer
		// penalty is surfaced immediately instead of retrying too early.
		wait := retryWait
		if wait <= 0 {
			wait = parse429BodyWait(resp.Body)
		}
		if wait <= 0 {
			wait = 2 * time.Second
		}
		capWait := c.MaxRetryAfterWait
		if capWait <= 0 {
			capWait = DefaultMaxRetryAfter
		}
		if wait > capWait {
			return resp, nil
		}
		c.setBlockedUntil(time.Now().Add(wait))
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return resp, nil
}

func (c *Client) paceSearch(ctx context.Context, bg bool) error {
	spacing := c.MinForegroundSpacing
	if spacing <= 0 {
		spacing = DefaultFgSpacing
	}
	if bg {
		spacing = c.MinBackgroundSpacing
		if spacing <= 0 {
			spacing = DefaultBgSpacing
		}
	}

	c.paceMu.Lock()
	defer c.paceMu.Unlock()

	if bg && c.IsForegroundBusy() {
		return ErrBackgroundYielded
	}
	if !c.lastSearchAt.IsZero() {
		if wait := spacing - time.Since(c.lastSearchAt); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	if bg && c.IsForegroundBusy() {
		return ErrBackgroundYielded
	}
	c.lastSearchAt = time.Now()
	return nil
}

func (c *Client) doOnce(ctx context.Context, method, pathWithQuery string, body []byte) (*Response, time.Duration, error) {
	c.mu.Lock()
	extBridge := c.extBridge
	extBridgeHdr := c.extBridgeHdr
	extConn := c.extConnected
	bridge := c.bridge
	bridgeHdr := c.bridgeHdr
	c.mu.Unlock()

	var hops []Hop
	done := func(via string, resp *Response, wait time.Duration, err error) (*Response, time.Duration, error) {
		rec := RouteRecord{
			Method: method,
			Path:   pathWithQuery,
			Via:    via,
			Hops:   hops,
		}
		if err != nil {
			rec.Err = err.Error()
		}
		if resp != nil {
			rec.Status = resp.Status
			rec.Cloudflare = resp.CloudflareRequired
		}
		c.finishRoute(ctx, rec)
		return resp, wait, err
	}

	// Priority 1: Browser Extension WebSocket Bridge (zero-login, shares Edge/Chrome session)
	extRegistered := extBridgeHdr != nil || extBridge != nil
	extConnected := extRegistered && (extConn == nil || extConn())
	if !extConnected {
		hops = append(hops, Hop{Via: "bridge", Connected: "false"})
	} else {
		var (
			status   int
			ct       string
			respBody []byte
			hdr      http.Header
			err      error
		)
		if extBridgeHdr != nil {
			status, ct, respBody, hdr, err = extBridgeHdr(ctx, method, pathWithQuery, body)
		} else {
			status, ct, respBody, err = extBridge(ctx, method, pathWithQuery, body)
		}
		if err == nil && status > 0 {
			if hdr == nil {
				hdr = http.Header{}
			}
			// A Cloudflare challenge from the extension must not end the request.
			// The built-in verify window is a separate WebView2 profile, and it was
			// never consulted while the extension stayed connected and returned 403.
			cf := isCloudflareChallenge(status, ct, respBody, hdr.Get("cf-mitigated"))
			if !cf {
				hops = append(hops, Hop{Via: "bridge", Connected: "true", Status: status})
				retryWait := c.updateRateLimit(status, hdr, respBody)
				return done("bridge", c.normalizeResponse(status, ct, respBody, hdr.Get("cf-mitigated")), retryWait, nil)
			}
			hops = append(hops, Hop{Via: "bridge", Connected: "true", Status: status, Cloudflare: true})
		} else {
			hop := Hop{Via: "bridge", Connected: "true"}
			if err != nil {
				hop.Err = err.Error()
			} else {
				hop.Skipped = "empty"
			}
			if status > 0 {
				hop.Status = status
			}
			hops = append(hops, hop)
		}
	}

	// Priority 2: Built-in WebView2 Auth Window Bridge
	if bridgeHdr != nil || bridge != nil {
		var (
			status   int
			ct       string
			respBody []byte
			hdr      http.Header
			err      error
		)
		if bridgeHdr != nil {
			status, ct, respBody, hdr, err = bridgeHdr(ctx, method, pathWithQuery, body)
		} else {
			status, ct, respBody, err = bridge(ctx, method, pathWithQuery, body)
		}
		if err == nil && status > 0 {
			if hdr == nil {
				hdr = http.Header{}
			}
			retryWait := c.updateRateLimit(status, hdr, respBody)
			resp := c.normalizeResponse(status, ct, respBody, hdr.Get("cf-mitigated"))
			cf := resp != nil && resp.CloudflareRequired
			hops = append(hops, Hop{Via: "webview", Status: status, Cloudflare: cf})
			c.MarkSessionOK(resp != nil && !resp.CloudflareRequired)
			return done("webview", resp, retryWait, nil)
		}
		hop := Hop{Via: "webview"}
		if err != nil {
			hop.Err = err.Error()
		} else {
			hop.Skipped = "empty"
		}
		if status > 0 {
			hop.Status = status
		}
		hops = append(hops, hop)
	} else {
		hops = append(hops, Hop{Via: "webview", Skipped: "unavailable"})
	}

	resp, wait, err := c.doDirectWithBackoff(ctx, method, pathWithQuery, body)
	hop := Hop{Via: "direct"}
	if err != nil {
		hop.Err = err.Error()
	}
	if resp != nil {
		hop.Status = resp.Status
		hop.Cloudflare = resp.CloudflareRequired
	}
	hops = append(hops, hop)
	return done("direct", resp, wait, err)
}

func (c *Client) doDirectWithBackoff(ctx context.Context, method, pathWithQuery string, body []byte) (*Response, time.Duration, error) {
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+pathWithQuery, bodyReader)
	if err != nil {
		return nil, 0, err
	}

	ua := c.UserAgent
	if ua == "" {
		ua = DefaultUserAgent
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", base)
	req.Header.Set("Referer", base+"/trade2/search/poe2")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}

	hc := c.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, 0, err
	}

	backoff := c.updateRateLimit(resp.StatusCode, resp.Header, respBody)
	return c.normalizeResponse(resp.StatusCode, resp.Header.Get("Content-Type"), respBody, resp.Header.Get("cf-mitigated")), backoff, nil
}

func (c *Client) normalizeResponse(status int, contentType string, body []byte, cfMitigated string) *Response {
	cf := isCloudflareChallenge(status, contentType, body, cfMitigated)
	if cf {
		return &Response{
			Status:             http.StatusForbidden,
			ContentType:        "application/json; charset=utf-8",
			Body:               mustJSONError("國際服市集要求通過 Cloudflare 安全驗證，請點擊「開啟市集驗證視窗」完成驗證。", true),
			CloudflareRequired: true,
		}
	}
	if contentType == "" {
		contentType = "application/json; charset=utf-8"
	}
	return &Response{
		Status:      status,
		ContentType: contentType,
		Body:        body,
	}
}

func isCloudflareChallenge(status int, contentType string, body []byte, cfMitigated string) bool {
	if strings.EqualFold(strings.TrimSpace(cfMitigated), "challenge") {
		return true
	}
	if status != http.StatusForbidden && status != http.StatusServiceUnavailable {
		return false
	}
	ct := strings.ToLower(contentType)
	lower := strings.ToLower(string(body))
	if strings.Contains(lower, "just a moment") ||
		strings.Contains(lower, "cf-browser-verification") ||
		strings.Contains(lower, "cloudflare") ||
		strings.Contains(lower, "attention required") {
		return true
	}
	if status == http.StatusForbidden && strings.Contains(ct, "text/html") {
		return true
	}
	return false
}

func (c *Client) setBlockedUntil(until time.Time) {
	c.mu.Lock()
	if until.After(c.blockedUntil) {
		c.blockedUntil = until
	}
	c.mu.Unlock()
}

func (c *Client) waitRateLimit(ctx context.Context) error {
	c.mu.Lock()
	until := c.blockedUntil
	c.mu.Unlock()

	wait := time.Until(until)
	if wait <= 0 {
		return nil
	}
	capWait := c.MaxRetryAfterWait
	if capWait <= 0 {
		capWait = DefaultMaxRetryAfter
	}
	if wait > capWait {
		return errors.New("rate limited")
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

var bodyWaitSecsRE = regexp.MustCompile(`(?i)wait\s+([0-9]+)\s*second`)

func parse429BodyWait(body []byte) time.Duration {
	if len(body) == 0 {
		return 0
	}
	m := bodyWaitSecsRE.FindSubmatch(body)
	if len(m) >= 2 {
		if secs, err := strconv.Atoi(string(m[1])); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return 0
}

// updateRateLimit inspects Retry-After and GGG's X-Rate-Limit-Ip / X-Rate-Limit-Ip-State headers.
func (c *Client) updateRateLimit(status int, h http.Header, body []byte) time.Duration {
	var backoff time.Duration

	if ra := strings.TrimSpace(h.Get("Retry-After")); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
			backoff = time.Duration(secs) * time.Second
		}
	}
	if d := parseRateLimitBackoff(h.Get("X-Rate-Limit-Ip"), h.Get("X-Rate-Limit-Ip-State")); d > backoff {
		backoff = d
	}
	if status == http.StatusTooManyRequests && backoff == 0 {
		if d := parse429BodyWait(body); d > 0 {
			backoff = d
		} else {
			backoff = 2 * time.Second
		}
	}

	if backoff > 0 {
		c.setBlockedUntil(time.Now().Add(backoff))
	}
	return backoff
}

// parseRateLimitBackoff parses GGG's "max:period:timeout,..." and "cur:period:activeTimeout,..." headers.
func parseRateLimitBackoff(limitHeader, stateHeader string) time.Duration {
	if limitHeader == "" || stateHeader == "" {
		return 0
	}
	limits := strings.Split(limitHeader, ",")
	states := strings.Split(stateHeader, ",")
	var backoff time.Duration
	for i := 0; i < len(limits) && i < len(states); i++ {
		lParts := strings.Split(strings.TrimSpace(limits[i]), ":")
		sParts := strings.Split(strings.TrimSpace(states[i]), ":")
		if len(lParts) < 3 || len(sParts) < 3 {
			continue
		}
		maxHits, err1 := strconv.Atoi(lParts[0])
		curHits, err2 := strconv.Atoi(sParts[0])
		activeTimeout, err3 := strconv.Atoi(sParts[2])
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		if activeTimeout > 0 {
			d := time.Duration(activeTimeout) * time.Second
			if d > backoff {
				backoff = d
			}
		} else if maxHits > 0 && curHits >= maxHits {
			// At limit boundary: insert a gentle 1.2s pause to avoid triggering 429 penalty.
			if d := 1200 * time.Millisecond; d > backoff {
				backoff = d
			}
		}
	}
	return backoff
}

func mustJSONError(msg string, cf bool) []byte {
	b, _ := json.Marshal(map[string]any{
		"error":              map[string]string{"message": msg},
		"cloudflareRequired": cf,
	})
	return b
}

// DoDirect bypasses the extension and WebView bridges.
func (c *Client) DoDirect(ctx context.Context, method, pathWithQuery string, body []byte) (*Response, error) {
	resp, _, err := c.doDirectWithBackoff(ctx, method, pathWithQuery, body)
	hop := Hop{Via: "direct"}
	rec := RouteRecord{Method: method, Path: pathWithQuery, Via: "direct"}
	if err != nil {
		hop.Err = err.Error()
		rec.Err = err.Error()
	}
	if resp != nil {
		hop.Status = resp.Status
		hop.Cloudflare = resp.CloudflareRequired
		rec.Status = resp.Status
		rec.Cloudflare = resp.CloudflareRequired
	}
	rec.Hops = []Hop{hop}
	c.finishRoute(ctx, rec)
	return resp, err
}
