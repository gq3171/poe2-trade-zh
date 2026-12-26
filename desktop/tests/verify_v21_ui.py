import json, threading, os
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from datetime import datetime, timedelta, timezone
from playwright.sync_api import sync_playwright
import os
DESKTOP = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

ASSETS = Path(DESKTOP, "web/assets")
OUT = Path(DESKTOP, "overlay_v21_agent.png")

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
            self._send_json({"ok": True, "mode": "extension", "extensionConnected": True, "verifyReady": False, "version": "2.1.0", "hotkey": "Ctrl+3", "opacity": 93, "aiConfigured": True})
            return
        if self.path.startswith("/api/config"):
            self._send_json({"ok": True, "hotkey": "Ctrl+3", "opacity": 93, "aiProvider": "deepseek", "aiBaseURL": "https://api.deepseek.com/v1", "aiAPIKey": "sk", "aiModel": "deepseek-chat", "aiConfigured": True})
            return
        if self.path.startswith("/api/trade2/data/leagues"):
            self._send_json({"result": [{"id": "Conquerors of Wraeclast", "realm": "poe2"}]})
            return
        if self.path.startswith("/api/trade2/fetch/"):
            self._send_json({"result": []})
            return
        super().do_GET()
    def do_POST(self):
        n = int(self.headers.get("Content-Length", "0"))
        if n:
            self.rfile.read(n)
        if self.path.startswith("/api/trade2/search/"):
            self._send_json({"id": "emptyQ", "total": 0, "result": []})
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
with sync_playwright() as p:
    browser = p.chromium.launch(executable_path="/usr/bin/google-chrome")
    page = browser.new_page(viewport={"width": 496, "height": 760})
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
    page.wait_for_selector("#btn-ai-eval", timeout=8000)
    label = page.locator("#btn-ai-eval").inner_text()
    assert "AI Agent 自主查價" in label, label
    page.locator("#btn-ai-eval").click()
    page.wait_for_selector("#ai-advice-card", timeout=8000)
    page.wait_for_timeout(200)
    text = page.locator("#ai-advice-card").inner_text()
    assert "Agent 查價軌跡" in text, text
    assert "12 崇高石" in text, text
    assert page.locator(".agent-step").count() == 2
    page.locator("#ai-advice-card").scroll_into_view_if_needed()
    page.screenshot(path=str(OUT), full_page=False)
    browser.close()

srv.shutdown()
assert not errors, errors
print("UI_OK", OUT, OUT.stat().st_size)
