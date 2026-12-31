# Vendored WebPoB (local embed)

流亡估價師 opens a **separate desktop window** that serves this local build at
`/webpob/?lang=zh-TW`. It does not navigate to https://webpob.pages.dev.

- License: Apache-2.0 (`LICENSE`)
- Attribution: `NOTICE`
- Upstream pin: `UPSTREAM.txt`
- Changes: `MODIFICATIONS.md` and `patches/`

This product is 流亡估價師. WebPoB is an included open-source viewer/planner.
Path of Exile game artwork remains copyright of Grinding Gear Games.

## Rebuild the embedded app

Requires Node.js 22+ and pnpm 10.32.1.

```bash
git clone https://github.com/zhnpeng/WebPoB.git
cd WebPoB
git checkout 45297c737e818e2656eec591aef648788a1991ef
# apply patches from this directory's patches/ onto apps/web
# (host bridge, main.tsx, vite base, index.html branding, resistancePenalty)
WEBPOB_BASE=/webpob/ pnpm install --frozen-lockfile
WEBPOB_BASE=/webpob/ pnpm --filter @webpob/web build
# copy apps/web/dist into ../../web/webpob/app (then prune PoE1/timeless/artwork)
```
