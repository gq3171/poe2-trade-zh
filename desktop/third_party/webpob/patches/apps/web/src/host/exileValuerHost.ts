/**
 * Host bridge used only when WebPoB is served inside 流亡估價師.
 * This file is a recorded modification of WebPoB (Apache-2.0).
 * It does not present 流亡估價師 as WebPoB.
 */
import { useWebPobStore, type ActiveTab } from '../store/useWebPobStore';
import { importBuildInWorker } from '../workers/importPobWorkerClient';

const TABS: readonly ActiveTab[] = [
  'overview',
  'compare',
  'tree',
  'skills',
  'allies',
  'items',
  'craft',
  'calcs',
  'config',
  'import',
  'notes',
];

interface HostCommand {
  seq: number;
  kind: string;
  titleTw?: string;
  detailTw?: string;
  tab?: string;
  xml?: string;
  source?: string;
}

const AFTER_KEY = 'exileValuerAfterSeq';
const GEN_KEY = 'exileValuerGeneration';
const POLL_MS = 400;

function isLocalHostApp(): boolean {
  if (typeof window === 'undefined') return false;
  const base = String(import.meta.env.BASE_URL || '');
  if (base.includes('/webpob')) return true;
  return window.location.pathname.startsWith('/webpob');
}

function parseTab(raw: string | undefined): ActiveTab | null {
  const tab = String(raw || '').trim() as ActiveTab;
  return (TABS as readonly string[]).includes(tab) ? tab : null;
}

function readAfterSeq(): number {
  try {
    const n = Number(sessionStorage.getItem(AFTER_KEY) || '0');
    return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
  } catch {
    return 0;
  }
}

function writeAfterSeq(seq: number): void {
  try {
    sessionStorage.setItem(AFTER_KEY, String(seq));
  } catch {
    /* ignore quota */
  }
}

function readGeneration(): number {
  try {
    const n = Number(sessionStorage.getItem(GEN_KEY) || '0');
    return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
  } catch {
    return 0;
  }
}

function writeGeneration(gen: number): void {
  try {
    sessionStorage.setItem(GEN_KEY, String(gen));
  } catch {
    /* ignore quota */
  }
}

function injectChatDockScript(): void {
  if (document.getElementById('exile-valuer-chat-script')) return;
  const s = document.createElement('script');
  s.id = 'exile-valuer-chat-script';
  s.src = '/webpob/exile-valuer-chat.js';
  s.defer = true;
  document.head.appendChild(s);
}

const VIEWPORT_FIT_CSS = [
  '#exile-valuer-workspace{overflow:hidden;}',
  '#exile-valuer-workspace #root,#exile-valuer-workspace #app{height:100%;min-height:0;max-height:100%;overflow:hidden;}',
  '#exile-valuer-workspace #root>*,#exile-valuer-workspace #app>*{height:100%!important;min-height:0!important;max-height:100%!important;}',
  '#exile-valuer-workspace .h-screen,#exile-valuer-workspace .min-h-screen,',
  '#exile-valuer-workspace .h-\\[100vh\\],#exile-valuer-workspace .min-h-\\[100vh\\],',
  '#exile-valuer-workspace .h-\\[100dvh\\],#exile-valuer-workspace .min-h-\\[100dvh\\]',
  '{height:100%!important;min-height:0!important;max-height:100%!important;}',
].join('');

function injectViewportFitStyle(): void {
  if (document.getElementById('exile-valuer-viewport-fit')) return;
  const el = document.createElement('style');
  el.id = 'exile-valuer-viewport-fit';
  el.textContent = VIEWPORT_FIT_CSS;
  document.head.appendChild(el);
}

function fitWorkspaceInnerHeights(): void {
  const workspace = document.getElementById('exile-valuer-workspace');
  if (!workspace) return;
  const nodes = workspace.querySelectorAll(
    '#root, #app, #root > *, #app > *, .h-screen, .min-h-screen, .h-\\[100vh\\], .min-h-\\[100vh\\], .h-\\[100dvh\\], .min-h-\\[100dvh\\]',
  );
  nodes.forEach((node) => {
    const el = node as HTMLElement;
    el.style.height = '100%';
    el.style.minHeight = '0';
    el.style.maxHeight = '100%';
  });
}

function watchWorkspaceInnerHeights(): void {
  fitWorkspaceInnerHeights();
  const root = document.getElementById('root');
  if (!root || root.getAttribute('data-ev-fit') === '1') return;
  root.setAttribute('data-ev-fit', '1');
  const mo = new MutationObserver(() => fitWorkspaceInnerHeights());
  mo.observe(root, { childList: true, subtree: false });
}

function installViewportShell(): HTMLElement {
  injectViewportFitStyle();
  document.documentElement.style.height = '100%';
  document.documentElement.style.scrollPaddingTop = '0';
  const body = document.body;
  body.style.margin = '0';
  body.style.height = '100vh';
  body.style.overflow = 'hidden';
  body.style.display = 'flex';
  body.style.flexDirection = 'column';
  body.classList.add('exile-valuer-shell');
  let workspace = document.getElementById('exile-valuer-workspace');
  if (!workspace) {
    workspace = document.createElement('div');
    workspace.id = 'exile-valuer-workspace';
    workspace.setAttribute('data-testid', 'exile-valuer-workspace');
    workspace.style.cssText =
      'flex:1 1 auto;min-height:0;min-width:0;display:flex;flex-direction:row;width:100%;overflow:hidden';
    const root = document.getElementById('root');
    if (root) {
      root.style.paddingTop = '';
      root.style.marginRight = '';
      root.style.flex = '1 1 auto';
      root.style.minWidth = '0';
      root.style.minHeight = '0';
      root.style.height = '100%';
      root.style.maxHeight = '100%';
      root.style.overflow = 'hidden';
      workspace.appendChild(root);
    }
    body.appendChild(workspace);
  }
  watchWorkspaceInnerHeights();
  return workspace;
}

function setDetailExpanded(open: boolean): void {
  const d = document.getElementById('exile-valuer-detail');
  const btn = document.getElementById('exile-valuer-detail-toggle');
  if (!d) return;
  d.setAttribute('data-expanded', open ? '1' : '0');
  if (open) {
    d.style.whiteSpace = 'pre-wrap';
    d.style.overflow = 'auto';
    d.style.textOverflow = 'clip';
    d.style.maxHeight = '40vh';
    if (btn) btn.textContent = '收起';
  } else {
    d.style.whiteSpace = 'nowrap';
    d.style.overflow = 'hidden';
    d.style.textOverflow = 'ellipsis';
    d.style.maxHeight = '1.5em';
    if (btn) btn.textContent = '展開';
  }
}

function wireDetailToggle(): void {
  const d = document.getElementById('exile-valuer-detail');
  const btn = document.getElementById('exile-valuer-detail-toggle');
  if (!d || !btn || btn.getAttribute('data-wired') === '1') return;
  btn.setAttribute('data-wired', '1');
  btn.addEventListener('click', () => {
    setDetailExpanded(d.getAttribute('data-expanded') !== '1');
  });
}

function injectChrome(): void {
  installViewportShell();
  fitWorkspaceInnerHeights();
  if (document.getElementById('exile-valuer-webpob-chrome')) {
    wireDetailToggle();
    return;
  }
  const bar = document.createElement('div');
  bar.id = 'exile-valuer-webpob-chrome';
  bar.setAttribute('data-testid', 'exile-valuer-webpob-chrome');
  bar.style.cssText = [
    'position:relative',
    'flex:0 0 auto',
    'z-index:2',
    'display:flex',
    'flex-direction:column',
    'gap:2px',
    'padding:6px 12px',
    'background:linear-gradient(180deg,#1d1812 0%,#15120e 100%)',
    'border-bottom:1px solid #5a4626',
    'color:#f5f1e8',
    'font:13px/1.35 "Microsoft YaHei UI","Segoe UI",sans-serif',
    'pointer-events:auto',
  ].join(';');
  bar.innerHTML = [
    '<div style="display:flex;align-items:center;gap:8px;min-width:0">',
    '<div style="font-weight:700;color:#ebd08c;white-space:nowrap">流亡估價師 · 本機配裝視窗</div>',
    '<div style="font-size:11px;color:#d4ccbc;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;flex:1;min-width:0">配裝畫面由 Apache-2.0 開源專案 WebPoB 在本機執行，不是 WebPoB 官方產品。遊戲美術版權屬 Grinding Gear Games。</div>',
    '</div>',
    '<div style="display:flex;align-items:center;gap:8px;min-width:0">',
    '<div id="exile-valuer-step" data-testid="exile-valuer-step" style="font-size:12px;color:#7ab3ff;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;flex:0 1 auto"></div>',
    '<div id="exile-valuer-detail" data-testid="exile-valuer-detail" style="font-size:11px;color:#d4ccbc;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-height:1.5em;flex:1;min-width:0"></div>',
    '<button type="button" id="exile-valuer-detail-toggle" style="flex:0 0 auto;font-size:11px;padding:1px 6px;border:1px solid #5a4626;background:#1d1812;color:#ebd08c;cursor:pointer">展開</button>',
    '</div>',
  ].join('');
  document.body.insertBefore(bar, document.body.firstChild);
  document.title = '流亡估價師 — 本機配裝視窗';
  wireDetailToggle();
}

function setStepBanner(text: string, detail?: string): void {
  const el = document.getElementById('exile-valuer-step');
  if (el) el.textContent = text;
  const d = document.getElementById('exile-valuer-detail');
  if (d) d.textContent = String(detail || '').trim();
}

function bannerPrefix(source?: string): string {
  return source === 'demo' ? '示範：' : source === 'agent' ? 'Agent：' : '';
}

function applyBanner(cmd: HostCommand): void {
  const detail = String(cmd.detailTw || '').trim();
  if (!detail) return;
  const title = String(cmd.titleTw || '').trim();
  setStepBanner(bannerPrefix(cmd.source) + title, detail);
}

const exileValuerRefreshBanner = async (after: number): Promise<void> => {
  if (!(after > 0)) return;
  try {
    const gen = readGeneration();
    const resp = await fetch(
      '/api/webpob/pending?after=' +
        encodeURIComponent(String(after - 1)) +
        '&generation=' +
        encodeURIComponent(String(gen)),
      {
        cache: 'no-store',
        headers: { Accept: 'application/json' },
      },
    );
    if (!resp.ok) return;
    const data = (await resp.json()) as { commands?: HostCommand[] };
    const commands = Array.isArray(data.commands) ? data.commands : [];
    const cur = commands.find((c) => c && typeof c.seq === 'number' && c.seq === after);
    if (cur) applyBanner(cur);
  } catch {
    /* overlay poll still works without a banner refresh */
  }
};

const waitUntilReady = async (): Promise<void> => {
  await new Promise<void>((resolve) => {
    const started = Date.now();
    const tick = (): void => {
      const state = useWebPobStore.getState();
      if (!state.dataLoading || Date.now() - started > 20_000) {
        resolve();
        return;
      }
      window.setTimeout(tick, 120);
    };
    tick();
  });
};

const applyCommand = async (cmd: HostCommand): Promise<void> => {
  applyBanner(cmd);
  if (cmd.kind === 'import_xml') {
    const xml = String(cmd.xml || '').trim();
    if (!xml.startsWith('<')) {
      throw new Error('missing PoB XML');
    }
    const { build } = await importBuildInWorker(xml);
    const ok = await useWebPobStore.getState().replaceBuild(build, {
      skipBeforeReplaceBackup: true,
    });
    if (!ok) {
      throw new Error('replaceBuild rejected');
    }
  }
  const tab = parseTab(cmd.tab);
  if (tab) useWebPobStore.getState().setActiveTab(tab);
};

const ack = async (seq: number): Promise<void> => {
  try {
    await fetch('/api/webpob/ack', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ seq, generation: readGeneration() }),
    });
  } catch {
    /* overlay poll still works without ack */
  }
};

type WindowStoreExport = {
  name?: string;
  level?: number;
  classId?: string;
  ascendancyId?: string;
  secondaryAscendancyId?: string;
  activeWeaponSet?: number;
  notes?: string;
  tree?: Record<string, unknown>;
  treeSpecs?: unknown[];
  skills?: unknown[];
  skillSets?: { title?: string; skills?: unknown[] }[];
  itemSets?: { title?: string; equipped?: unknown; activeFlaskSlots?: unknown; weaponSet?: number }[];
  items?: unknown;
  equipped?: unknown;
  activeFlaskSlots?: unknown;
  config?: unknown;
  poe2Planner?: unknown;
};

const exileValuerExportStore = (): WindowStoreExport | null => {
  const build = (useWebPobStore.getState() as unknown as { build?: Record<string, unknown> }).build;
  if (!build) return null;
  const tree = (build.tree || {}) as Record<string, unknown>;
  const skills = Array.isArray(build.skills) ? build.skills : [];
  const skillSets = Array.isArray(build.skillSets) ? build.skillSets : [];
  const itemSets = Array.isArray(build.itemSets) ? build.itemSets : [];
  const treeSpecs = Array.isArray(build.treeSpecs) ? build.treeSpecs : [];
  return {
    name: build.name as string | undefined,
    level: build.level as number | undefined,
    classId: build.classId as string | undefined,
    ascendancyId: build.ascendancyId as string | undefined,
    secondaryAscendancyId: build.secondaryAscendancyId as string | undefined,
    activeWeaponSet: build.activeWeaponSet as number | undefined,
    notes: build.notes as string | undefined,
    tree: {
      allocatedNodeIds: tree.allocatedNodeIds,
      weaponSet1NodeIds: tree.weaponSet1NodeIds,
      weaponSet2NodeIds: tree.weaponSet2NodeIds,
      weaponSet3NodeIds: tree.weaponSet3NodeIds,
      masteryEffects: tree.masteryEffects,
      socketedJewels: tree.socketedJewels,
      attributeOverrides: tree.attributeOverrides,
      nodeOverrides: tree.nodeOverrides,
      title: tree.title,
    },
    treeSpecs: treeSpecs.map((row) => {
      const spec = (row || {}) as Record<string, unknown>;
      return {
        title: spec.title,
        allocatedNodeIds: spec.allocatedNodeIds,
        weaponSet1NodeIds: spec.weaponSet1NodeIds,
        weaponSet2NodeIds: spec.weaponSet2NodeIds,
        weaponSet3NodeIds: spec.weaponSet3NodeIds,
        masteryEffects: spec.masteryEffects,
        socketedJewels: spec.socketedJewels,
        attributeOverrides: spec.attributeOverrides,
        nodeOverrides: spec.nodeOverrides,
      };
    }),
    skills: skills.map((row) => {
      const g = row as {
        label?: string;
        enabled?: boolean;
        includeInFullDps?: boolean;
        slot?: string;
        weaponSets?: number[];
        source?: string;
        gems?: Array<Record<string, unknown>>;
      };
      return {
        label: g.label,
        enabled: g.enabled,
        includeInFullDps: g.includeInFullDps,
        slot: g.slot,
        weaponSets: g.weaponSets,
        source: g.source,
        gems: (g.gems || []).map((gem) => ({
          gemId: gem.gemId,
          nameSpec: gem.nameSpec,
          level: gem.level,
          quality: gem.quality,
          enabled: gem.enabled,
          count: gem.count,
          stageCount: gem.stageCount,
          skillPart: gem.skillPart,
          statSetIndex: gem.statSetIndex,
          skillMinion: gem.skillMinion,
          skillMinionSkill: gem.skillMinionSkill,
          fromItem: gem.fromItem,
        })),
      };
    }),
    skillSets: skillSets.map((row) => {
      const s = row as { title?: string; skills?: unknown[] };
      return { title: s.title, skills: s.skills };
    }),
    itemSets: itemSets.map((row) => {
      const s = row as { title?: string; equipped?: unknown; activeFlaskSlots?: unknown; weaponSet?: number };
      return { title: s.title, equipped: s.equipped, activeFlaskSlots: s.activeFlaskSlots, weaponSet: s.weaponSet };
    }),
    items: build.items,
    equipped: build.equipped,
    activeFlaskSlots: build.activeFlaskSlots,
    config: build.config,
    poe2Planner: build.poe2Planner,
  };
};

const exileValuerReportApply = async (seq: number, ok: boolean, error?: string): Promise<void> => {
  try {
    await fetch('/api/webpob/apply-result', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({
        seq,
        generation: readGeneration(),
        ok,
        error: ok ? '' : String(error || 'import/replace failed'),
        store: ok ? exileValuerExportStore() : null,
      }),
    });
  } catch {
    /* chat wait still times out if the hub never hears this */
  }
};

function readCalcDps(state: { calcReady?: boolean; calc?: { offence?: { fullDps?: number; totalDps?: number; hitDps?: number } } }): number {
  const off = state.calc?.offence;
  const dps = Number(off?.fullDps ?? off?.totalDps ?? off?.hitDps ?? 0);
  return Number.isFinite(dps) ? dps : 0;
}

type LiveCalcReport = {
  available: boolean;
  dps: number;
  life: number;
  energyShield: number;
  effectiveHP: number;
  fireRes: number;
  coldRes: number;
  lightningRes: number;
  chaosRes: number;
  armour: number;
  evasion: number;
  block: number;
  speed: number;
  cooldown: number;
  projectiles: number;
  hitDps: number;
  averageHit: number;
  hitChance: number;
  spirit: number;
  spiritUnreserved: number;
  str: number;
  dex: number;
  int: number;
  fireResOverCap: number;
  coldResOverCap: number;
  lightningResOverCap: number;
};

function finiteNum(...vals: unknown[]): number {
  for (const v of vals) {
    const n = Number(v);
    if (Number.isFinite(n)) return n;
  }
  return 0;
}

function readCalcStats(state: {
  calcReady?: boolean;
  calc?: {
    offence?: {
      fullDps?: number;
      totalDps?: number;
      hitDps?: number;
      speed?: number;
      attackRate?: number;
      castRate?: number;
      projectileCount?: number;
      projectiles?: number;
      averageHit?: number;
      hitChance?: number;
      effectiveCooldownSec?: number;
      skillCooldown?: number;
      cooldown?: number;
      speedBreakdownMeta?: { effectiveCooldownSec?: number };
    };
    defence?: Record<string, unknown>;
    spirit?: number;
    spiritUnreserved?: number;
    str?: number;
    dex?: number;
    int?: number;
    strength?: number;
    dexterity?: number;
    intelligence?: number;
    life?: number;
    energyShield?: number;
    effectiveHitPool?: number;
    fireResist?: number;
    coldResist?: number;
    lightningResist?: number;
    chaosResist?: number;
    armour?: number;
    evasion?: number;
    blockChance?: number;
  };
}): Omit<LiveCalcReport, 'available'> {
  const def = state.calc?.defence ?? {};
  const calc = state.calc ?? {};
  const off = calc.offence ?? {};
  const meta = off.speedBreakdownMeta ?? {};
  return {
    dps: readCalcDps(state),
    life: finiteNum(def.life, calc.life),
    energyShield: finiteNum(def.energyShield, calc.energyShield),
    effectiveHP: finiteNum(def.effectiveHitPool, def.totalEhp, calc.effectiveHitPool),
    fireRes: finiteNum(def.fireResist, def.fireRes, calc.fireResist),
    coldRes: finiteNum(def.coldResist, def.coldRes, calc.coldResist),
    lightningRes: finiteNum(def.lightningResist, def.lightningRes, calc.lightningResist),
    chaosRes: finiteNum(def.chaosResist, def.chaosRes, calc.chaosResist),
    armour: finiteNum(def.armour, calc.armour),
    evasion: finiteNum(def.evasion, calc.evasion),
    block: finiteNum(def.blockChance, def.block, calc.blockChance),
    speed: finiteNum(off.speed, off.attackRate, off.castRate),
    cooldown: finiteNum(off.effectiveCooldownSec, meta.effectiveCooldownSec, off.skillCooldown, off.cooldown),
    projectiles: finiteNum(off.projectileCount, off.projectiles),
    hitDps: finiteNum(off.hitDps),
    averageHit: finiteNum(off.averageHit),
    hitChance: finiteNum(off.hitChance, def.hitChance),
    spirit: finiteNum(def.spirit, calc.spirit),
    spiritUnreserved: finiteNum(def.spiritUnreserved, calc.spiritUnreserved),
    str: Math.round(finiteNum(def.str, def.strength, calc.str, calc.strength)),
    dex: Math.round(finiteNum(def.dex, def.dexterity, calc.dex, calc.dexterity)),
    int: Math.round(finiteNum(def.int, def.intelligence, calc.int, calc.intelligence)),
    fireResOverCap: finiteNum(def.fireResistOvercap, def.fireResistOverCap, calc.fireResistOvercap),
    coldResOverCap: finiteNum(def.coldResistOvercap, def.coldResistOverCap, calc.coldResistOvercap),
    lightningResOverCap: finiteNum(def.lightningResistOvercap, def.lightningResistOverCap, calc.lightningResistOvercap),
  };
}

const emptyCalc = (): LiveCalcReport => ({
  available: false,
  dps: 0,
  life: 0,
  energyShield: 0,
  effectiveHP: 0,
  fireRes: 0,
  coldRes: 0,
  lightningRes: 0,
  chaosRes: 0,
  armour: 0,
  evasion: 0,
  block: 0,
  speed: 0,
  cooldown: 0,
  projectiles: 0,
  hitDps: 0,
  averageHit: 0,
  hitChance: 0,
  spirit: 0,
  spiritUnreserved: 0,
  str: 0,
  dex: 0,
  int: 0,
  fireResOverCap: 0,
  coldResOverCap: 0,
  lightningResOverCap: 0,
});

const exileValuerWaitForCalc = async (): Promise<LiveCalcReport> => {
  const started = Date.now();
  while (Date.now() - started < 1200) {
    const st = useWebPobStore.getState() as unknown as { calcReady?: boolean };
    if (!st.calcReady) break;
    await new Promise((resolve) => window.setTimeout(resolve, 40));
  }
  const until = Date.now() + 6000;
  while (Date.now() < until) {
    const st = useWebPobStore.getState() as unknown as {
      calcReady?: boolean;
      dataLoading?: boolean;
      calc?: { offence?: { fullDps?: number; totalDps?: number; hitDps?: number }; defence?: Record<string, unknown> };
    };
    const stats = readCalcStats(st);
    if (st.calcReady && !st.dataLoading && Number.isFinite(stats.dps) && stats.dps >= 0) {
      return { available: true, ...stats };
    }
    await new Promise((resolve) => window.setTimeout(resolve, 80));
  }
  const st = useWebPobStore.getState() as unknown as {
    calcReady?: boolean;
    calc?: { offence?: { fullDps?: number; totalDps?: number; hitDps?: number }; defence?: Record<string, unknown> };
  };
  const stats = readCalcStats(st);
  if (st.calcReady && Number.isFinite(stats.dps) && stats.dps >= 0) {
    return { available: true, ...stats };
  }
  return emptyCalc();
};

const exileValuerReportCalc = async (seq: number): Promise<void> => {
  try {
    const calc = await exileValuerWaitForCalc();
    await fetch('/api/webpob/calc', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({
        seq,
        generation: readGeneration(),
        available: calc.available,
        dps: calc.dps,
        life: calc.life,
        energyShield: calc.energyShield,
        effectiveHP: calc.effectiveHP,
        fireRes: calc.fireRes,
        coldRes: calc.coldRes,
        lightningRes: calc.lightningRes,
        chaosRes: calc.chaosRes,
        armour: calc.armour,
        evasion: calc.evasion,
        block: calc.block,
        speed: calc.speed,
        cooldown: calc.cooldown,
        projectiles: calc.projectiles,
        hitDps: calc.hitDps,
        averageHit: calc.averageHit,
        hitChance: calc.hitChance,
        spirit: calc.spirit,
        spiritUnreserved: calc.spiritUnreserved,
        str: calc.str,
        dex: calc.dex,
        int: calc.int,
        fireResOverCap: calc.fireResOverCap,
        coldResOverCap: calc.coldResOverCap,
        lightningResOverCap: calc.lightningResOverCap,
      }),
    });
  } catch {
    /* description judgment still stands if the window has no number */
  }
};

let pollBusy = false;

const pollOnce = async (): Promise<void> => {
  if (pollBusy) return;
  pollBusy = true;
  let cmd: HostCommand | undefined;
  try {
    await waitUntilReady();
    let after = readAfterSeq();
    const gen = readGeneration();
    const resp = await fetch(
      '/api/webpob/pending?after=' +
        encodeURIComponent(String(after)) +
        '&generation=' +
        encodeURIComponent(String(gen)),
      {
        cache: 'no-store',
        headers: { Accept: 'application/json' },
      },
    );
    if (!resp.ok) return;
    const data = (await resp.json()) as {
      ok?: boolean;
      generation?: number;
      reset?: boolean;
      commands?: HostCommand[];
    };
    if (data.reset || (typeof data.generation === 'number' && data.generation !== gen)) {
      after = 0;
      writeAfterSeq(0);
      if (typeof data.generation === 'number') writeGeneration(data.generation);
    }
    const commands = Array.isArray(data.commands) ? data.commands : [];
    cmd = commands.find((c) => c && typeof c.seq === 'number' && c.seq > after);
    if (!cmd) {
      await exileValuerRefreshBanner(after);
      return;
    }
    await applyCommand(cmd);
    await exileValuerReportApply(cmd.seq, true);
    await exileValuerReportCalc(cmd.seq);
    writeAfterSeq(cmd.seq);
    await ack(cmd.seq);
  } catch (err) {
    console.warn('[exile-valuer] WebPoB host poll failed', err);
    if (cmd && typeof cmd.seq === 'number') {
      const message = err instanceof Error ? err.message : String(err);
      await exileValuerReportApply(cmd.seq, false, message);
      writeAfterSeq(cmd.seq);
    }
  } finally {
    pollBusy = false;
  }
};

export function installExileValuerHost(): void {
  if (!isLocalHostApp()) return;
  const w = window as unknown as {
    __exileValuerWebPoB?: {
      poll: () => Promise<void>;
      ready: boolean;
      exileValuerExportStore: typeof exileValuerExportStore;
      exileValuerReportApply: typeof exileValuerReportApply;
      exileValuerRefreshBanner: typeof exileValuerRefreshBanner;
    };
  };
  if (w.__exileValuerWebPoB?.ready) return;

  const boot = (): void => {
    injectChrome();
    injectChatDockScript();
    try {
      useWebPobStore.getState().setLocale('zh-TW');
    } catch {
      /* locale overlay may still be loading */
    }
    try {
      const st = useWebPobStore.getState() as { switchGame?: (game: string) => void };
      st.switchGame?.('poe2');
    } catch {
      /* PoE2 XML import still switches the game */
    }
  };
  if (document.body) boot();
  else document.addEventListener('DOMContentLoaded', boot, { once: true });

  w.__exileValuerWebPoB = {
    ready: true,
    poll: pollOnce,
    exileValuerExportStore,
    exileValuerReportApply,
    exileValuerRefreshBanner,
  };

  void pollOnce();
  window.setInterval(() => {
    void pollOnce();
  }, POLL_MS);
}
