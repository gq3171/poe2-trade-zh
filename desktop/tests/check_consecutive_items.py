import asyncio, subprocess, time
from pathlib import Path
from playwright.async_api import async_playwright
import os
DESKTOP = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FIXTURES = os.path.join(os.path.dirname(os.path.abspath(__file__)), "fixtures")

async def main():
    bin_path = "/tmp/poe2_price_checker_linux_v103"
    subprocess.run(["go", "build", "-o", bin_path, "./cmd/poe2-price-checker"], cwd=DESKTOP, check=True)
    srv = subprocess.Popen([bin_path, "--server-only", "127.0.0.1:0"], cwd=DESKTOP, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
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

        item1 = Path(FIXTURES, "tw_vertex.txt").read_text(encoding="utf-8")
        item2 = Path(FIXTURES, "tw_mjolner.txt").read_text(encoding="utf-8")

        async with async_playwright() as p:
            browser = await p.chromium.launch(executable_path="/usr/bin/google-chrome", headless=True)
            page = await browser.new_page(viewport={"width": 496, "height": 670}, device_scale_factor=2)
            errors = []
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)

            await page.goto(ready + "/", wait_until="networkidle")
            # 1st item
            await page.evaluate("(t) => window.__poe2DesktopLoadItem(t)", item1)
            await page.wait_for_selector(".summary-box", timeout=15000)
            title1 = await page.locator("#header-title").inner_text()

            # 2nd item pushed immediately while overlay is still open
            await page.evaluate("(t) => window.__poe2DesktopLoadItem(t)", item2)
            await page.wait_for_function("() => document.getElementById('header-title').textContent !== '謎容'", timeout=5000)
            await page.wait_for_selector(".summary-box", timeout=15000)
            title2 = await page.locator("#header-title").inner_text()
            summary2 = await page.locator(".summary-box").inner_text()
            footer = await page.locator("#footer-mode").inner_text()

            await browser.close()

        print("ITEM1_TITLE:", title1)
        print("ITEM2_TITLE:", title2)
        print("ITEM2_SUMMARY:", summary2.replace("\n", " | "))
        print("FOOTER:", footer)
        print("CONSOLE_ERRORS:", errors)
        if title1 != "謎容" or title2 == title1 or errors:
            raise SystemExit(2)
        print("CONSECUTIVE_ITEM_PUSH_OK")
    finally:
        srv.terminate()
        try:
            srv.wait(timeout=5)
        except Exception:
            srv.kill()

asyncio.run(main())
