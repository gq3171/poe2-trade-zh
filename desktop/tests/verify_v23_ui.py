import json, threading
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from playwright.sync_api import sync_playwright
import os
DESKTOP = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

ASSETS = Path(DESKTOP, "web/assets")
OUT = Path(DESKTOP, "overlay_v23_top.png")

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
            self._send_json({"ok": True, "mode": "extension", "extensionConnected": True, "verifyReady": False, "version": "2.3.0", "hotkey": "Ctrl+3", "opacity": 93, "aiConfigured": True})
            return
        if self.path.startswith("/api/config"):
            self._send_json({"ok": True, "hotkey": "Ctrl+3", "opacity": 93, "aiProvider": "deepseek", "aiBaseURL": "https://api.deepseek.com/v1", "aiAPIKey": "sk", "aiModel": "deepseek-chat", "aiConfigured": True, "aiAutoSelectMods": True})
            return
        if self.path.startswith("/api/trade2/data/leagues"):
            self._send_json({"result": [{"id": "Conquerors of Wraeclast", "realm": "poe2"}]})
            return
        if self.path.startswith("/api/trade2/fetch/"):
            now = "2026-12-26T10:00:00Z"
            def row(amount, currency, account):
                return {"id": account, "listing": {"indexed": now, "price": {"type": "~price", "amount": amount, "currency": currency}, "account": {"name": account, "online": {"league": "Conquerors of Wraeclast"}}}, "item": {"name": "風暴 審判", "typeLine": "雙手錘", "ilvl": 80}}
            self._send_json({"result": [row(9, "exalted", "a"), row(12, "exalted", "b"), row(14, "exalted", "c"), row(16, "exalted", "d")]})
            return
        super().do_GET()
    def do_POST(self):
        n = int(self.headers.get("Content-Length", "0"))
        body = self.rfile.read(n) if n else b""
        if self.path.startswith("/api/ai/select-mods"):
            req = json.loads(body.decode("utf-8") or "{}")
            mods = (req.get("item") or {}).get("mods") or []
            picked = []
            for m in mods:
                text = m.get("text") or ""
                if "技能" in text or "物理" in text:
                    picked.append({"index": m.get("index"), "min": m.get("value")})
            self._send_json({"ok": True, "selectedMods": picked, "reason": "鎖定技能等級與物理傷害", "latencyMs": 1800, "model": "deepseek-chat"})
            return
        if self.path.startswith("/api/trade2/search/"):
            self._send_json({"id": "q22", "total": 14, "result": ["a", "b", "c", "d"]})
            return
        if self.path.startswith("/api/ai/evaluate"):
            self._send_json({
                "ok": True,
                "advice": {
                    "quickSell": "9 崇高石",
                    "recommended": "12 崇高石",
                    "highBall": "16 崇高石",
                    "confidence": "高",
                    "priceFixerWarning": "",
                    "summary": "根據第 2 輪檢索共 14 筆直購，最低 9 崇高石、中位數 12 崇高石，建議掛 12 崇高石。",
                    "model": "deepseek-chat",
                    "latencyMs": 4200,
                    "noComps": False,
                    "currencyRate": "當前賽季即時匯率：1 神聖石 ≈ 185 崇高石",
                    "selectedMods": [{"index": 0}, {"index": 1}],
                    "steps": [
                        {"round": 1, "strategy": "保留全部勾選詞綴查直購", "total": 0, "tradeUrl": "https://www.pathofexile.com/trade2/search/poe2/Conquerors%20of%20Wraeclast/q1"},
                        {"round": 2, "strategy": "移除 +8 智慧，鎖定物理傷害與技能等級，改查全線上", "total": 14, "median": 12, "currency": "崇高石", "tradeUrl": "https://www.pathofexile.com/trade2/search/poe2/Conquerors%20of%20Wraeclast/q2"},
                    ],
                },
            })
            return
        self._send_json({"ok": True})

srv = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
port = srv.server_address[1]
threading.Thread(target=srv.serve_forever, daemon=True).start()

errors = []
report = {}
with sync_playwright() as p:
    browser = p.chromium.launch(executable_path="/usr/bin/google-chrome", headless=True)
    page = browser.new_page(viewport={"width": 640, "height": 860})
    page.on("console", lambda msg: errors.append(msg.text) if msg.type == "error" else None)
    page.on("pageerror", lambda err: errors.append(str(err)))
    page.goto(f"http://127.0.0.1:{port}/", wait_until="networkidle")
    sample = """物品種類: 雙手錘
稀有度: 稀有
風暴 審判
雙手錘
--------
物品等級: 80
--------
增加 120% 物理傷害
+5 全部法術技能等級
+8 智慧
"""
    page.evaluate("(txt) => window.__poe2DesktopLoadItem(txt)", sample)
    page.wait_for_selector(".ai-picked-tag", timeout=8000)
    pill = page.locator(".ai-picked-tag").inner_text()
    assert "AI 選詞" in pill, pill
    page.wait_for_selector("#btn-ai-eval", timeout=8000)
    page.locator("#btn-ai-eval").click()
    page.wait_for_selector("#ai-advice-card", timeout=8000)
    page.wait_for_timeout(300)
    card = page.locator("#ai-advice-card").inner_text()
    assert "Agent 查價軌跡" in card, card
    assert "12 崇高石" in card, card

    def lines(sel):
        return page.evaluate("""(sel) => {
          const el = document.querySelector(sel);
          if (!el) return null;
          const r = el.getBoundingClientRect();
          const cs = getComputedStyle(el);
          const lh = parseFloat(cs.lineHeight) || parseFloat(cs.fontSize) * 1.5;
          return {text: el.innerText.replace(/\\s+/g, ' ').trim(), h: Math.round(r.height), lh: Math.round(lh), w: Math.round(r.width), scrollW: el.scrollWidth, clientW: el.clientWidth};
        }""", sel)

    checks = {}
    for sel in [".ai-card-title", ".conf-pill", "#league-select", "footer", ".footer", ".ai-picked-tag"]:
        checks[sel] = lines(sel)
    report["checks"] = checks
    report["pill"] = pill
    report["footer"] = page.locator("footer").inner_text() if page.locator("footer").count() else ""
    report["overflowX"] = page.evaluate("() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1")
    order = page.evaluate("""() => {
      const body = document.getElementById('main-body');
      return [...body.children].map(el => el.id || el.className || el.tagName);
    }""")
    report["order"] = order
    report["traceOpen"] = page.evaluate("() => { const d = document.querySelector('.agent-trace'); return d ? d.open : null; }")
    report["font"] = page.evaluate("() => getComputedStyle(document.body).fontSize")
    report["tierFont"] = page.evaluate("() => { const e = document.querySelector('.ai-tier-val'); return e ? getComputedStyle(e).fontSize : null; }")
    report["titleFont"] = page.evaluate("() => { const e = document.querySelector('.item-name'); return e ? getComputedStyle(e).fontSize : null; }")
    page.screenshot(path=str(OUT), full_page=False)
    browser.close()

srv.shutdown()
assert not errors, errors
print(json.dumps(report, ensure_ascii=False, indent=2))
print("UI_OK", OUT, OUT.stat().st_size)
