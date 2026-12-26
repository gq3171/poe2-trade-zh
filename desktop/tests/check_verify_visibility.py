import asyncio, subprocess, time
from playwright.async_api import async_playwright
import os
DESKTOP = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

async def main():
    bin_path = "/tmp/poe2_v106"
    subprocess.run(["go", "build", "-o", bin_path, "./cmd/poe2-price-checker"], cwd=DESKTOP, check=True)
    srv = subprocess.Popen([bin_path, "--server-only", "127.0.0.1:0"], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    try:
        ready = None
        for _ in range(120):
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
            async def connected(route):
                await route.fulfill(status=200, content_type="application/json", body='{"ok":true,"mode":"extension","extensionConnected":true,"verifyReady":false,"version":"1.0.6"}')
            await page.route("**/api/status", connected)
            await page.goto(ready + "/", wait_until="networkidle")
            await page.wait_for_timeout(300)
            top = await page.locator("#btn-verify").evaluate("el => getComputedStyle(el).display")
            welcome = await page.locator(".verify-action").evaluate("el => getComputedStyle(el).display")
            footer = await page.locator("#footer-mode").inner_text()
            print("CONNECTED top=", top, "welcome=", welcome, "footer=", footer)
            if top != "none" or welcome != "none":
                raise SystemExit("expected both verify buttons hidden")

            await page.unroute("**/api/status")
            async def disconnected(route):
                await route.fulfill(status=200, content_type="application/json", body='{"ok":true,"mode":"direct","extensionConnected":false,"verifyReady":false,"version":"1.0.6"}')
            await page.route("**/api/status", disconnected)
            await page.evaluate("() => window.__poe2DesktopExtensionStatus && window.__poe2DesktopExtensionStatus(false)")
            await page.wait_for_timeout(200)
            top2 = await page.locator("#btn-verify").evaluate("el => getComputedStyle(el).display")
            welcome2 = await page.locator(".verify-action").evaluate("el => getComputedStyle(el).display")
            print("DISCONNECTED top=", top2, "welcome=", welcome2)
            if top2 == "none" or welcome2 == "none":
                raise SystemExit("expected both verify buttons visible")
            await browser.close()
        print("VERIFY_VISIBILITY_OK")
    finally:
        srv.terminate()
        try:
            srv.wait(timeout=5)
        except Exception:
            srv.kill()

asyncio.run(main())
