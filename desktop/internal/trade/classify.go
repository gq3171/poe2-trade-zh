package trade

import (
	"bytes"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	KindOK         = ""
	KindCloudflare = "cloudflare"
	KindLogin      = "login"
	KindRateLimit  = "rate_limit"
	KindBadRequest = "bad_request"
	KindForbidden  = "forbidden"
)

func snippetBody(b []byte, n int) string {
	s := strings.ReplaceAll(string(b), "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	if n <= 0 || len(s) <= n {
		return s
	}
	if !utf8.ValidString(s[:n]) {
		for n > 0 && !utf8.ValidString(s[:n]) {
			n--
		}
	}
	return s[:n] + "…"
}

func looksJSON(ct string, body []byte) bool {
	if strings.Contains(strings.ToLower(ct), "json") {
		return true
	}
	trim := bytes.TrimSpace(body)
	return len(trim) > 0 && (trim[0] == '{' || trim[0] == '[')
}

func isLoginBody(lower string) bool {
	return strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "not logged in") ||
		strings.Contains(lower, "not authenticated") ||
		strings.Contains(lower, "log in") ||
		strings.Contains(lower, "please login") ||
		strings.Contains(lower, "session expired")
}

func isChallengeHTML(lower string) bool {
	return strings.Contains(lower, "just a moment") ||
		strings.Contains(lower, "cf-browser-verification") ||
		strings.Contains(lower, "attention required") ||
		strings.Contains(lower, "checking your browser")
}

// ClassifyTradeResponse distinguishes a real Cloudflare challenge from a GGG
// JSON 403/login/rate-limit. A JSON body that merely mentions "cloudflare"
// (including our own rewritten error) is not a challenge.
func ClassifyTradeResponse(status int, contentType string, body []byte, cfMitigated string) string {
	if strings.EqualFold(strings.TrimSpace(cfMitigated), "challenge") {
		return KindCloudflare
	}
	ct := strings.ToLower(contentType)
	lower := strings.ToLower(string(body))
	jsonish := looksJSON(ct, body)
	htmlish := strings.Contains(ct, "text/html") || (!jsonish && (strings.Contains(lower, "<html") || strings.Contains(lower, "<!doctype")))

	switch status {
	case http.StatusTooManyRequests:
		return KindRateLimit
	case http.StatusBadRequest:
		return KindBadRequest
	case http.StatusUnauthorized:
		return KindLogin
	}

	if status == http.StatusForbidden || status == http.StatusServiceUnavailable {
		if isChallengeHTML(lower) {
			return KindCloudflare
		}
		if htmlish {
			return KindCloudflare
		}
		if jsonish {
			if isLoginBody(lower) {
				return KindLogin
			}
			return KindForbidden
		}
		if strings.Contains(lower, "cloudflare") {
			return KindCloudflare
		}
		return KindForbidden
	}
	return KindOK
}

func isCloudflareChallenge(status int, contentType string, body []byte, cfMitigated string) bool {
	return ClassifyTradeResponse(status, contentType, body, cfMitigated) == KindCloudflare
}
