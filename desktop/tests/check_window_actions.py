
import asyncio, subprocess, time
from playwright.async_api import async_playwright
import os
DESKTOP = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

async def main():
    bin_path = "/tmp/poe2_price_checker_linux_test"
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
        async with async_playwright() as p:
            browser = await p.chromium.launch(executable_path="/usr/bin/google-chrome", headless=True)
            page = await browser.new_page(viewport={"width": 496, "height": 670}, device_scale_factor=2)
            hits = []
            errors = []
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
            def on_response(r):
                if "/api/window/" in r.url:
                    hits.append((r.status, r.url.split("/api/window/")[1].split("?")[0]))
            page.on("response", on_response)
            await page.goto(ready + "/", wait_until="networkidle")
            body = await page.locator("body").inner_text()
            if "null" in body.split():
                raise SystemExit("welcome contains null")
            await page.click("#btn-verify")
            await page.wait_for_timeout(200)
            await page.click("#btn-close")
            await page.wait_for_timeout(200)
            header = page.locator("#drag-header")
            box = await header.bounding_box()
            await page.mouse.move(box["x"] + 40, box["y"] + 16)
            await page.mouse.down()
            await page.wait_for_timeout(200)
            await page.mouse.up()
            await page.screenshot(path=os.path.join(DESKTOP, "overlay_welcome_v1.0.2.png"))
            await browser.close()
        print("WINDOW_REQUESTS", hits)
        print("CONSOLE_ERRORS", errors)
        names = [h[1] for h in hits]
        ok = all(h[0] == 200 for h in hits)
        for need in ("open-auth", "hide", "drag-start"):
            if need not in names:
                raise SystemExit("missing request " + need + " got " + str(hits))
        if not ok or errors:
            raise SystemExit("request or console failure")
        print("CHROMIUM_WINDOW_ACTIONS_OK")
    finally:
        srv.terminate()
        try:
            srv.wait(timeout=5)
        except Exception:
            srv.kill()

asyncio.run(main())
