package meta

import (
	"net/http"
	"net/url"
	"testing"
)

func TestP1_DynamicSystemProxyFuncLoopbackBypassAndRefresh(t *testing.T) {
	origFn := platformProxyFn
	defer func() {
		platformProxyFn = origFn
		ResetProxyCacheForTest()
	}()

	proxyA, _ := url.Parse("http://127.0.0.1:7890")
	platformProxyFn = func() *url.URL { return proxyA }
	ResetProxyCacheForTest()

	fn := DynamicSystemProxyFunc()

	// Remote host uses system proxy.
	remoteReq, _ := http.NewRequest(http.MethodGet, "https://api.openai.com/v1/chat/completions", nil)
	got, err := fn(remoteReq)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("expected system proxy for remote host, got %v err=%v", got, err)
	}

	// Loopback hosts ALWAYS bypass system proxy (for Ollama / local tests).
	for _, raw := range []string{
		"http://127.0.0.1:11434/v1/chat/completions",
		"http://localhost:8080/api/test",
		"http://[::1]:8080/api/test",
	} {
		req, _ := http.NewRequest(http.MethodGet, raw, nil)
		u, err := fn(req)
		if err != nil || u != nil {
			t.Errorf("loopback %s must bypass system proxy, got %v err=%v", raw, u, err)
		}
	}

	// Proxy updated after cache reset is picked up dynamically.
	proxyB, _ := url.Parse("http://127.0.0.1:10809")
	platformProxyFn = func() *url.URL { return proxyB }
	ResetProxyCacheForTest()
	got2, err := fn(remoteReq)
	if err != nil || got2 == nil || got2.String() != "http://127.0.0.1:10809" {
		t.Fatalf("expected updated system proxy, got %v err=%v", got2, err)
	}
}
