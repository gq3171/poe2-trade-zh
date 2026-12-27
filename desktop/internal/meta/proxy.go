package meta

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const proxyCacheTTL = 30 * time.Second

var (
	proxyCacheMu        sync.Mutex
	proxyCacheAt        time.Time
	proxyCacheVal       *url.URL
	proxyCachePopulated bool
	platformProxyFn     = detectPlatformProxy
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
	return platformProxyFn()
}

// CachedSystemProxy returns the current system proxy URL, refreshing from the
// OS/environment at most once every 30 seconds so enabling Clash/v2rayN after
// startup takes effect automatically without restarting the desktop app.
func CachedSystemProxy() *url.URL {
	proxyCacheMu.Lock()
	defer proxyCacheMu.Unlock()
	if proxyCachePopulated && time.Since(proxyCacheAt) < proxyCacheTTL {
		return cloneProxyURL(proxyCacheVal)
	}
	u := DetectSystemProxy()
	proxyCacheVal = cloneProxyURL(u)
	proxyCacheAt = time.Now()
	proxyCachePopulated = true
	return cloneProxyURL(u)
}

// ResetProxyCacheForTest clears the cached system proxy (for unit tests).
func ResetProxyCacheForTest() {
	proxyCacheMu.Lock()
	proxyCachePopulated = false
	proxyCacheVal = nil
	proxyCacheAt = time.Time{}
	proxyCacheMu.Unlock()
}

// DynamicSystemProxyFunc returns an http.Transport.Proxy function that honors
// HTTP_PROXY/HTTPS_PROXY/NO_PROXY first and falls back to the cached Windows
// Internet Settings system proxy, while always bypassing loopback targets
// (127.0.0.1 / localhost / ::1) so local services like Ollama and tests stay direct.
func DynamicSystemProxyFunc() func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		if req != nil && req.URL != nil && isLoopbackProxyHost(req.URL.Hostname()) {
			return nil, nil
		}
		if u, err := http.ProxyFromEnvironment(req); err == nil && u != nil {
			return u, nil
		}
		return CachedSystemProxy(), nil
	}
}

// NewSystemProxyTransport builds an http.Transport wired to DynamicSystemProxyFunc.
func NewSystemProxyTransport(tlsHandshakeTimeout time.Duration) *http.Transport {
	if tlsHandshakeTimeout <= 0 {
		tlsHandshakeTimeout = 8 * time.Second
	}
	return &http.Transport{
		Proxy:               DynamicSystemProxyFunc(),
		MaxIdleConns:        16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: tlsHandshakeTimeout,
	}
}

func isLoopbackProxyHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func cloneProxyURL(u *url.URL) *url.URL {
	if u == nil {
		return nil
	}
	cp := *u
	return &cp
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
