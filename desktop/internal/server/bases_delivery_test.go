package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsLoadItemDoesNotSwitchToAppraisalBeforeDeliver(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)

	load := extractFunc(src, "func (a *desktopApp) loadItemInOverlay(")
	if load == "" {
		t.Fatal("missing loadItemInOverlay")
	}
	switchAt := strings.Index(load, "__poe2DesktopSwitchToAppraisal")
	deliverAt := strings.Index(load, "__poe2DesktopLoadItem")
	if deliverAt < 0 {
		t.Fatal("loadItemInOverlay must deliver via __poe2DesktopLoadItem")
	}
	if switchAt >= 0 && switchAt < deliverAt {
		t.Fatal("loadItemInOverlay must not call SwitchToAppraisal before LoadItem; that leaves 底材決策 before the item is delivered")
	}
	if strings.Contains(load, "SwitchToAppraisal") {
		t.Fatal("loadItemInOverlay must not switch to 裝備估價; JS LoadItem routes 底材決策 itself")
	}

	ctrl := extractFunc(src, "func (a *desktopApp) handleCtrlDHotkey(")
	if ctrl == "" {
		t.Fatal("missing handleCtrlDHotkey")
	}
	if strings.Contains(ctrl, "__poe2DesktopSwitchToAppraisal") {
		t.Fatal("Ctrl+D must not switch to 裝備估價 before the copy is delivered to LoadItem")
	}
	if !strings.Contains(ctrl, "loadItemInOverlay") {
		t.Fatal("Ctrl+D must still deliver the copied item through loadItemInOverlay")
	}
}

func TestAppJSChecksBasesModeBeforeSwitching(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	start := strings.Index(src, "window.__poe2DesktopLoadItem")
	if start < 0 {
		t.Fatal("missing __poe2DesktopLoadItem")
	}
	fn := src[start:]
	if end := strings.Index(fn, "window.__poe2DesktopShowWelcome"); end > 0 {
		fn = fn[:end]
	}
	basesAt := strings.Index(fn, "mode === 'bases'")
	loadBasesAt := strings.Index(fn, "__POE2_BASES_LOAD_ITEM__")
	switchAt := strings.Index(fn, "switchToAppraisalFromHost")
	if basesAt < 0 || loadBasesAt < 0 {
		t.Fatal("__poe2DesktopLoadItem must check bases mode and call __POE2_BASES_LOAD_ITEM__")
	}
	if switchAt >= 0 && switchAt < loadBasesAt {
		t.Fatal("__poe2DesktopLoadItem must not switch to 裝備估價 before handing the item to 底材決策")
	}
}
