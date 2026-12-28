# Regression: Cloudflare banner copy when the browser extension is linked.
# Run: /workspace/poe2_trade_cn_ext/.venv/bin/python desktop/tests/check_cf_banner_extension.py
import asyncio, subprocess, time, os
from playwright.async_api import async_playwright

DESKTOP = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
ITEM = """物品種類: 戒指
稀有度: 稀有
災禍 之環
金光戒指
--------
物品等級: 80
--------
+30 最大生命
+25% 火焰抗性
"""
CF = '{"error":{"code":6,"message":"國際服市集要求通過 Cloudflare 安全驗證，請點擊「開啟市集驗證視窗」完成驗證。"},"cloudflareRequired":true}'

async def banner(page, connected):
    await page.evaluate("(c) => window.__poe2DesktopExtensionStatus && window.__poe2DesktopExtensionStatus(c)", connected)
    await page.evaluate("(t) => window.__poe2DesktopLoadItem(t)", ITEM)
    await page.wait_for_timeout(1500)
    box = page.locator(".cf-box")
    if await box.count() == 0:
        raise SystemExit("cf banner not shown (connected=%s)" % connected)
    text = await box.inner_text()
    btn = box.locator(".verify-action")
    visible = (await btn.count() > 0) and (await btn.first.evaluate("el => getComputedStyle(el).display") != "none")
    return text, visible

async def main():
    bin_path = "/tmp/poe2_t50_ui"
    subprocess.run(["go", "build", "-o", bin_path, "./cmd/poe2-price-checker"], cwd=DESKTOP, check=True)
    srv = subprocess.Popen([bin_path, "--server-only", "127.0.0.1:0"], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    try:
        ready = None
        for _ in range(200):
            line = srv.stdout.readline()
            if line.startswith("READY "):
                ready = line.strip().split(" ", 1)[1]
                break
            time.sleep(0.05)
        if not ready:
            raise RuntimeError(srv.stderr.read())
        async with async_playwright() as p:
            browser = await p.chromium.launch(executable_path="/usr/bin/google-chrome", headless=True)
            page = await browser.new_page(viewport={"width": 496, "height": 670})
            async def cf(route):
                await route.fulfill(status=403, content_type="application/json", body=CF)
            await page.route("**/api/trade2/search/**", cf)
            await page.goto(ready + "/", wait_until="networkidle")
            await page.wait_for_timeout(300)

            text, visible = await banner(page, True)
            print("CONNECTED banner:\n" + text)
            if "開啟市集驗證視窗" in text:
                raise SystemExit("extension-linked banner still points at hidden verify window")
            for want in ["已連動瀏覽器擴充", "保持國際服市集頁面開啟", "我已驗證，重新查價"]:
                if want not in text:
                    raise SystemExit("missing text: " + want)
            if visible:
                raise SystemExit("verify button should stay hidden while extension linked")

            text2, visible2 = await banner(page, False)
            print("DISCONNECTED banner:\n" + text2)
            if "開啟市集驗證視窗" not in text2 or not visible2:
                raise SystemExit("standalone banner should keep the verify-window instruction")
            await browser.close()
        print("CF_BANNER_EXTENSION_OK")
    finally:
        srv.terminate()
        try:
            srv.wait(timeout=5)
        except Exception:
            srv.kill()

asyncio.run(main())
