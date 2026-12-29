package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"poe2-price-checker/internal/version"
)

func TestV330DecisionTabsAndAssets(t *testing.T) {
	html, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(html)
	for _, need := range []string{
		"mode-tab-tablet", "碑牌", "id=\"tablet-body\"",
		"mode-tab-waystone", "換界石", "id=\"waystone-body\"",
		"mode-tab-buy", "求購", "id=\"buy-body\"",
		"mode-tab-whisper", "來信", "id=\"whisper-body\"",
		"/decisions.js?v=" + version.AppVersion,
		"setting-poe-log",
		"Client.txt",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("index.html missing %q", need)
		}
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(src, bad) {
			t.Errorf("forbidden name %q", bad)
		}
	}
}

func TestV330AppRoutesTabletAndWaystone(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, need := range []string{
		"__POE2_IS_TABLET__",
		"__POE2_TABLET_LOAD_ITEM__",
		"__POE2_IS_WAYSTONE__",
		"__POE2_WAYSTONE_LOAD_ITEM__",
		"__POE2_SWITCH_MODE__('tablet')",
		"__POE2_SWITCH_MODE__('waystone')",
		"mode === 'bases'",
		"poeLogPath",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("app.js missing %q", need)
		}
	}
}

func TestV330ArbitrageSwitchModeKeepsNewTabs(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "arbitrage.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, need := range []string{
		"tablet:", "waystone:", "buy:", "whisper:",
		"__POE2_RENDER_TABLET__",
		"__POE2_RENDER_WAYSTONE__",
		"__POE2_RENDER_BUY__",
		"__POE2_RENDER_WHISPER__",
		"MODE_TAB",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("arbitrage.js missing %q", need)
		}
	}
	if strings.Contains(src, "if (mode !== 'arbitrage' && mode !== 'bases') mode = 'price'") {
		t.Fatal("switchMode must not collapse new decision tabs to price")
	}
}

func TestV330DecisionsJSNeverAutosends(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "decisions.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior", "SendInput", "keybd_event"} {
		if strings.Contains(src, bad) {
			t.Errorf("forbidden %q", bad)
		}
	}
	for _, need := range []string{
		"/api/tablet/decide",
		"/api/waystone/decide",
		"/api/buypick",
		"/api/buywatch",
		"/api/whisper/poll",
		"不會自動送出",
		"不會代你購買",
		"加入批次",
		"lastActionTw",
		"上次最低",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("decisions.js missing %q", need)
		}
	}
}

func TestV330ParserExportsMapHelpers(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "parser.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	if !strings.Contains(src, "function isTabletItem") || !strings.Contains(src, "function isWaystoneItem") {
		t.Fatal("parser missing tablet/waystone helpers")
	}
	for _, need := range []string{"物品类别", "剩余次数", "石板"} {
		if !strings.Contains(src, need) {
			t.Errorf("parser missing Simplified Chinese %q", need)
		}
	}
}
