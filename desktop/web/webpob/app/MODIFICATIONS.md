# Modifications to WebPoB

This directory records how 流亡估價師 vendors [WebPoB](https://github.com/zhnpeng/WebPoB)
(Apache-2.0). The desktop app is not WebPoB and must not be presented as WebPoB.

Pinned upstream commit: `45297c737e818e2656eec591aef648788a1991ef` (v0.9.98,
latest `main`; release tag commit `07eae256190eb4ed78eff67af629fb52195b8e55`).

## Source changes applied before the local build

These edits live in `patches/` and were applied on top of the pinned commit:

1. `apps/web/src/host/exileValuerHost.ts` (new)
   - Polls `/api/webpob/pending?after=&generation=` and imports each PoB XML via
     `importBuildInWorker` + `replaceBuild({ skipBeforeReplaceBackup: true })`.
   - When `generation` changes, clears `exileValuerAfterSeq` so a new run
     replays from step 1 even if the Windows window was only hidden.
   - POST `/api/webpob/ack` includes `generation` so a hidden window cannot
     acknowledge steps from a previous run.
   - After each applied step, POSTs `/api/webpob/apply-result` with the
     zustand store export (`exileValuerExportStore`) so chat can compare the
     window's actual build, not a Go reparse. The export includes `treeSpecs`
     (allocated nodes, jewels, weapon-set nodes) and each item set's
     `equipped` / `activeFlaskSlots`, not only titles. On `importBuildInWorker` /
     `replaceBuild` throw, POSTs `ok:false` and does not ack; `afterSeq` still
     advances so a failed import is not retried forever.
   - After each applied step, waits for `calcReady` and POSTs
     `/api/webpob/calc` with local `fullDps|totalDps|hitDps`. Applies one
     pending command per poll so a withdraw can rewrite the remaining queue.
     If the window has no number, `available` is false and that step is not
     treated as calculation-checked.
   - Host calc helpers are `const` arrows named `exileValuerWaitForCalc` /
     `exileValuerReportCalc`, not top-level `function` declarations. Vite's
     minifier had emitted `async function CU()` / `async function kU()` which
     collided with existing `CU` (nav tabs) and `kU` (NotesTab import), so the
     module failed to parse and the boot splash never went away.
   - `exileValuerExportStore` / `exileValuerReportApply` /
     `exileValuerRefreshBanner` are also attached to `window.__exileValuerWebPoB`
     so those names survive minification on v0.9.98's Vite/esbuild pass.
   - Store snapshots are cast through `unknown` so TypeScript accepts v0.9.98's
     stricter `Build` / `CalcDefenceOutput` types (no index signature).
   - Banner prefix is `示範：` for the scripted demo and `Agent：` for Agent
     steps. The demo is not presented as the Agent.
   - Draws a compact in-flow 流亡估價師 chrome banner (`flex: 0 0 auto`, not
     `position: fixed`) so it cannot cover WebPoB's toolbar or tabs.
     `#exile-valuer-detail` stays single-line truncated (`ellipsis`) with an
     「展開 / 收起」 toggle; `.textContent` still holds the full aligned reply.
   - WebPoB's `#app` / `#root` and top-level `h-screen` / `min-h-screen` /
     `100vh` / `100dvh` wrappers inside `#exile-valuer-workspace` are forced
     to `height: 100%` and `min-height: 0`, so the build UI fills the remaining
     space below the banner instead of using `100vh` and clipping its bottom.
   - After a command is applied, `exileValuerRefreshBanner` re-reads pending
     for that seq (`after-1`) and updates `#exile-valuer-detail` when
     `detailTw` changes. Empty `detailTw` is not shown, so the banner waits
     for the post-apply aligned reply.
   - Forces Traditional Chinese locale (`zh-TW`) when hosted locally.
   - Loads `/webpob/exile-valuer-chat.js`, a collapsible right-side chat
     dock (BD 研究大師 · 聊天配裝) that talks to `/api/webpob/chat` and
     `/api/webpob/session` so the player can chat beside the local window.
2. `apps/web/src/main.tsx`
   - Installs the host bridge.
   - Skips Service Worker registration when `BASE_URL` contains `/webpob`
     so the embedded copy does not hijack the desktop overlay origin.
3. `apps/web/vite.config.ts`
   - Sets `base` from `WEBPOB_BASE` (build uses `/webpob/`).
4. `apps/web/index.html`
   - Window title is `流亡估價師 — 本機配裝視窗`.
   - Splash and document language are 流亡估價師 / zh-TW, not WebPoB or 流放之路.
5. `packages/calc/src/setupTreeCollection.ts`
   - PoE2 campaign resistance no longer hardcodes the always-endgame
     `endgameResistPenalty === -50` branch (−60 plus Campaign Quest +10).
   - Reads Config `resistancePenalty` for PoE2 as well as PoE1. Missing values
     fall back from character level (same table as Go `RenderXML`).

## PoE2 campaign resistance penalty (local)

`calc.worker-BpdNiCSu.js` and `BuildCompare-DaFUOvWu.js` read Config
`resistancePenalty` for PoE2 as well as PoE1. When it is missing they fall
back from character level:

- Act 1 (level &lt; 16): 0
- Act 2 (16–30): −10
- Act 3 (31–44): −20
- Act 4 (45–53): −30
- Act 5 areas 54–59: −40
- end of Act 5 / Act 6 (60–64): −50
- maps / endgame (65+): −60

Chaos has no campaign penalty. Campaign Quest +10 is applied only at level 65+
when no quest-reward nodes are allocated, so Act 1 is not given a fake +10.
Go `RenderXML` writes `resistancePenalty` from that same table.

## Object-form pruning of the embedded copy

The built files in `desktop/web/webpob/app` omit:

- PoE 1 static datasets (`data/poe1-*`)
- Timeless jewel binary tables (`data/timeless/`)
- Per-gem and per-item artwork (`data/gem-icons/`, `data/item-icons/`)
- PoE 1 craft-icon sheets (`data/craft-icons/poe1*`)

PoE 2 trees, gems, bases, uniques, sprites and zh-TW overlays are kept.
Gem/item icons fall back to WebPoB's text placeholders. Game artwork remains
copyright of Grinding Gear Games and is not licensed under Apache-2.0.

## Rebuild

See `README.md` in this directory.
