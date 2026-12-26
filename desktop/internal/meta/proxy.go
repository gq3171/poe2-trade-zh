package meta

import (
	"net/http"
	"net/url"
	"strings"
)

// DetectSystemProxy returns an explicit proxy URL from environment variables
// (HTTP_PROXY / HTTPS_PROXY) or, on Windows, from the user's Internet Settings registry.
// Returns nil if no proxy is configured.
func DetectSystemProxy() *url.URL {
	if req, err := http.NewRequest(http.MethodGet, "https://www.youtube.com/", nil); err == nil {
		if u, err := http.ProxyFromEnvironment(req); err == nil && u != nil {
			return u
		}
	}
	return detectPlatformProxy()
}

// ParseWindowsProxyServer parses a Windows Internet Settings ProxyServer value.
// Supported forms:
//   - "127.0.0.1:7890"
//   - "http://127.0.0.1:7890"
//   - "http=127.0.0.1:7890;https=127.0.0.1:7890"
//   - "socks=127.0.0.1:7891"
func ParseWindowsProxyServer(raw string) *url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if strings.Contains(raw, "=") {
		var httpsVal, httpVal, socksVal string
		for _, part := range strings.Split(raw, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			k, v, ok := strings.Cut(part, "=")
			if !ok {
				continue
			}
			k = strings.ToLower(strings.TrimSpace(k))
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			switch k {
			case "https":
				httpsVal = v
			case "http":
				httpVal = v
			case "socks", "socks5":
				socksVal = v
			}
		}
		if httpsVal != "" {
			return parseProxyHost(httpsVal, "http")
		}
		if httpVal != "" {
			return parseProxyHost(httpVal, "http")
		}
		if socksVal != "" {
			return parseProxyHost(socksVal, "socks5")
		}
		return nil
	}
	return parseProxyHost(raw, "http")
}

func parseProxyHost(raw, defaultScheme string) *url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if !strings.Contains(raw, "://") {
		raw = defaultScheme + "://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil
	}
	return u
}
