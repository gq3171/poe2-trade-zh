import json, threading
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

DESKTOP = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ASSETS = Path(DESKTOP, "web/assets")
OUT = Path(DESKTOP, "overlay_v24_tiers.png")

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
            self._send_json({"ok": True, "mode": "extension", "extensionConnected": True, "verifyReady": False, "version": "2.4.0", "hotkey": "Ctrl+3", "opacity": 93, "aiConfigured": True})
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
                return {"id": account, "listing": {"indexed": now, "price": {"type": "~price", "amount": amount, "currency": currency}, "account": {"name": account, "online": {"league": "Conquerors of Wraeclast"}}}, "item": {"name": "魔域 靈指", "typeLine": "教徒護手", "ilvl": 78}}
            self._send_json({"result": [row(8, "exalted", "a"), row(12, "exalted", "b"), row(15, "exalted", "c")]})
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
                if "冰冷抗性" in text or "偏斜" in text:
                    picked.append({"index": m.get("index"), "min": m.get("value")})
            self._send_json({"ok": True, "selectedMods": picked, "reason": "鎖定 T1 冰冷抗性與偏斜", "latencyMs": 400, "model": "deepseek-chat"})
            return
        if self.path.startswith("/api/trade2/search/"):
            self._send_json({"id": "q24", "total": 12, "result": ["a", "b", "c"]})
            return
        self._send_json({"ok": True})

srv = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
port = srv.server_address[1]
threading.Thread(target=srv.serve_forever, daemon=True).start()

errors = []
with sync_playwright() as p:
    browser = p.chromium.launch(executable_path="/usr/bin/google-chrome", headless=True)
    page = browser.new_page(viewport={"width": 640, "height": 860})
    page.on("console", lambda msg: errors.append(msg.text) if msg.type == "error" else None)
    page.on("pageerror", lambda err: errors.append(str(err)))
    page.goto(f"http://127.0.0.1:{port}/", wait_until="networkidle")
    sample = """物品種類: 手套
稀有度: 稀有
魔域 靈指
教徒護手
--------
物品等級: 78
--------
{ 前綴詞綴「堅固的」(階級: 1) — 防禦, 護甲 }
+78(70-85)護甲值
{ 前綴詞綴「混合」(階級: 2) — 防禦 }
+65(60-70)閃避值
+20(15-25)最大能量護盾
{ 後綴詞綴「冰冷的」(階級：1) — 元素, 冰冷, 抗性 }
+40(36-40)% 冰冷抗性
{ 後綴詞綴「偏斜」(階級: 3) }
獲得等同16(14-16)%閃避值的偏斜值
"""
    page.evaluate("(txt) => window.__poe2DesktopLoadItem(txt)", sample)
    page.wait_for_selector(".affix-badge", timeout=8000)
    page.wait_for_timeout(800)
    badges = page.locator(".affix-badge").all_inner_texts()
    header = page.locator(".affix-sum").all_inner_texts()
    page.locator(".mods-panel").scroll_into_view_if_needed()
    page.screenshot(path=str(OUT), full_page=False)
    browser.close()
srv.shutdown()
assert not errors, errors
print(json.dumps({"badges": badges, "header": header}, ensure_ascii=False))
print("UI_OK", OUT, OUT.stat().st_size)
