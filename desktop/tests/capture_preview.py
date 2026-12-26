import asyncio
import subprocess
import time
from pathlib import Path
from playwright.async_api import async_playwright
import os
DESKTOP = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FIXTURES = os.path.join(os.path.dirname(os.path.abspath(__file__)), "fixtures")

async def main():
    bin_path = "/tmp/poe2_price_checker_linux_test"
    subprocess.run(
        ["go", "build", "-o", bin_path, "./cmd/poe2-price-checker"],
        cwd=DESKTOP,
        check=True,
    )
    srv_proc = subprocess.Popen(
        [bin_path, "--server-only", "127.0.0.1:0"],
        cwd=DESKTOP,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    try:
        ready_url = None
        for _ in range(100):
            line = srv_proc.stdout.readline()
            if line.startswith("READY "):
                ready_url = line.strip().split(" ", 1)[1]
                break
            time.sleep(0.05)
        item_text = Path(FIXTURES, "tw_vertex.txt").read_text(encoding="utf-8")

        async with async_playwright() as p:
            browser = await p.chromium.launch(executable_path="/usr/bin/google-chrome", headless=True)
            page = await browser.new_page(viewport={"width": 496, "height": 670}, device_scale_factor=2)
            errors = []
            reqs = []
            page.on("pageerror", lambda e: errors.append("PAGEERROR: " + str(e)))
            page.on("console", lambda m: errors.append(f"CONSOLE[{m.type}]: {m.text}") if m.type in ("error", "warning") else None)
            page.on("response", lambda r: reqs.append(f"{r.status} {r.url}"))

            await page.goto(ready_url + "/", wait_until="networkidle")
            has_fn = await page.evaluate("() => typeof window.__poe2DesktopLoadItem")
            print("HAS_FN:", has_fn)
            await page.evaluate("(t) => window.__poe2DesktopLoadItem(t)", item_text)
            await page.wait_for_timeout(4000)

            body_text = await page.locator("#main-body").inner_text()
            listing_count = await page.locator(".listing-row").count()
            await page.screenshot(path=os.path.join(DESKTOP, "overlay_preview.png"))
            await browser.close()

            print("REQS:", reqs)
            print("ERRORS:", errors)
            print("LISTINGS_RENDERED:", listing_count)
            print("BODY_EXCERPT:", body_text[:700])
    finally:
        srv_proc.terminate()
        try:
            srv_proc.wait(timeout=5)
        except Exception:
            srv_proc.kill()

asyncio.run(main())
