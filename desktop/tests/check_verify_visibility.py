# Header / in-page verify CTA visibility.
# Verified + not challenged => hide; Cloudflare required => show.
# A linked extension must not hide the controls (v3.1.5 fallback).
# Run from desktop/: python tests/check_verify_visibility.py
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


def display(locator):
    return locator.evaluate("el => getComputedStyle(el).display")


async def snapshot(page):
    btn = page.locator("#btn-verify")
    actions = page.locator(".verify-action")
    action_visible = False
    n = await actions.count()
    for i in range(n):
        if await actions.nth(i).evaluate("el => getComputedStyle(el).display") != "none":
            action_visible = True
            break
    cf = page.locator(".cf-box")
    cf_action = page.locator(".cf-box .verify-action")
    cf_action_visible = (await cf_action.count() > 0) and (
        await cf_action.first.evaluate("el => getComputedStyle(el).display") != "none"
    )
    return {
        "header": await display(btn),
        "action_visible": action_visible,
        "footer": await page.locator("#footer-mode").inner_text(),
        "cf": await cf.count() > 0,
        "cf_action_visible": cf_action_visible,
    }


async def main():
    bin_path = "/tmp/poe2_v316_verify_btn"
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
            await page.goto(ready + "/", wait_until="networkidle")
            await page.wait_for_timeout(300)

            initial = await snapshot(page)
            print("INITIAL", initial)
            if initial["header"] == "none" or not initial["action_visible"]:
                raise SystemExit("unverified welcome should show verify controls")

            async def search_ok(route):
                await route.fulfill(status=200, content_type="application/json", body='{"id":"q","total":0,"result":[]}')
            await page.route("**/api/trade2/search/**", search_ok)
            await page.evaluate("() => window.__poe2DesktopVerifyResult(true)")
            await page.wait_for_timeout(400)
            verified = await snapshot(page)
            print("VERIFIED", verified)
            if verified["header"] != "none":
                raise SystemExit("verified and not challenged => header 驗證 button must be hidden")
            if verified["action_visible"]:
                raise SystemExit("verified welcome should hide in-page verify action")
            if "驗證已連線" not in verified["footer"]:
                raise SystemExit("footer should report 驗證已連線, got %r" % verified["footer"])

            async def cf(route):
                await route.fulfill(status=403, content_type="application/json", body=CF)
            await page.route("**/api/trade2/search/**", cf)
            await page.evaluate("(t) => window.__poe2DesktopLoadItem(t)", ITEM)
            challenged = None
            for _ in range(20):
                await page.wait_for_timeout(200)
                challenged = await snapshot(page)
                if challenged["cf"]:
                    break
            print("CHALLENGED", challenged)
            if not challenged or not challenged["cf"]:
                raise SystemExit("Cloudflare banner not shown")
            if challenged["header"] == "none":
                raise SystemExit("Cloudflare required => header 驗證 button must be visible")
            if not challenged["cf_action_visible"]:
                raise SystemExit("Cloudflare required => in-page verify action must be visible")

            await page.unroute("**/api/trade2/search/**")
            await page.goto(ready + "/", wait_until="networkidle")
            await page.wait_for_timeout(300)
            await page.evaluate("() => window.__poe2DesktopExtensionStatus(true)")
            await page.wait_for_timeout(200)
            ext = await snapshot(page)
            print("EXTENSION", ext)
            if ext["header"] == "none":
                raise SystemExit("linked extension without a challenge must still show header 驗證 button")

            await browser.close()
        print("VERIFY_VISIBILITY_OK")
    finally:
        srv.terminate()
        try:
            srv.wait(timeout=5)
        except Exception:
            srv.kill()

asyncio.run(main())
