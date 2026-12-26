
import asyncio
import subprocess
import time
from pathlib import Path
from playwright.async_api import async_playwright
import os
DESKTOP = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FIXTURES = os.path.join(os.path.dirname(os.path.abspath(__file__)), "fixtures")

async def text_hits(page):
    return await page.evaluate("""() => {
      const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
      const hits = [];
      let n;
      while ((n = walker.nextNode())) {
        const t = n.nodeValue.trim();
        if (t === 'null' || t === 'undefined' || /\\bnull\\b/.test(t) || /\\bundefined\\b/.test(t)) hits.push(t);
      }
      return { hits, body: document.body.innerText };
    }""")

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
        item = Path(FIXTURES, "tw_vertex.txt").read_text(encoding="utf-8")
        async with async_playwright() as p:
            browser = await p.chromium.launch(executable_path="/usr/bin/google-chrome", headless=True)
            page = await browser.new_page(viewport={"width": 496, "height": 670}, device_scale_factor=2)
            errors = []
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
            await page.goto(ready + "/", wait_until="networkidle")
            await page.wait_for_timeout(300)
            welcome = await text_hits(page)
            await page.screenshot(path=os.path.join(DESKTOP, "overlay_welcome_v1.0.1.png"))
            cursor = await page.evaluate("() => getComputedStyle(document.getElementById('drag-header')).cursor")
            footer = await page.locator("#footer-mode").inner_text()

            await page.evaluate("(t) => window.__poe2DesktopLoadItem(t)", item)
            await page.wait_for_selector(".summary-box, .err-box, .cf-box", timeout=15000)
            await page.wait_for_timeout(300)
            priced = await text_hits(page)
            await page.screenshot(path=os.path.join(DESKTOP, "overlay_preview.png"))

            # error welcome path: invalid text should show an error box, still no stray null
            await page.evaluate("() => window.__poe2DesktopShowWelcome('測試錯誤')")
            err_state = await text_hits(page)
            await browser.close()

        print("WELCOME_HITS", welcome["hits"])
        print("WELCOME_HAS_HELP", "快速使用說明" in welcome["body"])
        print("HEADER_CURSOR", cursor)
        print("FOOTER", footer)
        print("PRICE_HITS", priced["hits"])
        print("PRICE_HAS_SUMMARY", "筆符合掛單" in priced["body"])
        print("ERROR_STATE_HITS", err_state["hits"])
        print("CONSOLE_ERRORS", errors)
        if welcome["hits"] or priced["hits"] or err_state["hits"] or errors:
            raise SystemExit(2)
    finally:
        srv.terminate()
        try:
            srv.wait(timeout=5)
        except Exception:
            srv.kill()

asyncio.run(main())
