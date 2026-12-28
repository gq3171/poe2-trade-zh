package trade

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxRouteErrRunes = 160

// Hop is one attempted Trade2 transport: browser extension, verify WebView2, or direct HTTP.
type Hop struct {
	Via        string // bridge, webview, direct, cache
	Connected  string // "true" / "false" for the extension hop; empty otherwise
	Status     int
	Err        string
	Cloudflare bool
	Skipped    string
}

func (h Hop) String() string {
	var parts []string
	if h.Connected != "" {
		parts = append(parts, "connected="+h.Connected)
	}
	if h.Skipped != "" {
		parts = append(parts, "skipped="+sanitizeRouteToken(h.Skipped))
	}
	if h.Status > 0 {
		parts = append(parts, fmt.Sprintf("status=%d", h.Status))
	}
	if h.Cloudflare {
		parts = append(parts, "cloudflare")
	}
	if h.Err != "" {
		parts = append(parts, "err="+sanitizeRouteErr(h.Err))
	}
	if len(parts) == 0 {
		return h.Via
	}
	return h.Via + ":" + strings.Join(parts, ",")
}

// RouteRecord is the hop trail and final transport for one Trade2 call.
type RouteRecord struct {
	Src        string
	Method     string
	Path       string
	Status     int
	Via        string
	Hops       []Hop
	Cloudflare bool
	Err        string
}

type routeSrcKey struct{}

// WithRouteSrc tags a Trade2 call so debug.log can tell overlay proxy from agent TradeDo.
func WithRouteSrc(ctx context.Context, src string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, routeSrcKey{}, src)
}

// RouteSrc returns the tag set by WithRouteSrc, or "".
func RouteSrc(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	s, _ := ctx.Value(routeSrcKey{}).(string)
	return s
}

// FormatRouteLog is the stable debug.log line for a Trade2 attempt (success or failure).
//
//	trade src=overlay method=POST path=/api/trade2/search/poe2/Standard http=200 via=webview hops=bridge:connected=true,status=403,cloudflare;webview:status=200
func FormatRouteLog(rec RouteRecord) string {
	src := rec.Src
	if src == "" {
		src = "trade"
	}
	via := rec.Via
	if via == "" {
		via = "direct"
	}
	method := rec.Method
	if method == "" {
		method = "?"
	}
	path := rec.Path
	if path == "" {
		path = "?"
	}
	hops := "none"
	if len(rec.Hops) > 0 {
		parts := make([]string, 0, len(rec.Hops))
		for _, h := range rec.Hops {
			if h.Via == "" {
				continue
			}
			parts = append(parts, h.String())
		}
		if len(parts) > 0 {
			hops = strings.Join(parts, ";")
		}
	}
	line := fmt.Sprintf("trade src=%s method=%s path=%s http=%d via=%s hops=%s", src, method, path, rec.Status, via, hops)
	if rec.Cloudflare && !strings.Contains(hops, "cloudflare") {
		line += " cloudflare=true"
	}
	if rec.Err != "" && !strings.Contains(hops, "err=") {
		line += " err=" + sanitizeRouteErr(rec.Err)
	}
	return line
}

var secretAssignRE = regexp.MustCompile(`(?i)((?:cookie|set-cookie|authorization|poesessid|cf_clearance|__cf_bm|bearer|api[_-]?key|x-api-key|token)[=:\s]+)[^\s,;]+`)

func sanitizeRouteErr(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = secretAssignRE.ReplaceAllString(s, "${1}[redacted]")
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "_")
	if s == "" {
		return "error"
	}
	return clipRunes(s, maxRouteErrRunes)
}

func sanitizeRouteToken(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "_")
	s = secretAssignRE.ReplaceAllString(s, "${1}[redacted]")
	if s == "" {
		return "unknown"
	}
	return clipRunes(s, 40)
}

func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return string(runes[:n])
}
