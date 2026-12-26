import json, threading
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from datetime import datetime, timedelta, timezone
from playwright.sync_api import sync_playwright

ASSETS = Path("/workspace/poe2_price_checker_desktop/web/assets")
OUT_ITEM = Path("/workspace/poe2_price_checker_desktop/overlay_v2_item_ai.png")
OUT_SETTINGS = Path("/workspace/poe2_price_checker_desktop/overlay_v2_settings.png")

now = datetime.now(timezone.utc)
mock_listings = [
    {"id": "1", "listing": {"indexed": (now - timedelta(hours=6)).isoformat(), "price": {"amount": 8, "currency": "exalted", "type": "~b/o"}, "account": {"name": "fixer_bot", "lastCharacterName": "CheapFixer", "online": {"league": "Conquerors of Wraeclast"}}}, "item": {"explicitMods": ["+5 to Level of all Spell Skills", "+70 to maximum Life"]}},
    {"id": "2", "listing": {"indexed": (now - timedelta(minutes=12)).isoformat(), "price": {"amount": 20, "currency": "exalted", "type": "~b/o"}, "account": {"name": "p2", "lastCharacterName": "ExileTwo", "online": {"league": "Conquerors of Wraeclast"}}}, "item": {"explicitMods": ["+5 to Level of all Spell Skills", "+78 to maximum Life"]}},
    {"id": "3", "listing": {"indexed": (now - timedelta(minutes=35)).isoformat(), "price": {"amount": 22, "currency": "exalted", "type": "~b/o"}, "account": {"name": "p3", "lastCharacterName": "ExileThree", "online": {"league": "Conquerors of Wraeclast"}}}, "item": {"explicitMods": ["+5 to Level of all Spell Skills", "+130 to Evasion Rating"]}},
    {"id": "4", "listing": {"indexed": (now - timedelta(hours=1)).isoformat(), "price": {"amount": 24, "currency": "exalted", "type": "~b/o"}, "account": {"name": "p4", "lastCharacterName": "ExileFour", "online": None}}, "item": {"explicitMods": ["+5 to Level of all Spell Skills", "+30% to Fire Resistance"]}},
    {"id": "5", "listing": {"indexed": (now - timedelta(hours=2)).isoformat(), "price": {"amount": 25, "currency": "exalted", "type": "~b/o"}, "account": {"name": "p5", "lastCharacterName": "ExileFive", "online": {"league": "Conquerors of Wraeclast"}}}, "item": {"explicitMods": ["+5 to Level of all Spell Skills"]}},
    {"id": "6", "listing": {"indexed": (now - timedelta(days=1)).isoformat(), "price": {"amount": 45, "currency": "exalted", "type": "~b/o"}, "account": {"name": "p6", "lastCharacterName": "HighBaller", "online": {"league": "Conquerors of Wraeclast"}}}, "item": {"explicitMods": ["+5 to Level of all Spell Skills"]}},
]

state = {
    "ext": True,
    "cfg": {
        "ok": True,
        "hotkey": "Ctrl+3",
        "opacity": 93,
        "aiProvider": "deepseek",
        "aiBaseURL": "https://api.deepseek.com/v1",
        "aiAPIKey": "sk-mock",
        "aiModel": "deepseek-chat",
        "aiConfigured": True,
        "presets": ["Ctrl+3", "F2", "F3", "F4", "3", "Ctrl+D"],
    }
}

class Handler(SimpleHTTPRequestHandler):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, directory=str(ASSETS), **kwargs)
    def log_message(self, *args):
        pass
    def _send_json(self, obj, code=200):
        b = json.dumps(obj, ensure_ascii=False).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)
    def do_GET(self):
        if self.path.startswith("/api/status"):
            self._send_json({"ok": True, "mode": "extension" if state["ext"] else "direct", "extensionConnected": state["ext"], "verifyReady": False, "version": "2.0.0", "hotkey": state["cfg"]["hotkey"], "opacity": state["cfg"]["opacity"], "aiConfigured": True})
            return
        if self.path.startswith("/api/config"):
            self._send_json(state["cfg"])
            return
        if self.path.startswith("/api/trade2/data/leagues"):
            self._send_json({"result": [{"id": "Conquerors of Wraeclast", "realm": "poe2"}, {"id": "Standard", "realm": "poe2"}]})
            return
        if self.path.startswith("/api/trade2/fetch/"):
            self._send_json({"result": mock_listings})
            return
        super().do_GET()
    def do_POST(self):
        n = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(n) if n else b"{}"
        body = json.loads(raw.decode("utf-8") or "{}")
        if self.path.startswith("/api/trade2/search/"):
            self._send_json({"id": "mockQ123", "total": 42, "result": ["1", "2", "3", "4", "5", "6"]})
            return
        if self.path.startswith("/api/ai/evaluate"):
            self._send_json({
                "ok": True,
                "advice": {
                    "quickSell": "18 崇高石",
                    "recommended": "23 崇高石",
                    "highBall": "28 崇高石",
                    "confidence": "高",
                    "priceFixerWarning": "最低 8 崇高石已掛 6 小時未成交，疑為壓價釣魚單。",
                    "summary": "+5 全部法術技能等級屬高價斷層詞綴，搭配生命與閃避基底，建議掛 23 崇高石穩賣。",
                    "model": "deepseek-chat",
                    "latencyMs": 1240,
                }
            })
            return
        if self.path.startswith("/api/window/opacity"):
            state["cfg"]["opacity"] = body.get("opacity", 93)
            self._send_json({"ok": True, "opacity": state["cfg"]["opacity"]})
            return
        if self.path.startswith("/api/config"):
            for k in ("hotkey", "opacity", "aiProvider", "aiBaseURL", "aiAPIKey", "aiModel"):
                if k in body:
                    state["cfg"][k] = body[k]
            self._send_json(state["cfg"])
            return
        self._send_json({"ok": True})

srv = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
port = srv.server_address[1]
t = threading.Thread(target=srv.serve_forever, daemon=True)
t.start()

errors = []
with sync_playwright() as p:
    browser = p.chromium.launch(executable_path="/usr/bin/google-chrome")
    page = browser.new_page(viewport={"width": 496, "height": 700})
    page.on("console", lambda msg: errors.append(f"CONSOLE {msg.type}: {msg.text}") if msg.type == "error" else None)
    page.on("pageerror", lambda err: errors.append(f"PAGEERROR: {err}"))

    page.goto(f"http://127.0.0.1:{port}/", wait_until="networkidle")
    page.wait_for_timeout(200)

    # 1. Verify #btn-verify and .verify-action hidden when extensionConnected=true
    btn_v = page.locator("#btn-verify").is_visible()
    act_v = page.locator(".verify-action").first.is_visible()
    assert not btn_v, "#btn-verify must be hidden when extension connected"
    assert not act_v, ".verify-action must be hidden when extension connected"

    # 2. Load sample item with +5 skill level, 保護 454, +135 閃避值, and an unmatched mod
    sample = """物品種類: 胸甲
稀有度: 稀有
榮耀 防身甲
符鍛快速打擊背心
--------
品質: +20% (augmented)
保護: 454 (augmented)
--------
物品等級: 82
--------
+5 全部法術技能等級
+135 閃避值
+75 最大生命
+33% 火焰抗性
量眩門檻 +193
--------
已汙染
"""
    page.evaluate("(txt) => window.__poe2DesktopLoadItem(txt)", sample)
    page.wait_for_selector(".market-box", timeout=5000)

    # Check exact pill and tolerance behavior (80% keeps +5 skill at 5, scales 135 -> 108)
    assert page.locator(".exact-pill").count() >= 1, "expected 精確 pill on +5 skill mod"
    assert page.locator(".badge.prop", has_text="保護 454").count() == 1, "expected 保護 454 property badge"
    assert page.locator(".unmatched-details").count() == 1, "expected collapsible unmatched details"
    assert page.locator(".fixer-badge").count() == 1, "expected price fixer warning badge"

    page.locator(".seg-btn", has_text="80%").click()
    vals = page.locator(".mods-table tbody tr .num-input").evaluate_all("els => els.map(e => e.value)")
    assert "5" in vals, f"expected +5 skill mod to stay 5 at 80%, got {vals}"
    assert "108" in vals, f"expected +135 evasion to scale to 108 at 80%, got {vals}"

    # 3. Trigger AI evaluation and capture screenshot
    page.locator("#btn-ai-eval").click()
    page.wait_for_selector("#ai-advice-card", timeout=5000)
    page.wait_for_timeout(150)
    page.screenshot(path=str(OUT_ITEM))

    # 4. Open Settings drawer, verify 9 AI presets and auto-fill
    page.locator("#btn-settings").click()
    page.wait_for_timeout(250)
    preset_count = page.locator("#setting-ai-provider option").count()
    assert preset_count == 9, f"expected 9 AI presets, got {preset_count}"
    page.locator("#setting-ai-provider").select_option("openai")
    assert page.locator("#setting-ai-baseurl").input_value() == "https://api.openai.com/v1"
    assert page.locator("#setting-ai-model").input_value() == "gpt-4o-mini"
    page.screenshot(path=str(OUT_SETTINGS))

    browser.close()

srv.shutdown()
assert not errors, "Browser errors: " + "; ".join(errors)
print("UI_VERIFY_OK", OUT_ITEM, OUT_SETTINGS)
