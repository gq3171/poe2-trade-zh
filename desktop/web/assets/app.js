(() => {
  'use strict';

  if (!document.getElementById('webpob-live-keyframes')) {
    const kf = document.createElement('style');
    kf.id = 'webpob-live-keyframes';
    kf.textContent = '@keyframes webpob-live-pulse{0%{box-shadow:0 0 0 0 rgba(122,179,255,.55)}70%{box-shadow:0 0 0 8px rgba(122,179,255,0)}100%{box-shadow:0 0 0 0 rgba(122,179,255,0)}}';
    document.head.appendChild(kf);
  }

  const P = window.PoE2Parser;

  const RARITY_COLOR_V2 = {
    Unique: '#af6025',
    Rare: '#ffd97d',
    Magic: '#8888ff',
    Normal: '#e5e5e5',
    Currency: '#c8a45d',
    Gem: '#1ba29b',
  };

  const AI_PRESETS = {
    deepseek: { label: 'DeepSeek', baseURL: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
    openai: { label: 'OpenAI', baseURL: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
    xai: { label: 'Grok (xAI)', baseURL: 'https://api.x.ai/v1', model: 'grok-3-mini' },
    gemini: { label: 'Google Gemini', baseURL: 'https://generativelanguage.googleapis.com/v1beta/openai', model: 'gemini-2.5-flash' },
    qwen: { label: '通義千問 (Qwen)', baseURL: 'https://dashscope.aliyuncs.com/compatible-mode/v1', model: 'qwen-plus' },
    glm: { label: '智譜 GLM', baseURL: 'https://open.bigmodel.cn/api/paas/v4', model: 'glm-4-flash' },
    openrouter: { label: 'OpenRouter', baseURL: 'https://openrouter.ai/api/v1', model: 'openai/gpt-4o-mini' },
    ollama: { label: '本地 Ollama (免 Key)', baseURL: 'http://127.0.0.1:11434/v1', model: 'qwen2.5:7b' },
    custom: { label: '自訂中轉 / Custom', baseURL: '', model: '' },
    claude: { label: 'Claude (Anthropic)', baseURL: 'https://api.anthropic.com', model: 'claude-sonnet-4-5' },
    'claude-bedrock': { label: 'Claude（AWS Bedrock）', baseURL: '', model: 'anthropic.claude-sonnet-4-5-20250929-v1:0', region: 'us-west-2' },
    'claude-vertex': { label: 'Claude（Google Vertex）', baseURL: '', model: 'claude-sonnet-4-5@20250929', vertexRegion: 'us-east5' },
    azure: { label: 'Azure OpenAI', baseURL: 'https://YOUR_RESOURCE.openai.azure.com', model: 'gpt-4o-mini', apiVersion: '2024-06-01' },
    ark: { label: '火山方舟 / 豆包', baseURL: 'https://ark.cn-beijing.volces.com/api/v3', model: 'doubao-seed-1-6-250615', region: 'cn-beijing' },
    arkbot: { label: '火山方舟 Bot', baseURL: 'https://ark.cn-beijing.volces.com/api/v3', model: '', region: 'cn-beijing' },
    qianfan: { label: '百度千帆', baseURL: '', model: 'ernie-4.0-8k' },
  };

  const AI_FIELD_SETS = {
    baseURL: ['deepseek', 'openai', 'xai', 'gemini', 'qwen', 'glm', 'openrouter', 'ollama', 'custom', 'claude', 'azure', 'ark', 'arkbot'],
    apiKey: ['deepseek', 'openai', 'xai', 'gemini', 'qwen', 'glm', 'openrouter', 'ollama', 'custom', 'claude', 'azure', 'ark', 'arkbot'],
    accessKey: ['claude-bedrock', 'qianfan', 'ark', 'arkbot'],
    sessionToken: ['claude-bedrock'],
    region: ['claude-bedrock', 'ark', 'arkbot'],
    apiVersion: ['azure'],
    vertex: ['claude-vertex'],
  };

  const state = {
    item: null,
    league: P.DEFAULT_LEAGUE,
    leagues: [P.DEFAULT_LEAGUE, 'Hardcore Conquerors of Wraeclast', 'Standard', 'Hardcore'],
    status: 'securable',
    corruptedOnly: false,
    tolerance: 0.85,
    busy: false,
    result: null,
    error: null,
    cloudflareRequired: false,
    verifyReady: false,
    extensionConnected: false,
    ratesByLeague: {},
    mode: 'direct',
    hotkey: 'Ctrl+3',
    opacity: 93,
    aiProvider: 'deepseek',
    aiBaseURL: 'https://api.deepseek.com/v1',
    aiAPIKeyMasked: '',
    aiAPIKeyConfigured: false,
    aiModel: 'deepseek-chat',
    aiReasoningEffort: '',
    aiConfigured: false,
    aiAccessKeyMasked: '',
    aiAccessKeyConfigured: false,
    aiSecretKeyConfigured: false,
    aiSessionTokenConfigured: false,
    aiRegion: '',
    aiAPIVersion: '',
    aiVertexProject: '',
    aiVertexRegion: '',
    aiVertexJSONConfigured: false,
    aiBusy: false,
    aiAdvice: null,
    aiAutoSelected: false,
    aiVendorTrashHint: false,
    aiAutoSelectMods: true,
    aiSelectBusy: false,
    aiSelectReason: '',
    aiSelectLatency: 0,
    selectSeq: 0,
    selectAbort: null,
    aiError: null,
    decision: null,
    decisionError: null,
    relaxedNote: '',
    settingsOpen: false,
    arbWatchMinutes: 10,
    reqSeq: 0,
    appVersion: '3.4.21',
    webpob: { running: false, appliedSeq: 0, total: 0, currentTw: '', steps: [], noteTw: '', source: '', messages: [], reply: '', chat: false, done: false, sending: false, chatRunning: false, chatStartedAt: 0, chatStatusTw: '', chatRound: 0, chatActivity: [] },
    fbVerdict: '',
    fbActualPrice: '',
    fbSaving: false,
    fbSavedMsg: '',
    expData: null,
    expTrend: '',
  };

  function h(tag, attrs, ...children) {
    const el = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v == null || v === false) continue;
        if (k === 'class') el.className = v;
        else if (k === 'style') el.setAttribute('style', v);
        else if (k === 'checked' || k === 'disabled' || k === 'selected' || k === 'open') el[k] = !!v;
        else if (k === 'value') el.value = v;
        else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2).toLowerCase(), v);
        else el.setAttribute(k, String(v));
      }
    }
    for (const c of children.flat()) {
      if (c == null || c === false) continue;
      el.append(typeof c === 'string' || typeof c === 'number' ? document.createTextNode(String(c)) : c);
    }
    return el;
  }

  function fmtNum(v) {
    const n = Number(v);
    if (!Number.isFinite(n)) return String(v == null ? '' : v);
    return Number.isInteger(n) ? String(n) : String(Math.round(n * 100) / 100);
  }

  function fmtAge(iso) {
    if (!iso) return '';
    const diff = Math.max(0, Math.floor((Date.now() - Date.parse(iso)) / 1000));
    if (Number.isNaN(diff)) return '';
    if (diff < 60) return '剛剛';
    if (diff < 3600) return Math.floor(diff / 60) + '分鐘前';
    if (diff < 86400) return Math.floor(diff / 3600) + '小時前';
    return Math.floor(diff / 86400) + '天前';
  }

  let toastTimer = null;
  function showOverlayToast(text, isError) {
    let el = document.getElementById('overlay-toast');
    if (!el) {
      el = document.createElement('div');
      el.id = 'overlay-toast';
      document.body.appendChild(el);
    }
    el.className = 'overlay-toast' + (isError ? ' err' : '');
    el.textContent = text;
    el.style.display = 'block';
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { el.style.display = 'none'; }, 3800);
  }

  async function hostAction(action, body) {
    const resp = await fetch('/api/window/' + action, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
      body: JSON.stringify(body || {}),
    });
    if (!resp.ok) throw new Error('HTTP ' + resp.status);
    return resp.json().catch(() => ({ ok: true }));
  }

  function hideOverlay() {
    hostAction('hide').catch(() => {});
  }

  function openVerifyWindow() {
    hostAction('open-auth').catch((err) => showOverlayToast('開啟驗證視窗失敗：' + err.message, true));
  }

  function openWebPoBWindow() {
    fetch('/api/webpob/open', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: '{}',
    }).then((resp) => {
      if (!resp.ok) throw new Error('HTTP ' + resp.status);
      return resp.json().catch(() => ({ ok: true }));
    }).catch((err) => showOverlayToast('開啟本機配裝視窗失敗：' + err.message, true));
  }

  function startWebPoBDemo() {
    fetch('/api/webpob/demo', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ delayMs: 1400 }),
    }).then((resp) => {
      if (!resp.ok) throw new Error('HTTP ' + resp.status);
      return resp.json();
    }).then((data) => {
      showOverlayToast('固定示範腳本開始（不是 Agent）', false);
      pollWebPoBSession();
      return data;
    }).catch((err) => showOverlayToast('啟動示範腳本失敗：' + err.message, true));
  }

  function webpobAgentBusy() {
    const wp = state.webpob || {};
    return !!(wp.chatRunning || wp.sending);
  }

  function updateWebPoBComposeLock() {
    const busy = webpobAgentBusy();
    const btn = document.getElementById('webpob-chat-send');
    const ta = document.getElementById('webpob-chat-input');
    if (btn) btn.disabled = busy;
    if (ta) ta.disabled = busy;
  }

  function sendWebPoBChat() {
    if (webpobAgentBusy()) return;
    const input = document.getElementById('webpob-chat-input');
    const importEl = document.getElementById('webpob-import');
    const message = input && 'value' in input ? String(input.value || '').trim() : '';
    const xml = importEl && 'value' in importEl ? String(importEl.value || '').trim() : '';
    if (!message) {
      showOverlayToast('請先說你想玩的配裝', true);
      return;
    }
    if (input) input.value = '';
    const pending = (state.webpob.messages || []).concat([{ role: 'user', text: message }]);
    state.webpob.messages = pending;
    state.webpob.chat = true;
    state.webpob.sending = true;
    state.webpob.chatRunning = true;
    state.webpob.chatStartedAt = Date.now();
    state.webpob.chatStatusTw = '正在思考流派方向…';
    state.webpob.chatActivity = ['正在思考流派方向…'];
    const log = document.getElementById('webpob-chat-log');
    if (log) renderWebPoBChat(log);
    const live = document.getElementById('webpob-chat-live');
    if (live) renderWebPoBLive(live);
    updateWebPoBComposeLock();
    pollWebPoBSession();
    fetch('/api/webpob/chat', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ message, xml }),
    }).then((resp) => {
      if (!resp.ok) {
        return resp.json().catch(() => ({})).then((errBody) => {
          const msg = errBody && errBody.error && errBody.error.message ? errBody.error.message : ('HTTP ' + resp.status);
          throw new Error(msg);
        });
      }
      return resp.json();
    }).then((data) => {
      if (data && Array.isArray(data.messages)) state.webpob.messages = data.messages;
      if (data && data.reply) state.webpob.reply = data.reply;
      state.webpob.chat = true;
      state.webpob.done = !!data.done;
      const host = document.getElementById('webpob-chat-log');
      if (host) renderWebPoBChat(host);
      pollWebPoBSession();
      return data;
    }).catch((err) => {
      showOverlayToast('配裝失敗：' + err.message, true);
      pollWebPoBSession();
    }).finally(() => {
      state.webpob.sending = false;
      updateWebPoBComposeLock();
      const live = document.getElementById('webpob-chat-live');
      if (live) renderWebPoBLive(live);
    });
  }

  let webpobPollTimer = 0;
  function pollWebPoBSession() {
    fetch('/api/webpob/session', { cache: 'no-store', headers: { Accept: 'application/json' } })
      .then((resp) => resp.json())
      .then((data) => {
        if (!data || !data.ok) return;
        const sending = !!(state.webpob && state.webpob.sending);
        state.webpob = {
          running: !!data.running,
          appliedSeq: data.appliedSeq || 0,
          total: data.total || 0,
          currentTw: data.currentTw || '',
          steps: Array.isArray(data.steps) ? data.steps : [],
          noteTw: data.noteTw || '',
          source: data.source || '',
          messages: Array.isArray(data.messages) && data.messages.length ? data.messages : (state.webpob.messages || []),
          reply: data.reply || '',
          chat: !!data.chat,
          done: !!data.done,
          sending: sending,
          chatRunning: !!data.chatRunning,
          chatStartedAt: data.chatStartedAt || (state.webpob && state.webpob.chatStartedAt) || 0,
          chatStatusTw: data.chatStatusTw || '',
          chatRound: data.chatRound || 0,
          chatActivity: Array.isArray(data.chatActivity) ? data.chatActivity : [],
        };
        const card = document.getElementById('webpob-progress');
        if (card) renderWebPoBProgress(card);
        const log = document.getElementById('webpob-chat-log');
        if (log) renderWebPoBChat(log);
        const live = document.getElementById('webpob-chat-live');
        if (live) renderWebPoBLive(live);
        updateWebPoBComposeLock();
        if (state.webpob.chatRunning || state.webpob.sending || state.webpob.running || (state.webpob.appliedSeq > 0 && state.webpob.appliedSeq < state.webpob.total)) {
          clearTimeout(webpobPollTimer);
          webpobPollTimer = setTimeout(pollWebPoBSession, 500);
        }
      })
      .catch(() => {
        if (state.webpob && (state.webpob.chatRunning || state.webpob.sending)) {
          clearTimeout(webpobPollTimer);
          webpobPollTimer = setTimeout(pollWebPoBSession, 500);
        }
      });
  }

  function renderWebPoBLive(host) {
    const wp = state.webpob || {};
    const running = !!(wp.chatRunning || wp.sending);
    if (!running) {
      host.replaceChildren();
      host.classList.remove('active');
      return;
    }
    host.classList.add('active');
    const started = Number(wp.chatStartedAt) || Date.now();
    const elapsed = Math.max(0, Math.floor((Date.now() - started) / 1000));
    const activity = Array.isArray(wp.chatActivity) ? wp.chatActivity : [];
    host.replaceChildren(
      h('div', { class: 'webpob-live-row' },
        h('span', { class: 'webpob-live-dot', 'aria-hidden': 'true' }),
        h('span', { class: 'webpob-live-status' }, wp.chatStatusTw || '正在思考流派方向…'),
        h('span', { class: 'webpob-live-elapsed' }, elapsed + ' 秒'),
      ),
      activity.length ? h('ul', { class: 'webpob-live-activity' },
        ...activity.map((line) => h('li', {}, line)),
      ) : null,
    );
  }

  function renderWebPoBChat(host) {
    const messages = (state.webpob && state.webpob.messages) || [];
    if (!messages.length) {
      host.replaceChildren(
        h('div', { class: 'webpob-chat-empty' }, '直接說你想玩的 BD。沒配置 AI 時會告訴你：這個功能需要 AI 支援。請先在設定中配置 AI。'),
      );
      return;
    }
    host.replaceChildren(
      ...messages.map((m) => h('div', { class: 'webpob-msg ' + (m.role === 'user' ? 'user' : 'agent') },
        h('div', { class: 'webpob-msg-role' }, m.role === 'user' ? '你' : 'Agent'),
        h('div', { class: 'webpob-msg-text' }, m.text || ''),
      )),
    );
    host.scrollTop = host.scrollHeight;
  }

  function renderWebPoBProgress(host) {
    const wp = state.webpob || {};
    if (wp.chat || (wp.messages || []).length) {
      host.replaceChildren();
      return;
    }
    const steps = wp.steps || [];
    host.replaceChildren(
      h('div', { class: 'webpob-kicker' }, wp.source === 'demo' ? '本機配裝視窗 · 固定示範腳本（不是 Agent）' : wp.source === 'mcp' ? '本機配裝視窗 · Agent 已在聊天裡做好這一套' : wp.source === 'agent' ? '本機配裝視窗 · Agent 已做好這一套' : '本機配裝視窗'),
      wp.currentTw ? h('div', { class: 'webpob-current' }, '目前：' + wp.currentTw) : null,
      wp.source === 'demo' ? h('ol', { class: 'webpob-steps' },
        ...steps.map((s) => h('li', { class: s.applied ? 'done' : (s.seq === (wp.appliedSeq || 0) + 1 ? 'now' : '') }, s.titleTw || ('步驟 ' + s.seq))),
      ) : null,
      wp.noteTw ? h('div', { class: 'webpob-note' }, wp.noteTw) : null,
    );
  }

  function openExternal(url) {
    const clean = String(url || '').trim();
    if (!/^https:\/\//i.test(clean)) return;
    hostAction('open-url', { url: clean }).catch(() => {
      if (/^https:\/\//i.test(clean)) window.open(clean, '_blank', 'noopener,noreferrer');
    });
  }

  function updateVerifyButtonVisibility() {
    // Hide header/in-page verify CTAs only when the saved WebView2 session is
    // actually usable (probe or a real Trade2 call succeeded) and this check is
    // not blocked by Cloudflare. mode==='webview' only means the fetch bridge
    // exists — a Cloudflare interstitial also completes navigation (v3.1.6 10:29).
    // A linked extension must not hide these controls by itself (v3.1.5).
    const hide = !!state.verifyReady && !state.cloudflareRequired;
    document.querySelectorAll('#btn-verify, .verify-action').forEach((el) => {
      el.style.display = hide ? 'none' : '';
    });
  }

  function applyAppVersion(v) {
    const ver = String(v || '').trim().replace(/^v/i, '');
    if (!ver) return;
    state.appVersion = ver;
    const pill = document.querySelector('.ver-pill');
    if (pill) pill.textContent = 'v' + ver;
    document.title = '流亡估價師 v' + ver;
    updateStatusDot();
  }

  function updateStatusDot() {
    const dot = document.getElementById('status-dot');
    const modeEl = document.getElementById('footer-mode');
    const hkEl = document.getElementById('footer-hotkey');
    const extConnected = !!(state.extensionConnected || state.mode === 'extension');
    if (dot) dot.className = 'brand-dot' + (state.cloudflareRequired ? ' cf' : '');
    updateVerifyButtonVisibility();
    if (hkEl) hkEl.textContent = '熱鍵 ' + (state.hotkey || 'Ctrl+3');
    if (modeEl) {
      if (extConnected) {
        modeEl.textContent = 'v' + state.appVersion + ' · 擴充連動';
      } else if (state.verifyReady) {
        modeEl.textContent = 'v' + state.appVersion + ' · 驗證已連線';
      } else {
        modeEl.textContent = 'v' + state.appVersion;
      }
    }
  }

  function applyHotkeyLabel(name) {
    const presets = ['Ctrl+3', 'F2', 'F3', 'F4', '3', 'Ctrl+D'];
    if (!presets.includes(name)) name = 'Ctrl+3';
    state.hotkey = name;
    const sel = document.getElementById('setting-hotkey');
    if (sel && sel.value !== name) sel.value = name;
    updateStatusDot();
    if (!state.item) render();
  }

  function syncSettingsForm() {
    const hk = document.getElementById('setting-hotkey');
    const op = document.getElementById('setting-opacity');
    const opVal = document.getElementById('setting-opacity-val');
    const prov = document.getElementById('setting-ai-provider');
    const base = document.getElementById('setting-ai-baseurl');
    const key = document.getElementById('setting-ai-key');
    const mod = document.getElementById('setting-ai-model');

    if (hk) hk.value = state.hotkey || 'Ctrl+3';
    if (op) op.value = String(state.opacity || 93);
    if (opVal) opVal.textContent = (state.opacity || 93) + '%';
    if (prov) prov.value = AI_PRESETS[state.aiProvider] ? state.aiProvider : 'custom';
    if (base) base.value = state.aiBaseURL || '';
    if (key) {
      key.value = '';
      key.placeholder = state.aiAPIKeyConfigured
        ? ('已設定（' + (state.aiAPIKeyMasked || '****') + '），留空表示維持原 Key')
        : 'sk-...';
    }
    if (mod) mod.value = state.aiModel || '';
    const effort = document.getElementById('setting-ai-reasoning-effort');
    if (effort) effort.value = state.aiReasoningEffort || '';
    const access = document.getElementById('setting-ai-access-key');
    const secret = document.getElementById('setting-ai-secret-key');
    const session = document.getElementById('setting-ai-session-token');
    const region = document.getElementById('setting-ai-region');
    const apiVer = document.getElementById('setting-ai-api-version');
    const vProj = document.getElementById('setting-ai-vertex-project');
    const vReg = document.getElementById('setting-ai-vertex-region');
    const vJSON = document.getElementById('setting-ai-vertex-json');
    if (access) {
      access.value = '';
      access.placeholder = state.aiAccessKeyConfigured
        ? ('已設定（' + (state.aiAccessKeyMasked || '****') + '），留空表示維持原值')
        : 'Access Key';
    }
    if (secret) {
      secret.value = '';
      secret.placeholder = state.aiSecretKeyConfigured ? '已設定，留空表示維持原值' : 'Secret Key';
    }
    if (session) {
      session.value = '';
      session.placeholder = state.aiSessionTokenConfigured ? '已設定，留空表示維持原值' : '暫時憑證時才需要';
    }
    if (region) region.value = state.aiRegion || '';
    if (apiVer) apiVer.value = state.aiAPIVersion || '';
    if (vProj) vProj.value = state.aiVertexProject || '';
    if (vReg) vReg.value = state.aiVertexRegion || '';
    if (vJSON) {
      vJSON.value = '';
      vJSON.placeholder = state.aiVertexJSONConfigured ? '已設定服務帳戶 JSON，留空表示維持原值' : '貼上服務帳戶 JSON，留空維持原設定';
    }
    syncAIProviderFields(prov ? prov.value : state.aiProvider);
    const autoSel = document.getElementById('setting-ai-autoselect');
    if (autoSel) autoSel.checked = state.aiAutoSelectMods !== false;
    const watchInp = document.getElementById('setting-arb-watch');
    const watchVal = document.getElementById('setting-arb-watch-val');
    const watchMins = clampArbWatchMinutes(state.arbWatchMinutes);
    if (watchInp) watchInp.value = String(watchMins);
    if (watchVal) watchVal.textContent = watchMins + ' 分鐘';
  }

  function showAIRow(id, on) {
    const el = document.getElementById(id);
    if (el) el.style.display = on ? '' : 'none';
  }

  function syncAIProviderFields(provider) {
    const p = provider || 'custom';
    const has = (set) => (AI_FIELD_SETS[set] || []).indexOf(p) >= 0;
    showAIRow('setting-ai-baseurl-row', has('baseURL'));
    showAIRow('setting-ai-key-row', has('apiKey'));
    showAIRow('setting-ai-access-row', has('accessKey'));
    showAIRow('setting-ai-secret-row', has('accessKey'));
    showAIRow('setting-ai-session-row', has('sessionToken'));
    showAIRow('setting-ai-region-row', has('region'));
    showAIRow('setting-ai-apiversion-row', has('apiVersion'));
    showAIRow('setting-ai-vertex-project-row', has('vertex'));
    showAIRow('setting-ai-vertex-region-row', has('vertex'));
    showAIRow('setting-ai-vertex-json-row', has('vertex'));
    const accessLabel = document.getElementById('setting-ai-access-label');
    const secretLabel = document.getElementById('setting-ai-secret-label');
    if (p === 'claude-bedrock') {
      if (accessLabel) accessLabel.textContent = 'AWS Access Key';
      if (secretLabel) secretLabel.textContent = 'AWS Secret Access Key';
    } else if (p === 'qianfan') {
      if (accessLabel) accessLabel.textContent = '百度千帆 Access Key';
      if (secretLabel) secretLabel.textContent = '百度千帆 Secret Key';
    } else {
      if (accessLabel) accessLabel.textContent = 'Access Key';
      if (secretLabel) secretLabel.textContent = 'Secret Key';
    }
  }

  function clampArbWatchMinutes(n) {
    const v = parseInt(n, 10);
    if (!Number.isFinite(v) || v <= 0) return 10;
    if (v < 5) return 5;
    return v;
  }

  function pushArbWatchMinutes(mins) {
    const n = clampArbWatchMinutes(mins);
    state.arbWatchMinutes = n;
    window.__POE2_ARB_WATCH_MINUTES__ = n;
    if (typeof window.__POE2_SET_ARB_WATCH_MINUTES__ === 'function') {
      window.__POE2_SET_ARB_WATCH_MINUTES__(n);
    }
  }

  function setSettingsStatus(msg, isErr) {
    const el = document.getElementById('settings-status');
    if (!el) return;
    if (!msg) {
      el.style.display = 'none';
      return;
    }
    el.textContent = msg;
    el.className = 'settings-status ' + (isErr ? 'err' : 'ok');
    el.style.display = 'block';
  }

  function openSettingsDrawer(opts) {
    opts = opts || {};
    state.settingsOpen = true;
    syncSettingsForm();
    loadExperience();
    const drawer = document.getElementById('settings-drawer');
    const bd = document.getElementById('settings-backdrop');
    const hint = document.getElementById('settings-ai-hint');
    if (drawer) {
      drawer.classList.add('open');
      drawer.setAttribute('aria-hidden', 'false');
    }
    if (bd) bd.classList.add('open');
    if (hint) {
      if (opts.hint) {
        hint.textContent = opts.hint;
        hint.style.display = 'block';
      } else {
        hint.style.display = 'none';
      }
    }
    if (opts.focusAI) {
      const sec = document.getElementById('settings-ai-section');
      if (sec) sec.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }

  function closeSettingsDrawer() {
    state.settingsOpen = false;
    const drawer = document.getElementById('settings-drawer');
    const bd = document.getElementById('settings-backdrop');
    if (drawer) {
      drawer.classList.remove('open');
      drawer.setAttribute('aria-hidden', 'true');
    }
    if (bd) bd.classList.remove('open');
  }

  async function loadConfig() {
    try {
      const resp = await fetch('/api/config', { cache: 'no-store' });
      const data = await resp.json();
      if (data && data.ok) {
        state.hotkey = data.hotkey || 'Ctrl+3';
        state.opacity = data.opacity || 93;
        state.aiProvider = data.aiProvider || 'deepseek';
        state.aiBaseURL = data.aiBaseURL || '';
        state.aiAPIKeyMasked = data.aiAPIKeyMasked || '';
        state.aiAPIKeyConfigured = !!data.aiAPIKeyConfigured;
        state.aiModel = data.aiModel || '';
        if (typeof data.aiReasoningEffort === 'string') state.aiReasoningEffort = data.aiReasoningEffort;
        state.aiConfigured = !!data.aiConfigured;
        state.aiAccessKeyMasked = data.aiAccessKeyMasked || '';
        state.aiAccessKeyConfigured = !!data.aiAccessKeyConfigured;
        state.aiSecretKeyConfigured = !!data.aiSecretKeyConfigured;
        state.aiSessionTokenConfigured = !!data.aiSessionTokenConfigured;
        state.aiRegion = data.aiRegion || '';
        state.aiAPIVersion = data.aiAPIVersion || '';
        state.aiVertexProject = data.aiVertexProject || '';
        state.aiVertexRegion = data.aiVertexRegion || '';
        state.aiVertexJSONConfigured = !!data.aiVertexJSONConfigured;
        if (typeof data.aiAutoSelectMods === 'boolean') state.aiAutoSelectMods = data.aiAutoSelectMods;
        if (typeof data.aiAutoSelectMods === 'boolean') state.aiAutoSelectMods = data.aiAutoSelectMods;
        if (typeof data.arbWatchMinutes === 'number') pushArbWatchMinutes(data.arbWatchMinutes);
        if (typeof data.poeLogPath === 'string') {
          const logInp = document.getElementById('setting-poe-log');
          if (logInp && !logInp.value) logInp.value = data.poeLogPath;
        }
        if (data.version) applyAppVersion(data.version);
        syncSettingsForm();
        updateStatusDot();
        if (!state.item) render();
      }
    } catch (_) { /* ignore */ }
  }

  async function loadLeagues() {
    try {
      const resp = await fetch('/api/trade2/data/leagues', { cache: 'no-store' });
      const data = await resp.json().catch(() => null);
      if (resp.status === 403 && data && data.cloudflareRequired) {
        state.cloudflareRequired = true;
        updateStatusDot();
        if (state.item) render();
        return;
      }
      if (!resp.ok || !data) return;
      const ids = (data.result || []).filter((l) => l.realm === 'poe2').map((l) => l.id);
      if (ids.length) {
        state.leagues = ids;
        if (!ids.includes(state.league)) {
          state.league = ids.find((id) => id === P.DEFAULT_LEAGUE) || ids[0];
        }
        if (state.item) render();
      }
    } catch (_) { /* ignore */ }
  }

  async function refreshStatusAndLeagues() {
    try {
      const st = await fetch('/api/status', { cache: 'no-store' }).then((r) => r.json());
      if (st && st.ok) {
        state.verifyReady = !!st.verifyReady;
        state.extensionConnected = !!st.extensionConnected;
        state.mode = st.mode || 'direct';
        if (st.hotkey) state.hotkey = st.hotkey;
        if (st.opacity) state.opacity = st.opacity;
        if (typeof st.aiConfigured === 'boolean') state.aiConfigured = st.aiConfigured;
        if (st.version) applyAppVersion(st.version);
        updateStatusDot();
      }
    } catch (_) { /* ignore */ }
    await loadLeagues();
  }

  function applyToleranceToMods(tol) {
    state.tolerance = tol;
    if (!state.item || !Array.isArray(state.item.mods)) return;
    for (const m of state.item.mods) {
      if (m.value == null) continue;
      if (m.value > 0) {
        m.min = P.computeModMin(m, tol);
      } else if (m.value < 0) {
        m.max = P.isExactValueMod(m) || tol >= 1 ? m.value : Math.ceil(m.value * tol);
      }
    }
    render();
  }

  function applyQuickSelect(mode) {
    if (!state.item || !Array.isArray(state.item.mods)) return;
    const mods = state.item.mods;
    if (mode === 'clear') {
      for (const m of mods) m.checked = false;
    } else if (mode === 'all') {
      for (const m of mods) {
        if (m.statId && m.group !== 'skill' && !m.groupMismatch) m.checked = true;
      }
    } else if (mode === 'core') {
      for (const m of mods) m.checked = false;
      const eligible = mods.filter((m) => m.statId && m.group !== 'skill' && m.group !== 'rune' && m.tagGroup !== 'rune' && !m.groupMismatch);
      let count = 0;
      for (const m of eligible) {
        if (P.isSkillLevelMod(m)) { m.checked = true; count++; }
      }
      for (const m of eligible) {
        if (count >= 5) break;
        if (!m.checked && P.isCoreMod(m)) { m.checked = true; count++; }
      }
      if (count === 0) {
        for (const m of eligible.slice(0, 4)) m.checked = true;
      }
    }
    render();
  }

  function buildPasteDetails(openByDefault) {
    const ta = h('textarea', { placeholder: '在遊戲中將滑鼠移到裝備上按 Ctrl+C，然後貼到這裡（或直接按 Ctrl+V）' });
    const det = h('details', { class: 'paste-box', open: !!openByDefault },
      h('summary', {}, '手動貼上 Ctrl+C 裝備文字（免進遊戲也可測試）'),
      ta,
      h('div', { style: 'margin-top:6px;display:flex;gap:8px;' },
        h('button', { class: 'btn primary', type: 'button', onclick: () => loadItemText(ta.value, true) }, '解析並查價'),
        h('button', { class: 'btn', type: 'button', onclick: () => { ta.value = ''; } }, '清空'),
      ),
    );
    return det;
  }

  function renderWelcome() {
    const body = document.getElementById('main-body');
    const nodes = [];
    if (state.error) nodes.push(h('div', { class: 'err-box' }, state.error));
    nodes.push(
      h('div', { class: 'item-card' },
        h('div', { class: 'item-name', style: 'color:#ebd08c' }, '流亡估價師 — PoE2 智能查價'),
        h('div', { class: 'item-base' }, '系統托盤駐留中 · 支援繁體／簡體／英文裝備 · AI 最佳掛價分析'),
        h('div', { class: 'badge-row' },
          h('span', { class: 'badge prop' }, '熱鍵 ' + (state.hotkey || 'Ctrl+3')),
          h('span', { class: 'badge' }, '1.0 官方繁中詞庫'),
          h('span', { class: 'badge' }, '技能等級精確保護'),
        ),
      ),
      h('div', { class: 'welcome-card' },
        h('div', { class: 'welcome-title' }, '快速使用說明'),
        h('ul', { class: 'welcome-list' },
          h('li', {}, '將《流亡黯道 2》顯示模式設為「', h('b', {}, '無邊框視窗'), '」，在裝備上按 ', h('kbd', {}, state.hotkey || 'Ctrl+3'), ' 即刻彈出查價浮窗。'),
          h('li', {}, '技能等級（如 ', h('b', {}, '+5 全部法術技能等級'), '）與斷層詞綴自動鎖定 ', h('b', {}, '100% 精確值'), '，不會被 85% 縮放降級。'),
          h('li', {}, '查價完成後會自動給出 ', h('b', {}, '唯一執行決策'), '（掛單價／丟商店／先不要掛）。不必自己對最低價、中位數或三檔 AI 價做判斷。'),
          h('li', {}, '按 ', h('kbd', {}, 'Esc'), ' 關閉並將焦點還回遊戲；點右上 ', h('kbd', {}, '⚙️'), ' 可自訂熱鍵、透明度與 AI 模型。'),
        ),
        h('div', { class: 'quick-actions' },
          h('button', {
            class: 'btn primary',
            type: 'button',
            onclick: () => hostAction('check-clipboard').catch((err) => showOverlayToast('讀取剪貼簿失敗：' + err.message, true)),
          }, '📋 立即用剪貼簿查價'),
          h('button', { class: 'btn verify-action', type: 'button', onclick: openVerifyWindow }, '🔐 驗證／登入國際服市集'),
          h('button', { class: 'btn', type: 'button', onclick: () => openSettingsDrawer() }, '⚙️ 開啟設定'),
        ),
      ),
      h('div', { class: 'welcome-card webpob-card' },
        h('div', { class: 'welcome-title' }, '📖 本機配裝'),
        h('ul', { class: 'welcome-list' },
          h('li', {}, '在本機打開配裝畫面（不是 ', h('b', {}, 'webpob.pages.dev'), '）。本程式不是 WebPoB 官方產品。'),
          h('li', {}, '跟研究大師聊天就能做出一套 BD。你說想玩什麼，它用自己的判斷回你。沒配置 AI 時會告訴你：這個功能需要 AI 支援。請先在設定中配置 AI。'),
          h('li', {}, '說「我想做一套炸裂的bd」就新開一套。說「天賦加點有點不對」就只改天賦（指哪打哪）。接著聊就能改。'),
          h('li', {}, '「固定示範腳本」只用來驗證視窗會更新，不是 Agent。'),
        ),
        h('div', { id: 'webpob-chat-log', class: 'webpob-chat-log' }),
        h('div', { id: 'webpob-chat-live', class: 'webpob-live' }),
        h('div', { class: 'webpob-chat-compose' },
          h('textarea', {
            id: 'webpob-chat-input',
            rows: '2',
            placeholder: '說說你想玩的配裝，例如：幫我做個能打圖的電球',
            autocomplete: 'off',
            onkeydown: (ev) => {
              if (ev.key === 'Enter' && !ev.shiftKey) {
                ev.preventDefault();
                sendWebPoBChat();
              }
            },
          }),
          h('button', { id: 'webpob-chat-send', class: 'btn primary', type: 'button', onclick: sendWebPoBChat }, '發送'),
        ),
        h('details', { class: 'webpob-import-details' },
          h('summary', {}, '既有配裝（可選，XML 或分享碼）'),
          h('textarea', {
            id: 'webpob-import',
            rows: '2',
            placeholder: '空白則從本機空白 PoE2 配裝開始',
          }),
        ),
        h('div', { class: 'quick-actions' },
          h('button', { class: 'btn', type: 'button', onclick: openWebPoBWindow }, '📖 開啟本機配裝視窗'),
          h('button', { class: 'btn', type: 'button', onclick: startWebPoBDemo }, '固定示範腳本'),
        ),
        h('div', { id: 'webpob-progress', class: 'webpob-progress' }),
      ),
      buildPasteDetails(false),
    );
    body.replaceChildren(...nodes.filter(Boolean));
    updateVerifyButtonVisibility();
    const progress = document.getElementById('webpob-progress');
    if (progress && ((state.webpob.steps || []).length || state.webpob.source === 'demo')) renderWebPoBProgress(progress);
    const chatLog = document.getElementById('webpob-chat-log');
    if (chatLog) renderWebPoBChat(chatLog);
    const live = document.getElementById('webpob-chat-live');
    if (live) renderWebPoBLive(live);
    updateWebPoBComposeLock();
  }


  function liquidityBadgeText(level) {
    switch (level) {
      case 'high': return '流動性：高（好出手）';
      case 'medium': return '流動性：中';
      case 'low': return '流動性：偏低';
      case 'illiquid': return '⚠️ 有價無市';
      default: return '';
    }
  }

  function renderEconomicsRow(adv) {
    if (!adv || adv.vendorTrash || adv.noComps) return null;
    const quick = String(adv.quickSellPrice || '').trim();
    const patient = String(adv.patientPrice || '').trim();
    const liq = liquidityBadgeText(adv.liquidity);
    const strat = String(adv.sellStrategy || '').trim();
    if (!quick && !patient) return null;
    return h('div', { class: 'ai-econ' },
      h('div', { class: 'ai-econ-pills' },
        quick ? h('span', { class: 'econ-pill quick' }, h('span', { class: 'econ-label' }, '⚡ 快出價：'), h('span', { class: 'econ-val' }, quick)) : null,
        patient ? h('span', { class: 'econ-pill patient' }, h('span', { class: 'econ-label' }, '⏳ 耐心價：'), h('span', { class: 'econ-val' }, patient)) : null,
        liq ? h('span', { class: 'econ-liq liq-' + adv.liquidity }, liq) : null,
      ),
      strat ? h('div', { class: 'ai-econ-strategy' }, '📌 ' + strat) : null,
    );
  }

  function metaSourceLabel(src) {
    switch (String(src || '').toLowerCase()) {
      case 'bilibili': return 'B站';
      case 'caimogu': return '踩蘑菇';
      case 'bing': return 'Bing';
      case 'youtube': return 'YT';
      default: return src || '來源';
    }
  }

  function renderMetaSpikeBlock(adv) {
    const ms = adv && adv.metaSpike;
    if (!ms || (!ms.isSpiking && !ms.cause && !(Array.isArray(ms.sources) && ms.sources.length))) return null;
    const pct = Number(ms.change7dPct || 0);
    const pctText = pct ? ((pct > 0 ? '+' : '') + Math.round(pct) + '% (7d)') : '';
    const timing = String(ms.timingAdvice || '').trim();
    const timingCls = timing.includes('快出') ? 'fast' : (timing.includes('耐心') || timing.includes('剛需') ? 'hold' : 'watch');
    const srcs = Array.isArray(ms.sources) ? ms.sources.slice(0, 3) : [];
    return h('div', { class: 'ai-spike', id: 'ai-meta-spike' },
      h('div', { class: 'ai-spike-head' },
        h('span', { class: 'ai-spike-title' }, '🔥 異動溯源'),
        pctText ? h('span', { class: 'ai-spike-pct' }, pctText) : null,
        timing ? h('span', { class: 'ai-spike-timing ' + timingCls }, timing) : null,
      ),
      ms.cause ? h('div', { class: 'ai-spike-cause' }, ms.cause) : null,
      srcs.length ? h('div', { class: 'ai-spike-sources' },
        srcs.map((s) => h('button', {
          class: 'ai-spike-link',
          type: 'button',
          title: s.title || s.url,
          onclick: () => openExternal(s.url),
        }, '↗ [' + metaSourceLabel(s.source) + '] ' + (s.title || s.url))),
      ) : null,
    );
  }

  function copyPriceDecision(d) {
    if (!d) return;
    const lines = [d.actionTw, d.titleTw, d.summaryTw].filter(Boolean);
    if (d.listPrice) lines.push('執行價：' + d.listPrice);
    if (Array.isArray(d.steps)) d.steps.forEach((s) => lines.push('· ' + s));
    const text = lines.join('\n');
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).catch(() => {});
    }
  }

  function priceDecisionActionClass(action) {
    switch (String(action || '')) {
      case 'list': return 'action-list';
      case 'improve': return 'action-improve';
      case 'craft_base': return 'action-craft_base';
      case 'vendor': return 'action-vendor';
      case 'wait': return 'action-wait';
      default: return 'action-no_quote';
    }
  }

  function renderPriceDecision() {
    const d = state.decision;
    if (state.busy && !d) return h('div', { class: 'status-line', id: 'price-decision-loading' }, '⏳ 正在查價並產生執行決策…');
    if (!d || !d.ok) {
      if (state.decisionError) return h('div', { class: 'err-box' }, '決策失敗：' + state.decisionError);
      return null;
    }
    const kickerBits = [d.sourceTw || '行情規則決策'];
    if (d.confidence) kickerBits.push('信心 ' + d.confidence);
    if (d.model) kickerBits.push(d.model);
    if (state.aiBusy) kickerBits.push('AI 覆寫中…');
    if (d.relaxedNote) kickerBits.push('已自動放寬條件');
    const steps = Array.isArray(d.steps) ? d.steps.filter(Boolean) : [];
    const reasons = Array.isArray(d.reasons) ? d.reasons.filter(Boolean) : [];
    const children = [
      h('div', { class: 'arb-decision-kicker' }, kickerBits.join(' · ')),
      h('div', { class: 'arb-decision-action' }, d.actionTw || '不要報價'),
      h('div', { class: 'arb-decision-title' }, d.titleTw || ''),
      h('div', { class: 'arb-decision-summary' }, d.summaryTw || ''),
    ];
    if (d.estimate) {
      children.push(h('div', { class: 'arb-decision-note' }, '加工後售價是估計，不是實際查過的成品價。'));
    }
    if (d.craftNote) {
      children.push(h('div', { class: 'arb-decision-note' }, d.craftNote));
    }
    if (steps.length) {
      children.push(h('div', { class: 'arb-decision-label' }, '執行步驟'));
      children.push(h('ol', { class: 'arb-decision-steps' }, steps.map((s) => h('li', {}, s))));
    }
    if (reasons.length) {
      children.push(h('div', { class: 'arb-decision-label' }, '理由'));
      children.push(h('ul', { class: 'arb-decision-reasons' }, reasons.map((s) => h('li', {}, s))));
    }
    if (d.fallbackNote) {
      children.push(h('div', { class: 'arb-decision-note' }, d.fallbackNote));
    }
    const actions = [
      h('button', { class: 'btn primary', type: 'button', onclick: () => copyPriceDecision(d) }, d.listPrice ? ('複製：' + d.listPrice) : '複製決策'),
    ];
    if (state.aiConfigured) {
      actions.push(h('button', {
        class: 'btn',
        type: 'button',
        id: 'btn-ai-eval',
        disabled: state.aiBusy || !state.result,
        onclick: () => triggerAIEvaluate({ auto: false }),
      }, state.aiBusy ? 'AI 覆寫中…' : '重新覆核 AI'));
    }
    children.push(h('div', { class: 'arb-decision-actions' }, actions));
    return h('div', { class: 'arb-decision price-decision ' + priceDecisionActionClass(d.action), id: 'price-decision' }, children);
  }

  function renderAICard() {
    if (state.aiBusy && !state.aiAdvice) {
      return h('div', { class: 'status-line' }, '🤖 Agent 正在覆核市集樣本…');
    }
    if (state.aiError && !state.aiAdvice) {
      return h('div', { class: 'field-note' }, 'AI 覆寫失敗，上方維持行情規則決策。' + (state.aiError ? '（' + state.aiError + '）' : ''));
    }
    const adv = state.aiAdvice;
    if (!adv) return null;

    const confText = adv.confidence || '中';
    const confCls = confText.includes('高') ? 'conf-pill' : (confText.includes('低') ? 'conf-pill low' : 'conf-pill mid');
    const metaParts = [];
    if (adv.model) metaParts.push(adv.model);
    if (adv.latencyMs) metaParts.push((adv.latencyMs / 1000).toFixed(1) + 's');

    const steps = Array.isArray(adv.steps) ? adv.steps : [];
    const trace = steps.length ? h('details', { class: 'agent-trace' },
      h('summary', {}, '🔎 Agent 查價軌跡（共 ' + steps.length + ' 輪檢索）'),
      h('div', { class: 'agent-steps' },
        steps.map((st) => h('div', { class: 'agent-step' + (st.kind === 'compare_tiers' ? ' compare-step' : '') },
          h('div', { class: 'agent-step-main' },
            h('span', { class: 'agent-round' }, '第 ' + st.round + ' 輪'),
            st.kind === 'compare_tiers' ? h('span', { class: 'agent-kind-compare' }, '🔍 逆向歸因') : null,
            st.kind === 'research_meta_spike' ? h('span', { class: 'agent-kind-spike' }, '🔥 異動溯源') : null,
            h('span', { class: 'agent-strategy' }, st.strategy || '自主市集檢索'),
          ),
          st.diffSummary ? h('div', { class: 'agent-diff-summary' }, st.diffSummary) : null,
          h('div', { class: 'agent-step-meta' },
            h('span', {}, '共 ' + (st.total || 0) + ' 筆'),
            st.median ? h('span', {}, '中位 ' + fmtNum(st.median) + (st.currency ? ' ' + st.currency : '')) : null,
            st.error ? h('span', { class: 'agent-err' }, st.error) : null,
            st.tradeUrl ? h('button', {
              class: 'chip-btn',
              type: 'button',
              onclick: () => openExternal(st.tradeUrl),
            }, '市集') : null,
          ),
        )),
      ),
    ) : null;

    const noComps = !!adv.noComps;
    return h('div', { class: 'ai-card' + (noComps ? ' no-comps' : ''), id: 'ai-advice-card' },
      h('div', { class: 'ai-card-head' },
        h('span', { class: 'ai-card-title' }, noComps ? '無可比樣本 · 不憑空報價' : '🤖 AI Agent 自主查價建議'),
        h('div', { class: 'ai-meta' },
          metaParts.length ? h('span', {}, metaParts.join(' · ')) : null,
          h('span', { class: noComps ? 'conf-pill mid' : confCls }, '信心 ' + confText),
        ),
      ),
      adv.currencyRate ? h('div', { class: 'agent-rate' }, adv.currencyRate) : null,
      h('div', { class: 'ai-tiers' },
        priceTierCard('⚡ 快出價', adv.quickSell || '—', false),
        priceTierCard('★ 建議掛價', adv.recommended || '—', true),
        priceTierCard('🎯 偏高試探', adv.highBall || '—', false),
      ),
      adv.vendorTrash ? h('div', { class: 'vendor-trash-banner' }, '🗑️ 建議直接丟商店／分解（不值得佔倉庫掛市集）') : null,
      adv.filteredBaitCount > 0 ? h('div', { class: 'bait-filtered-badge ai-bait-pill', title: adv.filteredBaitReason || '' }, '🛡️ 已剔除 ' + adv.filteredBaitCount + ' 筆疑似釣魚低價單') : null,
      adv.buyerDriver ? h('div', { class: 'ai-driver' }, '💡 買家溢價關鍵：' + adv.buyerDriver) : null,
      adv.craftingAdvice ? h('div', { class: 'ai-craft-advice' }, '🛠️ AI 加工判斷：' + adv.craftingAdvice) : null,
      adv.priceFixerWarning ? h('div', { class: 'ai-warn' }, '⚠️ ' + adv.priceFixerWarning) : null,
      adv.summary ? h('div', { class: 'ai-summary' }, adv.summary) : null,
      renderMetaSpikeBlock(adv),
      renderEconomicsRow(adv),
      renderFeedbackBar(adv),
      trace,
    );
  }

  function splitPriceNote(price) {
    const s = String(price == null ? '' : price).trim();
    const m = /^(.*?)\s*[（(]([^（）()]*)[)）]\s*$/.exec(s);
    if (!m || !m[1].trim()) return { main: s || '—', note: '' };
    return { main: m[1].trim(), note: m[2].trim() };
  }

  function priceTierCard(label, price, featured) {
    const parts = splitPriceNote(price);
    return h('div', { class: 'ai-tier' + (featured ? ' featured' : '') },
      h('div', { class: 'ai-tier-label' }, label),
      h('div', { class: 'ai-tier-val' }, parts.main),
      parts.note ? h('div', { class: 'ai-tier-note' }, parts.note) : null,
    );
  }

  function affixBadge(mod) {
    if (!mod || (!mod.affixType && mod.tier == null)) return null;
    const labelMap = { prefix: '前', suffix: '後', implicit: '固', enchant: '附', rune: '符', fractured: '裂', desecrated: '褻' };
    const kind = labelMap[mod.affixType] || '';
    const tier = mod.tier != null ? (' T' + mod.tier) : '';
    const text = (kind + tier).trim();
    if (!text) return null;
    let tierCls = '';
    if (mod.tier === 1) tierCls = ' t1';
    else if (mod.tier === 2) tierCls = ' t2';
    else if (mod.tier === 3) tierCls = ' t3';
    else if (mod.tier >= 4) tierCls = ' t4';
    return h('span', { class: 'affix-badge' + tierCls, title: mod.modName || '' }, text);
  }

  function affixSummaryBadge(item) {
    if (!item || item.rarity !== 'Rare' || !item.hasAffixInfo) return null;
    const pre = item.prefixCount || 0;
    const suf = item.suffixCount || 0;
    if (pre >= 3 && suf >= 3) return h('span', { class: 'badge affix-sum' }, '滿詞綴');
    const open = [];
    if (item.openPrefixes > 0) open.push('空' + item.openPrefixes + '前');
    if (item.openSuffixes > 0) open.push('空' + item.openSuffixes + '後');
    const text = pre + '前' + suf + '後' + (open.length ? ' · ' + open.join(' · ') : '');
    return h('span', { class: 'badge affix-sum' }, text);
  }

  function render() {
    const item = state.item;
    if (!item) {
      renderWelcome();
      return;
    }

    const color = RARITY_COLOR_V2[item.rarity] || P.RARITY_COLOR[item.rarity] || '#e5e5e5';
    const titleName = item.name
      ? (item.rarity === 'Unique' ? (item.twName || item.name) : item.name)
      : (item.twBaseType || item.baseType);
    const sub = item.name ? (item.twBaseType || item.baseType) : '';

    const badges = [
      h('span', { class: 'badge', style: 'color:' + color + ';border-color:' + color + '55' }, P.RARITY_TW[item.rarity] || item.rarity || '未知'),
      item.ilvl != null ? h('span', { class: 'badge' }, 'iLv ' + item.ilvl) : null,
      item.reqLevel != null ? h('span', { class: 'badge' }, '需 Lv ' + item.reqLevel) : null,
      item.gemLevel != null ? h('span', { class: 'badge state-gem' }, 'Lv ' + item.gemLevel) : null,
      item.gemSockets > 0 ? h('span', { class: 'badge socket-badge' + (item.gemSockets >= 4 ? ' socket-high' : '') }, item.gemSockets + ' 孔') : null,
      item.uniqueRollPct != null ? h('span', { class: 'badge state-roll' }, 'Roll ' + item.uniqueRollPct + '%') : null,
      item.pdpsBare != null ? h('span', { class: 'badge state-bare' }, '裸裝 pDPS ' + item.pdpsBare) : null,
      item.dpsBare != null && item.pdpsBare == null ? h('span', { class: 'badge state-bare' }, '裸裝 DPS ' + item.dpsBare) : null,
      item.armourBare != null ? h('span', { class: 'badge state-bare' }, '裸裝護甲 ' + item.armourBare) : null,
      item.esBare != null ? h('span', { class: 'badge state-bare' }, '裸裝能量護盾 ' + item.esBare) : null,
      item.evasionBare != null ? h('span', { class: 'badge state-bare' }, '裸裝閃避 ' + item.evasionBare) : null,
      item.anointNotable ? h('span', { class: 'badge state-anoint', id: 'anoint-badge' }, '塗油：' + item.anointNotable) : null,
      item.waystoneTier != null ? h('span', { class: 'badge state-map' }, 'T' + item.waystoneTier) : null,
      item.waystoneDeliriumPct != null ? h('span', { class: 'badge state-map' }, '譫妄 ' + item.waystoneDeliriumPct + '%') : null,
      item.waystoneBrickMods && item.waystoneBrickMods.length ? h('span', { class: 'badge state-brick' }, '毒詞 ' + item.waystoneBrickMods.length + ' 條') : null,
      item.tabletUses != null ? h('span', { class: 'badge state-map' }, '剩餘 ' + item.tabletUses + ' 次') : null,
      item.charmSlots != null ? h('span', { class: 'badge state-charm' }, item.charmSlots + ' 護符欄') : null,
      item.quality ? h('span', { class: 'badge' }, (item.qualityType ? ('+' + item.quality + '% ' + item.qualityType) : ('品質 +' + item.quality + '%'))) : null,
      item.twiceCorrupted ? h('span', { class: 'badge corr' }, '雙瓦') : (item.corrupted ? h('span', { class: 'badge corr' }, '已汙染') : null),
      item.fractured ? h('span', { class: 'badge state-frac' }, '破裂') : null,
      item.sanctified ? h('span', { class: 'badge state-sanc' }, '聖化') : null,
      item.desecrated ? h('span', { class: 'badge state-desec' }, '褻瀆') : null,
      item.mutated ? h('span', { class: 'badge state-mut' }, '突變') : null,
      item.mirrored ? h('span', { class: 'badge state-mir' }, '已複製') : null,
      item.unidentified ? h('span', { class: 'badge' }, '未鑑定') : null,
      affixSummaryBadge(item),
      item.sockets > 0 && item.gemSockets === 0 ? h('span', { class: 'badge socket-badge' + (item.sockets >= 3 ? ' socket-high' : '') }, item.sockets + ' 孔') : null,
      ...(item.properties || []).slice(0, 4).map((p) => h('span', { class: 'badge prop' }, p.label + ' ' + p.value)),
    ];

    const nodes = [];
    let modPanelNode = null;
    let optsBarNode = null;
    nodes.push(
      h('div', { class: 'item-card', id: 'item-header' },
        h('div', { class: 'item-name', style: 'color:' + color }, titleName || '未知物品'),
        sub && sub !== titleName ? h('div', { class: 'item-base' }, sub) : null,
        h('div', { class: 'badge-row' }, badges),
      ),
    );

    // Mod Filter Section
    if (item.mods && item.mods.length) {
      const matchedMods = item.mods.filter((m) => !!m.statId);
      const unmatchedMods = item.mods.filter((m) => !m.statId);

      const tolOptions = [
        [0.8, '80%'],
        [0.85, '85%'],
        [0.9, '90%'],
        [1.0, '精確'],
      ];

      const toolbar = h('div', { class: 'mods-toolbar' },
        state.aiAutoSelected ? h('span', { class: 'ai-picked-tag' }, state.aiSelectReason ? ('✨ AI 選詞：' + state.aiSelectReason + (state.aiSelectLatency ? ' · ' + (state.aiSelectLatency / 1000).toFixed(1) + 's' : '')) : '✨ 已依 AI 判斷自動勾選關鍵詞綴') : null,
        state.aiVendorTrashHint ? h('span', { class: 'vendor-trash-hint' }, '🗑️ 偏垃圾裝，建議丟商店／分解') : null,
        h('div', { class: 'btn-group' },
          h('button', { class: 'chip-btn', type: 'button', onclick: () => applyQuickSelect('core') }, '核心'),
          h('button', { class: 'chip-btn', type: 'button', onclick: () => applyQuickSelect('all') }, '全選'),
          h('button', { class: 'chip-btn', type: 'button', onclick: () => applyQuickSelect('clear') }, '清空'),
        ),
        h('div', { class: 'seg-group', title: '非精確詞綴的最小值縮放比例（技能等級永遠鎖定 100%）' },
          tolOptions.map(([val, label]) =>
            h('button', {
              class: 'seg-btn' + (Math.abs(state.tolerance - val) < 0.001 ? ' active' : ''),
              type: 'button',
              onclick: () => applyToleranceToMods(val),
            }, label),
          ),
        ),
      );

      const table = h('table', { class: 'mods-table' },
        h('thead', {}, h('tr', {},
          h('th', {}, ''),
          h('th', {}, '詞綴篩選'),
          h('th', { style: 'width:58px;text-align:right;' }, '最小'),
          h('th', { style: 'width:58px;text-align:right;' }, '最大'),
        )),
      );
      const tbody = h('tbody');

      for (const m of matchedMods) {
        const tr = h('tr', { class: 'mod-row' + (m.checked ? ' is-checked' : '') });
        const ck = h('input', { type: 'checkbox', checked: !!m.checked });
        ck.addEventListener('change', () => {
          m.checked = ck.checked;
          tr.classList.toggle('is-checked', m.checked);
        });

        const mn = h('input', { class: 'num-input', type: 'number', step: 'any', placeholder: '最小', value: m.min != null ? String(m.min) : '' });
        const mx = h('input', { class: 'num-input', type: 'number', step: 'any', placeholder: '最大', value: m.max != null ? String(m.max) : '' });
        mn.addEventListener('input', () => { m.min = mn.value; });
        mx.addEventListener('input', () => { m.max = mx.value; });

        const g = P.GROUP_TW[m.group] || '';
        const isExact = P.isExactValueMod(m);

        tr.append(
          h('td', { class: 'ck' }, ck),
          h('td', { class: 'mod-text' },
            affixBadge(m),
            g ? h('span', { class: 'mod-tag' }, '[' + g + ']') : null,
            m.twText || m.text,
            isExact ? h('span', { class: 'exact-pill', title: '技能等級／斷層詞綴自動鎖定 100% 精確值' }, '精確') : null,
          ),
          h('td', {}, mn),
          h('td', {}, mx),
        );
        tbody.append(tr);
      }
      table.append(tbody);

      const panelChildren = [toolbar];
      if (matchedMods.length) panelChildren.push(table);
      if (unmatchedMods.length) {
        panelChildren.push(
          h('details', { class: 'unmatched-details' },
            h('summary', {}, '未對應詞綴 (' + unmatchedMods.length + ')'),
            h('div', { class: 'unmatched-list' },
              unmatchedMods.map((m) => h('div', {}, '• ' + (m.twText || m.text))),
            ),
          ),
        );
      }
      modPanelNode = h('div', { class: 'mods-panel' }, panelChildren);
    }


    const topSearchBtn = h('button', {
      class: 'btn primary',
      type: 'button',
      disabled: state.busy,
      onclick: () => doSearch(),
    }, state.busy ? '查詢中…' : '🔄 重新查價');
    nodes.push(h('div', { class: 'action-bar' }, topSearchBtn));

    if (state.aiSelectBusy) {
      nodes.push(h('div', { class: 'status-line' }, '🤖 AI 正在挑選關鍵詞綴…'));
    }

    // Search Options Row
    const leagueSel = h('select', { title: '賽季' },
      state.leagues.map((lg) => h('option', { value: lg, selected: lg === state.league }, lg)),
    );
    leagueSel.addEventListener('change', () => { state.league = leagueSel.value; });

    const statusOptions = [
      ['securable', '僅直購（即刻購買）'],
      ['available', '直購或面對面'],
      ['online', '線上'],
      ['any', '全部'],
    ];
    const statusSel = h('select', { title: '賣家狀態' },
      statusOptions.map(([val, label]) => h('option', { value: val, selected: val === state.status }, label)),
    );
    statusSel.addEventListener('change', () => { state.status = statusSel.value; });

    const optsChildren = [leagueSel, statusSel];
    if (item.sockets > 0) {
      const sockCk = h('input', { type: 'checkbox', checked: !!state.minSocketsOn });
      sockCk.addEventListener('change', () => { state.minSocketsOn = sockCk.checked; doSearch(); });
      optsChildren.push(h('label', { class: 'chk-inline socket-filter' }, sockCk, '插槽 ≥ ' + item.sockets));
    }
    if (item.ilvl != null) {
      const ilvlCk = h('input', { type: 'checkbox', checked: !!state.ilvlFilterOn });
      const ilvlInput = h('input', { class: 'ilvl-input', type: 'number', min: '1', max: '100', value: state.ilvlMin != null ? String(state.ilvlMin) : String(item.ilvl) });
      ilvlCk.addEventListener('change', () => { state.ilvlFilterOn = ilvlCk.checked; doSearch(); });
      ilvlInput.addEventListener('change', () => {
        const n = Number(ilvlInput.value);
        if (Number.isFinite(n) && n > 0) state.ilvlMin = n;
        if (state.ilvlFilterOn) doSearch();
      });
      optsChildren.push(h('label', { class: 'chk-inline ilvl-filter' }, ilvlCk, '物等 ≥ ', ilvlInput));
    }
    if (item.corrupted) {
      const corrCk = h('input', { type: 'checkbox', checked: state.corruptedOnly });
      corrCk.addEventListener('change', () => { state.corruptedOnly = corrCk.checked; });
      optsChildren.push(h('label', { class: 'chk-inline' }, corrCk, '僅已汙染'));
    }

    optsBarNode = h('div', { class: 'opts-bar' }, optsChildren);

    // Market Results + AI Trigger
    if (state.busy) {
      nodes.push(h('div', { class: 'status-line' }, '正在查詢國際服市集即時價格…'));
    } else if (state.cloudflareRequired) {
      const cfDetail = '國際服市集仍要求 Cloudflare 驗證。請點「開啟市集驗證視窗」，在該視窗完成驗證後關閉，再點「我已驗證，重新查價」。若瀏覽器已打開國際服市集並通過驗證，也可以保持該頁面開啟後重試。';
      nodes.push(h('div', { class: 'cf-box' },
        h('div', { class: 'cf-title' }, '需要完成一次國際服市集 Cloudflare 驗證'),
        h('div', { class: 'cf-detail' }, cfDetail),
        h('div', { class: 'quick-actions' },
          h('button', { class: 'btn primary verify-action', type: 'button', onclick: openVerifyWindow }, '🔐 開啟市集驗證視窗'),
          h('button', { class: 'btn', type: 'button', onclick: () => doSearch() }, '我已驗證，重新查價'),
        ),
      ));
    } else if (state.error) {
      nodes.push(h('div', { class: 'err-box' }, '查詢失敗：' + state.error));
    } else if (state.result) {
      const res = state.result;
      const decisionNode = renderPriceDecision();
      if (decisionNode) nodes.push(decisionNode);

      // Market Summary KPI Strip + Mini Histogram
      const primary = (res.summary && res.summary.groups && res.summary.groups[0]) || null;
      const tradeUrl = res.queryId
        ? 'https://www.pathofexile.com/trade2/search/poe2/' + encodeURIComponent(res.league) + '/' + encodeURIComponent(res.queryId)
        : '';

      const marketChildren = [
        h('div', { class: 'market-head' },
          h('div', { class: 'market-total' }, '共 ', h('b', {}, res.total.toLocaleString('zh-Hant')), ' 筆符合（樣本 ' + res.listings.length + ' 筆）'),
          res.summary.filteredBaitCount > 0
            ? h('span', { class: 'bait-filtered-badge', title: res.summary.filteredBaitReason || '' }, '🛡️ 已剔除 ' + res.summary.filteredBaitCount + ' 筆疑似釣魚低價單')
            : (res.summary.priceFixerSuspected ? h('span', { class: 'fixer-badge' }, '⚠️ 底部疑有壓價釣魚單') : (res.summary.weakLowOutlier ? h('span', { class: 'weak-low-pill' }, 'ℹ️ 低價為弱勢貨') : null)),
          tradeUrl ? h('button', { class: 'chip-btn', type: 'button', onclick: () => openExternal(tradeUrl) }, '🌐 開啟市集') : null,
        ),
      ];

      if (primary) {
        marketChildren.push(
          h('div', { class: 'kpi-grid' },
            h('div', { class: 'kpi-card' },
              h('div', { class: 'kpi-label' }, '最低價'),
              h('div', { class: 'kpi-val' }, fmtNum(primary.lowest)),
              h('div', { class: 'kpi-sub' }, primary.name),
            ),
            h('div', { class: 'kpi-card' },
              h('div', { class: 'kpi-label' }, '中位數'),
              h('div', { class: 'kpi-val' }, fmtNum(primary.median)),
              h('div', { class: 'kpi-sub' }, primary.name + ' · ' + primary.count + '筆'),
            ),
            h('div', { class: 'kpi-card' },
              h('div', { class: 'kpi-label' }, '去極值均價'),
              h('div', { class: 'kpi-val' }, fmtNum(primary.trimmedMean != null ? primary.trimmedMean : primary.median)),
              h('div', { class: 'kpi-sub' }, primary.name),
            ),
          ),
        );

        if (primary.count >= 3) {
          const microParts = [];
          if (primary.p10 != null && primary.p25 != null) {
            microParts.push('P10–P25 實際成交區間：' + fmtNum(primary.p10) + '–' + fmtNum(primary.p25) + ' ' + primary.name + (primary.normalized ? '（跨通貨統一換算）' : ''));
          }
          if (primary.staleCount7d > 0) {
            microParts.push('≥7天未售出 ' + primary.staleCount7d + ' 筆（天花板參考）');
          }
          if (microParts.length) {
            marketChildren.push(h('div', { class: 'market-micro-line' }, microParts.join(' · ')));
          }
        }
        if (primary.buckets && primary.buckets.length) {
          marketChildren.push(
            h('div', { class: 'hist-box' },
              primary.buckets.map((b) =>
                h('div', { class: 'hist-row' },
                  h('span', { class: 'hist-label' }, b.label + ' ' + primary.name),
                  h('div', { class: 'hist-track' }, h('div', { class: 'hist-fill', style: 'width:' + b.pct + '%' })),
                  h('span', { class: 'hist-count' }, b.count + '筆'),
                ),
              ),
            ),
          );
        }

        if (res.summary.groups.length > 1) {
          const otherText = res.summary.groups.slice(1, 3).map((g) => g.name + ' 最低 ' + fmtNum(g.lowest) + ' / 中位 ' + fmtNum(g.median) + '（' + g.count + '筆）').join(' · ');
          marketChildren.push(h('div', { class: 'field-note' }, '其他通貨：' + otherText));
        }
      } else {
        const emptyNote = state.relaxedNote
          ? ('已自動放寬：' + state.relaxedNote + '。放寬後仍沒有可比掛單。')
          : '沒有可比樣本。不要掛單報價。';
        marketChildren.push(h('div', { class: 'field-note' }, emptyNote));
      }

      const evidence = [];
      evidence.push(h('div', { class: 'market-box' }, marketChildren));

      const pot = P.computeItemPotential ? P.computeItemPotential(item) : null;
      if (pot && pot.show) {
        evidence.push(h('div', { class: 'potential-strip', id: 'potential-strip' },
          h('div', { class: 'potential-head' },
            h('span', { class: 'potential-title' }, '📈 潛力預估'),
            h('span', { class: 'potential-headline' }, pot.headline),
          ),
          pot.details && pot.details.length ? h('div', { class: 'potential-details' },
            pot.details.map((d) => h('span', { class: 'potential-chip' }, d)),
          ) : null,
          pot.corruptedNote ? h('div', { class: 'potential-locked' }, '🔒 ' + pot.corruptedNote) : null,
        ));
      }

      const craft = P.computeCraftingSuggestions ? P.computeCraftingSuggestions(item) : null;
      const aiCraftText = state.aiAdvice && state.aiAdvice.craftingAdvice ? state.aiAdvice.craftingAdvice : '';
      if ((craft && craft.show && craft.tips.length) || aiCraftText) {
        const tipCount = (craft && craft.tips ? craft.tips.length : 0) + (aiCraftText ? 1 : 0);
        evidence.push(h('details', { class: 'craft-box', id: 'craft-suggestions' },
          h('summary', { class: 'craft-summary' }, '🛠️ 做裝與加工依據（' + tipCount + ' 項）'),
          h('div', { class: 'craft-body' },
            aiCraftText ? h('div', { class: 'craft-tip craft-ai-tip' }, '✨ AI 加工依據：' + aiCraftText) : null,
            ...(craft && craft.tips ? craft.tips.map((tip) => h('div', { class: 'craft-tip' }, '• ' + tip)) : []),
          ),
        ));
      }

      if (res.listings.length) {
        const listEl = h('div', { class: 'listings' });
        const baitFlags = (res.summary && res.summary.baitFlags) || [];
        for (let idx = 0; idx < res.listings.length; idx++) {
          const r = res.listings[idx];
          const bait = baitFlags[idx] || null;
          const isBait = !!(bait && bait.isBait);
          const lst = r.listing || {};
          const p = lst.price || {};
          const acc = lst.account || {};
          const priceStr = p.amount != null ? (fmtNum(p.amount) + ' ' + P.currencyName(p.currency || '')) : '未標價';
          const isOnline = !!acc.online;
          const isInstant = !!(lst.fee || lst.method === 'psapi' || p.type === '~b/o');
          const modLines = [];
          const it = r.item || {};
          for (const arr of [it.implicitMods, it.enchantMods, it.runeMods, it.fracturedMods, it.desecratedMods, it.explicitMods]) {
            if (Array.isArray(arr)) {
              for (const line of arr) modLines.push(P.translateModLine(line));
            }
          }
          listEl.append(h('div', { class: 'listing-row' + (isBait ? ' is-bait' : '') },
            h('div', { class: 'listing-top' },
              h('span', { class: 'price-pill' }, priceStr),
              isBait ? h('span', { class: 'tag-bait', title: bait.baitReason || '極端低價疑似釣魚單，已自均價剔除' }, '疑似釣魚') : null,
              isInstant ? h('span', { class: 'tag-buyout' }, '直購') : null,
              h('span', { class: isOnline ? 'online' : 'offline' }, isOnline ? '● 線上' : '○ 離線'),
              h('span', { class: 'seller' }, acc.lastCharacterName || acc.name || ''),
              h('span', { class: 'age' }, fmtAge(lst.indexed)),
            ),
            modLines.length ? h('div', { class: 'listing-mods' }, modLines.slice(0, 5).join('\n')) : null,
          ));
        }
        evidence.push(listEl);
      }

      const aiCardNode = renderAICard();
      if (aiCardNode) evidence.push(aiCardNode);

      nodes.push(h('details', { class: 'price-evidence', id: 'price-evidence' },
        h('summary', { class: 'price-evidence-summary' }, '展開行情依據與掛單明細'),
        h('div', { class: 'price-evidence-body' }, evidence),
      ));
    }

    if (modPanelNode) nodes.push(modPanelNode);
    if (optsBarNode) nodes.push(optsBarNode);

    nodes.push(buildPasteDetails(false));
    const body = document.getElementById('main-body');
    body.replaceChildren(...nodes.filter(Boolean));
    updateVerifyButtonVisibility();
  }

  async function apiJson(url, init) {
    const resp = await fetch(url, init);
    const text = await resp.text();
    let json = null;
    try { json = JSON.parse(text); } catch (_) { /* ignore */ }
    if (resp.status === 403 && (json && json.cloudflareRequired || /cloudflare|just a moment|attention required/i.test(text))) {
      const err = new Error((json && json.error && json.error.message) || '國際服市集需要 Cloudflare 驗證 (HTTP 403)');
      err.cloudflareRequired = true;
      throw err;
    }
    if (!resp.ok) {
      const msg = (json && json.error && json.error.message) || ('HTTP ' + resp.status);
      const err = new Error(msg);
      if (json && json.cloudflareRequired) err.cloudflareRequired = true;
      throw err;
    }
    return json;
  }

  function searchQueryOpts() {
    return {
      status: state.status,
      corruptedOnly: state.corruptedOnly,
      minSockets: state.minSocketsOn ? (state.item.sockets || 0) : 0,
      minIlvl: state.ilvlFilterOn ? Number(state.ilvlMin || 0) : 0,
      gemLevel: state.item.gemLevel || 0,
      gemSockets: state.item.gemSockets || 0,
      waystoneTier: state.item.waystoneTier || 0,
      collapse: true,
    };
  }

  function isFillerMod(m) {
    if (!m || !m.checked) return false;
    if (P.isSkillLevelMod(m) || P.isExactValueMod(m) || P.isCoreMod(m)) return false;
    const t = String(m.twText || m.text || '');
    return /力量|敏捷|智慧|Intelligence|Strength|Dexterity/.test(t) && !/技能|skill/i.test(t);
  }

  function applyToleranceSilent(tol) {
    state.tolerance = tol;
    if (!state.item || !Array.isArray(state.item.mods)) return;
    for (const m of state.item.mods) {
      if (m.value == null) continue;
      if (P.isExactValueMod(m)) continue;
      if (m.value > 0) m.min = P.computeModMin(m, tol);
      else if (m.value < 0) m.max = tol >= 1 ? m.value : Math.ceil(m.value * tol);
    }
  }

  function autoRelaxNonCore(stage) {
    const notes = [];
    const mods = (state.item && state.item.mods) || [];
    if (stage === 1) {
      let n = 0;
      mods.forEach((m) => {
        if (isFillerMod(m)) { m.checked = false; n++; }
      });
      if (n) notes.push('已自動取消 ' + n + ' 條屬性類非核心詞綴');
      if (state.ilvlFilterOn) { state.ilvlFilterOn = false; notes.push('已暫時關閉物品等級過濾'); }
      if (state.minSocketsOn) { state.minSocketsOn = false; notes.push('已暫時關閉插槽數過濾'); }
      if (state.tolerance > 0.8) {
        applyToleranceSilent(0.8);
        notes.push('已將非精確詞綴最小值放寬到 80%');
      }
    } else if (stage === 2) {
      let dropped = 0;
      let kept = 0;
      mods.forEach((m) => {
        if (!m.checked) return;
        const keep = P.isSkillLevelMod(m) || P.isExactValueMod(m) || P.isCoreMod(m);
        if (!keep) { m.checked = false; dropped++; }
        else kept++;
      });
      if (dropped) notes.push('已改為只保留核心／技能／精確詞綴（' + kept + ' 條）');
      if (state.tolerance > 0.7) {
        applyToleranceSilent(0.7);
        notes.push('已將非精確詞綴最小值放寬到 70%');
      }
    }
    return notes;
  }

  async function executeTradeSearch(seq) {
    const opts = searchQueryOpts();
    let searchRes;
    try {
      searchRes = await apiJson('/api/trade2/search/poe2/' + encodeURIComponent(state.league), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
        body: JSON.stringify(P.buildQuery(state.item, opts)),
      });
    } catch (err) {
      const msg = String(err && err.message || '');
      if (!/Invalid query/i.test(msg) || !P.buildFallbackQuery) throw err;
      try {
        searchRes = await apiJson('/api/trade2/search/poe2/' + encodeURIComponent(state.league), {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
          body: JSON.stringify(P.buildFallbackQuery(state.item, opts)),
        });
      } catch (err2) {
        const msg2 = String(err2 && err2.message || '');
        if (!/Invalid query/i.test(msg2) || !P.buildLooseQuery) throw err2;
        searchRes = await apiJson('/api/trade2/search/poe2/' + encodeURIComponent(state.league), {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
          body: JSON.stringify(P.buildLooseQuery(state.item, opts)),
        });
      }
    }
    if (seq !== state.reqSeq) return null;

    const ids = (searchRes && searchRes.result) || [];
    const total = (searchRes && searchRes.total) || 0;
    const queryId = (searchRes && searchRes.id) || '';
    const listings = [];
    if (ids.length) {
      const wanted = ids.slice(0, 10);
      for (let i = 0; i < wanted.length; i += 10) {
        const batch = wanted.slice(i, i + 10);
        try {
          const fetchRes = await apiJson(
            '/api/trade2/fetch/' + batch.join(',') + '?query=' + encodeURIComponent(queryId) + '&realm=poe2',
            { method: 'GET', headers: { 'Accept': 'application/json' } },
          );
          if (seq !== state.reqSeq) return null;
          listings.push(...((fetchRes && fetchRes.result) || []).filter(Boolean));
        } catch (fetchErr) {
          if (seq !== state.reqSeq) return null;
          if (listings.length > 0) break;
          throw fetchErr;
        }
      }
    }
    return { total, queryId, listings };
  }

  function localRulesDecision() {
    const res = state.result;
    const primary = res && res.summary && res.summary.groups && res.summary.groups[0];
    const relaxed = state.relaxedNote || '';
    if (!primary || !primary.count) {
      return {
        ok: true, action: 'no_quote', actionTw: '不要報價',
        source: 'rules', sourceTw: '行情規則決策',
        titleTw: '沒有可比樣本，不要掛單',
        summaryTw: (relaxed ? relaxed + '。' : '') + '放寬後仍沒有符合條件的標價掛單，現在不要報價。',
        reasons: [relaxed || '市集沒有符合條件的掛單'],
        steps: ['現在不要報價、不要掛單。等出現可比樣本再估。'],
        relaxedNote: relaxed,
      };
    }
    const price = fmtNum(primary.p25 || primary.median) + ' ' + primary.name;
    return {
      ok: true, action: 'list', actionTw: '立刻掛單',
      source: 'rules', sourceTw: '行情規則決策',
      titleTw: '立刻掛 ' + price,
      summaryTw: '可比樣本 ' + primary.count + ' 筆，按行情掛 ' + price + '。',
      listPrice: price,
      reasons: ['市集最低 ' + fmtNum(primary.lowest) + '、中位 ' + fmtNum(primary.median) + ' ' + primary.name],
      steps: ['在市集以 ' + price + ' 掛出這件裝備。'],
      relaxedNote: relaxed,
    };
  }

  async function requestPriceDecision() {
    if (!state.item || !state.result) return;
    try {
      const body = buildEvaluatePayload();
      body.relaxedNote = state.relaxedNote || '';
      body.vendorTrashHint = !!state.aiVendorTrashHint;
      const resp = await fetch('/api/price/decide', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
        body: JSON.stringify(body),
      });
      const data = await resp.json().catch(() => ({}));
      if (resp.ok && data.ok && data.decision) {
        state.decision = data.decision;
        state.decisionError = null;
        return;
      }
      throw new Error(data.error || ('HTTP ' + resp.status));
    } catch (err) {
      state.decision = localRulesDecision();
      state.decisionError = null;
      if (state.decision) state.decision.fallbackNote = '規則決策走本機後備：' + (err.message || String(err));
    }
  }

  async function doSearch() {
    if (!state.item) return;
    const seq = ++state.reqSeq;
    state.busy = true;
    state.error = null;
    state.cloudflareRequired = false;
    state.result = null;
    state.aiAdvice = null;
    state.aiError = null;
    state.decision = null;
    state.decisionError = null;
    state.relaxedNote = '';
    updateStatusDot();
    render();

    try {
      const relaxNotes = [];
      let last = null;
      for (let pass = 0; pass < 3; pass++) {
        if (pass > 0) {
          const notes = autoRelaxNonCore(pass);
          if (!notes.length) {
            if (pass === 1) continue;
            break;
          }
          relaxNotes.push(...notes);
        }
        last = await executeTradeSearch(seq);
        if (seq !== state.reqSeq) return;
        if (last && ((last.total || 0) > 0 || (last.listings || []).length > 0)) break;
      }
      if (!last) last = { total: 0, queryId: '', listings: [] };

      let rates = state.ratesByLeague[state.league] || null;
      if (!rates) {
        try {
          const rResp = await fetch('/api/rates?league=' + encodeURIComponent(state.league));
          const rJson = await rResp.json().catch(() => null);
          if (rJson && rJson.ok) {
            rates = rJson;
            state.ratesByLeague[state.league] = rJson;
          }
        } catch (_) { /* ignore non-blocking rates failure */ }
      }
      if (seq !== state.reqSeq) return;
      state.relaxedNote = [...new Set(relaxNotes)].join('；');
      state.busy = false;
      state.result = {
        total: last.total || 0,
        queryId: last.queryId || '',
        league: state.league,
        listings: last.listings || [],
        summary: P.summarize(last.listings || [], last.total || 0, rates),
      };
      updateStatusDot();
      await requestPriceDecision();
      if (seq !== state.reqSeq) return;
      render();
      if (state.aiConfigured) triggerAIEvaluate({ auto: true });
    } catch (err) {
      if (seq !== state.reqSeq) return;
      state.busy = false;
      state.cloudflareRequired = !!err.cloudflareRequired;
      state.error = err.message || String(err);
      updateStatusDot();
      render();
    }
  }



  function buildItemMetrics(item) {
    const out = {};
    if (item.pdps != null) out.pdps = item.pdps;
    if (item.edps != null) out.edps = item.edps;
    if (item.chaosDps != null) out.chaosDps = item.chaosDps;
    if (item.dps != null) out.totalDps = item.dps;
    if (item.aps != null) out.aps = item.aps;
    if (item.critChance != null) out.crit = item.critChance;
    if (item.armour != null) out.armour = item.armour;
    if (item.evasion != null) out.evasion = item.evasion;
    if (item.energyShield != null) out.es = item.energyShield;
    if (item.block != null) out.block = item.block;
    if (item.spirit != null) out.spirit = item.spirit;
    if (item.pdpsAt20 != null) out.pdpsAt20 = item.pdpsAt20;
    if (item.dpsAt20 != null) out.dpsAt20 = item.dpsAt20;
    if (item.armourAt20 != null) out.armourAt20 = item.armourAt20;
    if (item.evasionAt20 != null) out.evasionAt20 = item.evasionAt20;
    if (item.esAt20 != null) out.esAt20 = item.esAt20;
    if (item.pdpsAt0 != null) out.pdpsAt0 = item.pdpsAt0;
    if (item.armourAt0 != null) out.armourAt0 = item.armourAt0;
    if (item.evasionAt0 != null) out.evasionAt0 = item.evasionAt0;
    if (item.esAt0 != null) out.esAt0 = item.esAt0;
    if (item.overQuality) out.overQuality = true;
    if (item.pdpsBare != null) out.pdpsBare = item.pdpsBare;
    if (item.edpsBare != null) out.edpsBare = item.edpsBare;
    if (item.chaosDpsBare != null) out.chaosDpsBare = item.chaosDpsBare;
    if (item.dpsBare != null) out.dpsBare = item.dpsBare;
    if (item.armourBare != null) out.armourBare = item.armourBare;
    if (item.evasionBare != null) out.evasionBare = item.evasionBare;
    if (item.esBare != null) out.esBare = item.esBare;
    return out;
  }

  function applySelectedMods(advice) {
    if (!state.item || !advice || !Array.isArray(advice.selectedMods) || !advice.selectedMods.length) return false;
    const mods = state.item.mods || [];
    const wanted = new Map();
    for (const sel of advice.selectedMods) {
      const idx = Number(sel.index);
      if (!Number.isInteger(idx) || idx < 0 || idx >= mods.length) continue;
      wanted.set(idx, sel);
    }
    if (!wanted.size) return false;
    mods.forEach((m, idx) => {
      if (!m.statId) {
        m.checked = false;
        return;
      }
      const sel = wanted.get(idx);
      m.checked = !!sel;
      if (!sel) return;
      if (P.isExactValueMod(m) && typeof m.value === 'number') {
        m.min = m.value;
      } else if (sel.min != null && sel.min !== '') {
        m.min = Number(sel.min);
      }
    });
    return true;
  }

  function listingPropNumber(prop) {
    const raw = prop && prop.values && prop.values[0] && prop.values[0][0];
    const n = parseFloat(String(raw || '').replace(/[+%,]/g, ''));
    return Number.isFinite(n) ? n : 0;
  }

  function listingItemParams(it) {
    const ext = it.extended || {};
    const socks = Array.isArray(it.sockets) ? it.sockets.length : 0;
    const implicitN = Array.isArray(it.implicitMods) ? it.implicitMods.length : 0;
    const explicitN = Array.isArray(it.explicitMods) ? it.explicitMods.length : 0;
    const params = {
      baseType: it.baseType || it.typeLine || '',
      rarity: it.rarity || '',
      ilvl: Number(it.ilvl || 0) || 0,
      sockets: socks,
      extraVaalSockets: socks >= 2 ? socks : 0,
      corrupted: !!it.corrupted,
      fractured: !!it.fractured,
      sanctified: !!it.sanctified,
      desecrated: Array.isArray(it.desecratedMods) && it.desecratedMods.length > 0,
      mirrored: !!(it.duplicated || it.mirrored),
      twiceCorrupted: !!it.twiceCorrupted,
      unidentified: !!it.unidentified,
      mutated: !!it.mutated,
      implicitCount: implicitN,
      explicitCount: explicitN,
      dps: Number(ext.dps || 0) || 0,
      pdps: Number(ext.pdps || 0) || 0,
      edps: Number(ext.edps || 0) || 0,
      armour: Number(ext.ar || 0) || 0,
      evasion: Number(ext.ev || 0) || 0,
      es: Number(ext.es || 0) || 0,
      runeCount: Array.isArray(it.runeMods) ? it.runeMods.length : 0,
      socketedCount: Array.isArray(it.runeMods) ? it.runeMods.length : 0,
    };
    for (const prop of it.properties || []) {
      const name = String(prop.name || '');
      const v = listingPropNumber(prop);
      if (/^Quality\s*\(/i.test(name)) {
        params.qualityType = name.replace(/^Quality\s*\(|\)$/g, '');
        if (v) params.quality = v;
      } else if (/^Quality/i.test(name) && v) params.quality = v;
      else if (/Armour|護甲/i.test(name) && v && !params.armour) params.armour = v;
      else if (/Evasion|閃避/i.test(name) && v && !params.evasion) params.evasion = v;
      else if (/Energy Shield|能量護盾/i.test(name) && v && !params.es) params.es = v;
      else if (/Attacks per Second|每秒攻擊/i.test(name) && v) params.aps = v;
      else if (/Critical|暴擊/i.test(name) && v) params.crit = v;
      else if (/Block|格擋/i.test(name) && v) params.block = v;
      else if (/^(Spirit|精魂)$/i.test(name) && v) params.spirit = v;
      else if (/Waystone.*Tier|換界石階級|地圖階級|Map Tier/i.test(name) && v) params.waystoneTier = v;
      else if (/Monster Pack|怪物群/i.test(name) && v) params.mapPackSize = v;
      else if (/Item Rarity|物品稀有度/i.test(name) && v) params.mapIir = v;
      else if (/Rare Monsters|稀有怪物/i.test(name) && v) params.mapRareMonsters = v;
      else if (/Revives|復活/i.test(name) && v) params.mapRevives = v;
      else if (/Waystone Drop|換界石掉落/i.test(name) && v) params.mapBonus = v;
      else if (/Charm Slot|護符欄/i.test(name) && v) params.charmSlots = v;
      else if (/Uses Remaining|剩餘.*次/i.test(name) && v) params.tabletUses = v;
      else if (/Gem Socket|寶石插槽|輔助寶石/i.test(name) && v) params.gemSockets = v;
      else if (/Deliri|譫妄/i.test(name) && v) params.waystoneDelirium = v;
      else if (/^(Level|等級)$/i.test(name) && v && !params.gemLevel) params.gemLevel = v;
    }
    for (const req of it.requirements || []) {
      if (/^(Level|等級)$/i.test(String(req.name || ''))) {
        const v = listingPropNumber(req);
        if (v) params.reqLevel = v;
      }
    }
    return params;
  }

  function buildEvaluatePayload() {
    const item = state.item;
    const res = state.result;
    const baitFlagsForAI = (res.summary && res.summary.baitFlags) || [];
    const listingsPayload = (res.listings || []).slice(0, 20).map((r, idx) => {
      const lst = r.listing || {};
      const p = lst.price || {};
      const acc = lst.account || {};
      const it = r.item || {};
      const modLines = [];
      for (const arr of [it.implicitMods, it.enchantMods, it.runeMods, it.fracturedMods, it.desecratedMods, it.explicitMods]) {
        if (Array.isArray(arr)) {
          for (const line of arr) modLines.push(P.translateModLine(line));
        }
      }
      const runeLines = [];
      if (Array.isArray(it.runeMods)) {
        for (const line of it.runeMods) runeLines.push(P.translateModLine(line));
      }
      return {
        price: p.amount != null ? (fmtNum(p.amount) + ' ' + P.currencyName(p.currency || '')) : '未標價',
        amount: Number(p.amount || 0),
        currency: p.currency || '',
        age: fmtAge(lst.indexed),
        indexed: lst.indexed || '',
        account: acc.lastCharacterName || acc.name || '',
        online: !!acc.online,
        instant: !!(lst.fee || lst.method === 'psapi' || p.type === '~b/o'),
        mods: modLines.slice(0, 12),
        runeMods: runeLines.slice(0, 6),
        isBait: !!(baitFlagsForAI[idx] && baitFlagsForAI[idx].isBait),
        baitReason: (baitFlagsForAI[idx] && baitFlagsForAI[idx].baitReason) || '',
        params: listingItemParams(it),
      };
    });
    return {
      league: res.league || state.league,
      relaxedNote: state.relaxedNote || '',
      vendorTrashHint: !!state.aiVendorTrashHint,
      item: {
        rawText: item.rawText || '',
        name: item.twName || item.name || '',
        enName: item.enName || '',
        baseType: item.twBaseType || item.baseType || '',
        enBaseType: item.enBaseType || '',
        rarity: item.rarity || '',
        itemClass: item.itemClass || '',
        tradeCategory: P.tradeCategoryFor ? P.tradeCategoryFor(item.itemClass) : '',
        ilvl: item.ilvl,
        quality: item.quality,
        corrupted: !!item.corrupted,
        prefixCount: item.prefixCount || 0,
        suffixCount: item.suffixCount || 0,
        openPrefixes: item.openPrefixes,
        openSuffixes: item.openSuffixes,
        hasAffixInfo: !!item.hasAffixInfo,
        sockets: item.sockets || 0,
        reqLevel: item.reqLevel,
        qualityType: item.qualityType || '',
        fractured: !!item.fractured,
        sanctified: !!item.sanctified,
        twiceCorrupted: !!item.twiceCorrupted,
        desecrated: !!item.desecrated,
        mirrored: !!item.mirrored,
        unidentified: !!item.unidentified,
        mutated: !!item.mutated,
        grantedSkill: item.grantedSkill || '',
        grantedSkillLevel: item.grantedSkillLevel,
        grantedSkillStatId: item.grantedSkillStatId || '',
        runeMods: item.runeMods || [],
        socketedCount: item.socketedCount || 0,
        gemLevel: item.gemLevel,
        gemSockets: item.gemSockets || 0,
        waystoneTier: item.waystoneTier,
        mapPackSize: item.mapPackSize,
        mapIIR: item.mapIIR,
        mapRareMonsters: item.mapRareMonsters,
        mapRevives: item.mapRevives,
        mapBonus: item.mapBonus,
        tabletUses: item.tabletUses,
        charmSlots: item.charmSlots,
        pseudo: item.pseudo || null,
        fracturableModCount: item.fracturableModCount || 0,
        canFracture: !!item.canFracture,
        uniqueRollPct: item.uniqueRollPct,
        waystoneDeliriumPct: item.waystoneDeliriumPct,
        waystoneBrickMods: item.waystoneBrickMods || [],
        anointNotable: item.anointNotable || '',
        anointSummary: item.anointSummary || '',
        properties: item.properties || [],
        metrics: buildItemMetrics(item),
        unmappedMods: (item.mods || []).filter((m) => !m.statId).map((m) => m.twText || m.text || m.rawText || ''),
        mods: (item.mods || []).map((m, index) => ({
          index,
          statId: m.statId || '',
          text: m.twText || m.text || '',
          group: P.GROUP_TW[m.group] || m.group || '',
          checked: !!m.checked,
          exact: P.isExactValueMod(m),
          value: typeof m.value === 'number' ? m.value : null,
          min: m.min != null ? String(m.min) : '',
          max: m.max != null ? String(m.max) : '',
          affixType: m.affixType || '',
          tier: m.tier != null ? m.tier : 0,
          rollRange: m.rollRange || '',
          tags: m.tags || [],
          rollPerfection: m.rollPerfection != null ? m.rollPerfection : null,
          overMaxRoll: !!m.overMaxRoll,
        })),
      },
      stats: {
        total: res.total || 0,
        priceFixerSuspected: !!(res.summary && res.summary.priceFixerSuspected),
        weakLowOutlier: !!(res.summary && res.summary.weakLowOutlier),
        filteredBaitCount: (res.summary && res.summary.filteredBaitCount) || 0,
        filteredBaitReason: (res.summary && res.summary.filteredBaitReason) || '',
        p10: (res.summary && res.summary.p10) || 0,
        p25: (res.summary && res.summary.p25) || 0,
        p75: (res.summary && res.summary.p75) || 0,
        staleCount7d: (res.summary && res.summary.staleCount7d) || 0,
        freshCount24h: (res.summary && res.summary.freshCount24h) || 0,
        liquidity: (res.summary && res.summary.liquidityLevel) || '',
        groups: ((res.summary && res.summary.groups) || []).map((g) => ({
          currency: g.currency,
          name: g.name,
          count: g.count,
          lowest: g.lowest,
          median: g.median,
          trimmedMean: g.trimmedMean || g.median,
        })),
      },
      listings: listingsPayload,
    };
  }

  async function triggerAIEvaluate(opts) {
    const auto = !!(opts && opts.auto);
    if (!state.item || !state.result) return;
    if (!state.aiConfigured) {
      if (auto) return;
      openSettingsDrawer({
        focusAI: true,
        hint: '請先設定 AI 服務商與 API Key（或選擇本地 Ollama），儲存後即可覆核決策。',
      });
      return;
    }

    state.aiBusy = true;
    state.aiError = null;
    render();

    try {
      const body = buildEvaluatePayload();
      const resp = await fetch('/api/ai/evaluate', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
        body: JSON.stringify(body),
      });
      const data = await resp.json().catch(() => ({}));
      if (resp.status === 428 || data.needsConfig) {
        state.aiBusy = false;
        state.aiConfigured = false;
        if (state.decision) {
          state.decision.fallbackNote = '尚未設定 AI，維持行情規則決策。';
        }
        render();
        if (!auto) {
          openSettingsDrawer({ focusAI: true, hint: data.error || '請先填寫 AI API Key 並儲存。' });
        }
        return;
      }
      if (!resp.ok || !data.ok) {
        throw new Error(data.error || ('HTTP ' + resp.status));
      }
      state.aiBusy = false;
      state.aiAdvice = data.advice;
      if (data.decision) state.decision = data.decision;
      state.fbVerdict = '';
      state.fbActualPrice = '';
      state.fbSaving = false;
      state.fbSavedMsg = '';
      if (!auto) state.aiAutoSelected = applySelectedMods(data.advice);
      render();
    } catch (err) {
      state.aiBusy = false;
      state.aiError = err.message || String(err);
      if (state.decision) {
        state.decision.fallbackNote = 'AI 覆寫失敗，維持行情規則決策。';
        state.decision.source = 'rules';
        state.decision.sourceTw = '行情規則決策';
      }
      render();
    }
  }


  function mappedModCount(item) {
    return (item.mods || []).filter((m) => m.statId).length;
  }

  function shouldPreselectMods(item) {
    if (!item || state.aiAutoSelectMods === false || !state.aiConfigured) return false;
    const rarity = String(item.rarity || '');
    if (rarity === 'Unique' || rarity === 'Currency' || rarity === 'Gem') return false;
    const cls = String(item.itemClass || '');
    if (/通貨|寶石|地圖|換界石|Currency|Gem|Map|Waystone/i.test(cls)) return false;
    if (mappedModCount(item) < 2) return false;
    return true;
  }

  function selectModsPayload(item) {
    return {
      league: state.league,
      item: {
        rawText: item.rawText || '',
        name: item.twName || item.name || '',
        baseType: item.twBaseType || item.baseType || '',
        enBaseType: item.enBaseType || '',
        rarity: item.rarity || '',
        itemClass: item.itemClass || '',
        tradeCategory: P.tradeCategoryFor ? P.tradeCategoryFor(item.itemClass) : '',
        ilvl: item.ilvl,
        quality: item.quality,
        corrupted: !!item.corrupted,
        prefixCount: item.prefixCount || 0,
        suffixCount: item.suffixCount || 0,
        openPrefixes: item.openPrefixes,
        openSuffixes: item.openSuffixes,
        hasAffixInfo: !!item.hasAffixInfo,
        sockets: item.sockets || 0,
          reqLevel: item.reqLevel,
          qualityType: item.qualityType || '',
          fractured: !!item.fractured,
          sanctified: !!item.sanctified,
          twiceCorrupted: !!item.twiceCorrupted,
          desecrated: !!item.desecrated,
          mirrored: !!item.mirrored,
          unidentified: !!item.unidentified,
          mutated: !!item.mutated,
          grantedSkill: item.grantedSkill || '',
          grantedSkillLevel: item.grantedSkillLevel,
          grantedSkillStatId: item.grantedSkillStatId || '',
          runeMods: item.runeMods || [],
          socketedCount: item.socketedCount || 0,
          gemLevel: item.gemLevel,
          gemSockets: item.gemSockets || 0,
          waystoneTier: item.waystoneTier,
          mapPackSize: item.mapPackSize,
          mapIIR: item.mapIIR,
          mapRareMonsters: item.mapRareMonsters,
          mapRevives: item.mapRevives,
          mapBonus: item.mapBonus,
          tabletUses: item.tabletUses,
          charmSlots: item.charmSlots,
          pseudo: item.pseudo || null,
          fracturableModCount: item.fracturableModCount || 0,
          canFracture: !!item.canFracture,
          uniqueRollPct: item.uniqueRollPct,
          waystoneDeliriumPct: item.waystoneDeliriumPct,
          waystoneBrickMods: item.waystoneBrickMods || [],
          anointNotable: item.anointNotable || '',
          anointSummary: item.anointSummary || '',
        properties: item.properties || [],
        metrics: buildItemMetrics(item),
        mods: (item.mods || []).map((m, index) => ({
          index,
          statId: m.statId || '',
          text: m.twText || m.text || '',
          group: P.GROUP_TW[m.group] || m.group || '',
          checked: !!m.checked,
          exact: P.isExactValueMod(m),
          value: typeof m.value === 'number' ? m.value : null,
          min: m.min != null ? String(m.min) : '',
          max: m.max != null ? String(m.max) : '',
          affixType: m.affixType || '',
          tier: m.tier != null ? m.tier : 0,
          rollRange: m.rollRange || '',
          tags: m.tags || [],
        })),
      },
    };
  }

  async function preselectThenSearch(token) {
    const item = state.item;
    if (!shouldPreselectMods(item)) {
      if (token === state.selectSeq) doSearch();
      return;
    }
    state.aiSelectBusy = true;
    state.aiSelectReason = '';
    render();
    const ctrl = new AbortController();
    state.selectAbort = ctrl;
    const timer = setTimeout(() => ctrl.abort(), 4800);
    try {
      const resp = await fetch('/api/ai/select-mods', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
        body: JSON.stringify(selectModsPayload(item)),
        signal: ctrl.signal,
      });
      const data = await resp.json().catch(() => ({}));
      if (token !== state.selectSeq) return;
      if (data && data.ok) {
        if (Array.isArray(data.selectedMods) && data.selectedMods.length) {
          state.aiAutoSelected = applySelectedMods(data);
          state.aiSelectReason = data.reason || '';
          state.aiSelectLatency = Number(data.latencyMs || 0);
        }
        state.aiVendorTrashHint = !!data.vendorTrash;
      }
    } catch (_) {
      if (token !== state.selectSeq) return;
    } finally {
      clearTimeout(timer);
    }
    if (token !== state.selectSeq) return;
    state.aiSelectBusy = false;
    doSearch();
  }

  async function refreshAnointBadge(item) {
    if (!item || !item.anointNotable) return;
    try {
      const resp = await fetch('/api/anoint?league=' + encodeURIComponent(state.league || '') + '&notable=' + encodeURIComponent(item.anointNotable));
      const data = await resp.json().catch(() => null);
      if (!data || !data.ok || state.item !== item) return;
      item.anointSummary = data.summary || '';
      const badge = document.getElementById('anoint-badge');
      if (badge && data.summary) badge.textContent = data.summary;
    } catch (_) { /* offline fallback keeps the notable name */ }
  }

  function switchToAppraisalFromHost() {
    window.dispatchEvent(new CustomEvent('poe2:switch-mode', { detail: { mode: 'price' } }));
  }

  function loadItemText(text, autoSearch) {
    switchToAppraisalFromHost();
    closeSettingsDrawer();
    const parsed = P.parsePoe2ItemText(text);
    if (!parsed.ok) {
      state.item = null;
      state.result = null;
      state.aiAdvice = null;
      state.error = '剪貼簿內容不是有效的《流亡黯道 2》裝備文字。請將滑鼠移到遊戲內裝備上再按 ' + (state.hotkey || 'Ctrl+3') + '。';
      render();
      return;
    }
    state.selectSeq += 1;
    if (state.selectAbort) {
      try { state.selectAbort.abort(); } catch (_) {}
      state.selectAbort = null;
    }
    const selectToken = state.selectSeq;
    state.aiSelectBusy = false;
    state.item = parsed;
    state.tolerance = 0.85;
    state.corruptedOnly = false;
    state.minSocketsOn = (parsed.sockets || 0) >= 3;
    state.ilvlMin = parsed.ilvl;
    state.ilvlFilterOn = parsed.ilvl != null && (
      ((parsed.rarity === 'Normal' || parsed.rarity === 'Magic') && parsed.ilvl >= 78) ||
      (parsed.rarity !== 'Unique' && parsed.ilvl >= 81)
    );
    state.error = null;
    state.cloudflareRequired = false;
    state.result = null;
    state.aiAdvice = null;
    state.aiAutoSelected = false;
    state.aiVendorTrashHint = false;
    state.aiSelectReason = '';
    state.aiError = null;
    render();
    if (parsed.anointNotable) refreshAnointBadge(parsed);
    if (autoSearch !== false) preselectThenSearch(selectToken);
  }

  // Host hooks exposed to Go WebView2 Eval()
  window.__poe2DesktopSwitchToAppraisal = () => switchToAppraisalFromHost();
  window.__poe2DesktopLoadItem = (text) => {
    let parsed = null;
    try { parsed = P.parsePoe2ItemText(text); } catch (_) { parsed = null; }
    const isTablet = parsed && parsed.ok && typeof window.__POE2_IS_TABLET__ === 'function' && window.__POE2_IS_TABLET__(parsed);
    const isWaystone = parsed && parsed.ok && typeof window.__POE2_IS_WAYSTONE__ === 'function' && window.__POE2_IS_WAYSTONE__(parsed);
    if (isTablet && typeof window.__POE2_TABLET_LOAD_ITEM__ === 'function') {
      if (typeof window.__POE2_SWITCH_MODE__ === 'function') window.__POE2_SWITCH_MODE__('tablet');
      window.__POE2_TABLET_LOAD_ITEM__(text);
      return;
    }
    if (isWaystone && typeof window.__POE2_WAYSTONE_LOAD_ITEM__ === 'function') {
      if (typeof window.__POE2_SWITCH_MODE__ === 'function') window.__POE2_SWITCH_MODE__('waystone');
      window.__POE2_WAYSTONE_LOAD_ITEM__(text);
      return;
    }
    const mode = typeof window.__POE2_CURRENT_MODE__ === 'function' ? window.__POE2_CURRENT_MODE__() : 'price';
    if (mode === 'bases' && typeof window.__POE2_BASES_LOAD_ITEM__ === 'function') {
      window.__POE2_BASES_LOAD_ITEM__(text);
      return;
    }
    loadItemText(text, true);
  };
  window.__poe2DesktopShowWelcome = (msg) => {
    switchToAppraisalFromHost();
    const text = String(msg || '').trim();
    if (!text) return;
    state.item = null;
    state.result = null;
    state.error = text;
    render();
  };
  window.__poe2DesktopSetHotkey = (name) => applyHotkeyLabel(String(name || 'Ctrl+3'));
  window.__poe2DesktopToast = (msg, isErr) => showOverlayToast(String(msg || ''), !!isErr);
  window.__poe2DesktopOpenArbRuns = (rem) => {
    if (typeof window.__POE2_SWITCH_MODE__ === 'function') {
      window.__POE2_SWITCH_MODE__('arbitrage');
    }
    if (typeof window.__POE2_ARB_SUBTAB__ === 'function') {
      window.__POE2_ARB_SUBTAB__('runs');
    }
    if (rem && typeof window.__poe2ArbRunReminder === 'function') {
      window.__poe2ArbRunReminder(rem);
    }
  };
  window.__poe2DesktopExtensionStatus = (connected) => {
    state.extensionConnected = !!connected;
    state.mode = connected ? 'extension' : (state.verifyReady ? 'webview' : 'direct');
    updateStatusDot();
  };
  window.__poe2DesktopVerifyResult = (ok) => {
    state.verifyReady = !!ok;
    if (ok) {
      state.cloudflareRequired = false;
      state.mode = state.extensionConnected ? 'extension' : 'webview';
    }
    updateStatusDot();
    if (ok) {
      loadLeagues();
      if (state.item) doSearch();
    }
  };
  window.__poe2DesktopVerifyReady = (ok) => {
    window.__poe2DesktopVerifyResult(ok);
  };
  window.__poe2DesktopVerifyOpened = (info) => {
    const ok = !!(info && info.ok);
    const msg = String((info && info.message) || '').trim();
    if (msg) showOverlayToast(msg, !ok);
  };


  function extractPriceRange(adv) {
    const rec = String((adv && adv.recommended) || '').trim();
    const qs = String((adv && adv.quickSell) || '').trim();
    const hb = String((adv && adv.highBall) || '').trim();
    let cur = '';
    for (const s of [rec, qs, hb]) {
      if (s.includes('神聖石')) { cur = '神聖石'; break; }
      if (s.includes('崇高石')) { cur = '崇高石'; break; }
      if (s.includes('混沌石')) { cur = '混沌石'; break; }
    }
    return { aiMin: qs || rec, aiMax: hb || rec, aiCurrency: cur };
  }

  async function submitFeedback(verdict, actualPriceOverride) {
    if (state.fbSaving || !state.item || !state.aiAdvice) return;
    state.fbVerdict = verdict || state.fbVerdict || 'accurate';
    const actualPrice = actualPriceOverride != null ? String(actualPriceOverride).trim() : String(state.fbActualPrice || '').trim();
    state.fbActualPrice = actualPrice;
    state.fbSaving = true;
    render();
    try {
      const it = state.item;
      const pr = extractPriceRange(state.aiAdvice);
      const keyMods = (it.mods || []).filter((m) => m.checked).slice(0, 5).map((m) => m.twText || m.text || '');
      const resp = await fetch('/api/experience/feedback', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          league: state.league,
          itemClass: it.itemClass || '',
          baseType: it.twBaseType || it.baseType || '',
          rarity: it.rarity || '',
          ilvl: it.ilvl || 0,
          keyMods,
          aiMin: pr.aiMin,
          aiMax: pr.aiMax,
          aiCurrency: pr.aiCurrency,
          verdict: state.fbVerdict,
          actualPrice,
        }),
      });
      const data = await resp.json().catch(() => ({}));
      if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
      state.fbSavedMsg = data.autoDistilling
        ? '✅ 已記錄並自動提煉賣貨經驗，Agent 下次估價會參考'
        : '✅ 已記錄，Agent 下次估價會參考';
      if (data.experience) state.expData = data.experience;
    } catch (err) {
      state.fbSavedMsg = '⚠️ 記錄失敗：' + (err.message || String(err));
    } finally {
      state.fbSaving = false;
      render();
    }
  }

  function renderFeedbackBar(adv) {
    if (!adv || !state.item) return null;
    const verdictBtn = (v, label) => h('button', {
      type: 'button',
      class: 'fb-btn' + (state.fbVerdict === v ? ' active' : ''),
      disabled: state.fbSaving,
      onclick: () => submitFeedback(v),
    }, label);

    return h('div', { class: 'ai-feedback-wrap' },
      h('div', { class: 'ai-feedback-bar' },
        verdictBtn('accurate', '👍 估得準'),
        verdictBtn('too_low', '📈 估低了'),
        verdictBtn('too_high', '📉 估高了'),
        h('input', {
          type: 'text',
          class: 'fb-input',
          placeholder: '實賣價：如 2.5 神聖石',
          value: state.fbActualPrice || '',
          oninput: (e) => { state.fbActualPrice = e.target.value; },
          onkeydown: (e) => { if (e.key === 'Enter') submitFeedback(state.fbVerdict || 'accurate', e.target.value); },
        }),
        h('button', {
          type: 'button',
          class: 'fb-btn fb-save',
          disabled: state.fbSaving,
          onclick: () => submitFeedback(state.fbVerdict || 'accurate'),
        }, state.fbSaving ? '…' : '儲存'),
      ),
      state.fbSavedMsg ? h('div', { class: 'fb-saved-msg' }, state.fbSavedMsg) : null,
    );
  }

  function setExpStatus(text, isErr) {
    const el = document.getElementById('exp-status');
    if (!el) return;
    if (!text) {
      el.style.display = 'none';
      el.textContent = '';
      return;
    }
    el.style.display = 'block';
    el.className = 'settings-status ' + (isErr ? 'err' : 'ok');
    el.textContent = text;
  }

  function fmtTimeShort(iso) {
    if (!iso || String(iso).startsWith('0001-')) return '尚未刷新';
    const d = new Date(iso);
    if (isNaN(d.getTime())) return '尚未刷新';
    return d.toLocaleString('zh-TW', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
  }

  function renderExperiencePanel() {
    const badge = document.getElementById('exp-league-badge');
    const meta = document.getElementById('exp-meta');
    const trendEl = document.getElementById('exp-trend');
    const listEl = document.getElementById('exp-lessons-list');
    if (!meta || !listEl) return;

    const exp = state.expData;
    if (badge) badge.textContent = state.league || '';
    const lessons = exp && Array.isArray(exp.marketLessons)
      ? exp.marketLessons.filter((l) => !(l && typeof l.text === 'string' && l.text.includes('尚未取得足夠高價樣本')))
      : [];
    const fbCount = exp && Array.isArray(exp.feedbackLog) ? exp.feedbackLog.length : 0;
    const refreshed = exp && exp.lastMarketRefresh && !String(exp.lastMarketRefresh).startsWith('0001-');
    const auto = state.expAuto || {};
    if (auto.syncing) {
      meta.textContent = '自動同步中…';
    } else if (refreshed) {
      meta.textContent = '上次同步 ' + fmtTimeShort(exp.lastMarketRefresh) + ' · 已累積 ' + lessons.length + ' 條經驗 · 實戰回饋 ' + fbCount + ' 筆';
    } else if (lessons.length || fbCount) {
      meta.textContent = '已累積 ' + lessons.length + ' 條經驗 · 實戰回饋 ' + fbCount + ' 筆 · 等待市集連線後自動同步';
    } else {
      meta.textContent = '等待擴充連線或首次查價後自動學習';
    }

    if (trendEl) {
      if (state.expTrend) {
        trendEl.style.display = 'block';
        trendEl.textContent = '💱 ' + state.expTrend;
      } else {
        trendEl.style.display = 'none';
      }
    }

    listEl.innerHTML = '';
    if (!lessons.length) {
      listEl.appendChild(h('div', { class: 'exp-empty-note' }, '尚未累積賽季經驗，開始查價或連線市集後將由 Agent 自動歸納'));
      return;
    }
    const srcTag = (src) => {
      if (src === 'manual') return { text: '自訂', cls: 'exp-tag manual' };
      if (src === 'user_feedback') return { text: '實戰', cls: 'exp-tag feedback' };
      if (src === 'agent_observation') return { text: '查價觀察', cls: 'exp-tag market' };
      if (src === 'market_compare') return { text: '市集對照', cls: 'exp-tag market' };
      return { text: '市場', cls: 'exp-tag market' };
    };
    for (const l of lessons) {
      const tag = srcTag(l.source);
      listEl.appendChild(h('div', { class: 'exp-lesson-item' },
        h('span', { class: tag.cls }, tag.text),
        h('span', { class: 'exp-lesson-text' }, l.text || ''),
        h('button', {
          type: 'button',
          class: 'exp-del-btn',
          title: '刪除此條經驗',
          onclick: () => deleteExperienceLesson(l.id),
        }, '×'),
      ));
    }
  }

  async function loadExperience() {
    try {
      const resp = await fetch('/api/experience?league=' + encodeURIComponent(state.league || ''), { cache: 'no-store' });
      const data = await resp.json();
      if (data && data.ok) {
        state.expData = data.experience;
        state.expTrend = data.currencyTrend || '';
        state.expAuto = { syncing: !!data.autoSyncing, tradeReachable: !!data.tradeReachable };
        renderExperiencePanel();
      }
    } catch (_) { /* ignore */ }
  }

  async function deleteExperienceLesson(id) {
    if (!id) return;
    try {
      const resp = await fetch('/api/experience/lesson?league=' + encodeURIComponent(state.league || '') + '&id=' + encodeURIComponent(id), { method: 'DELETE', headers: { 'Content-Type': 'application/json' } });
      const data = await resp.json();
      if (data && data.ok) {
        state.expData = data.experience;
        renderExperiencePanel();
      }
    } catch (err) {
      setExpStatus('刪除失敗：' + err.message, true);
    }
  }

  function bindChromeEvents() {
    document.getElementById('btn-close')?.addEventListener('click', hideOverlay);
    document.getElementById('btn-verify')?.addEventListener('click', openVerifyWindow);
    document.getElementById('btn-webpob')?.addEventListener('click', openWebPoBWindow);
    document.getElementById('btn-settings')?.addEventListener('click', () => {
      if (state.settingsOpen) closeSettingsDrawer();
      else openSettingsDrawer();
    });
    document.getElementById('btn-settings-close')?.addEventListener('click', closeSettingsDrawer);
    document.getElementById('settings-backdrop')?.addEventListener('click', closeSettingsDrawer);

    // Drag header
    const dragHeader = document.getElementById('drag-header');
    if (dragHeader) {
      dragHeader.addEventListener('mousedown', (e) => {
        if (e.button !== 0) return;
        if (e.target.closest('button, input, select, textarea, a')) return;
        dragHeader.classList.add('dragging');
        hostAction('drag-start').catch(() => {});
        const clearDrag = () => {
          dragHeader.classList.remove('dragging');
          window.removeEventListener('mouseup', clearDrag);
        };
        window.addEventListener('mouseup', clearDrag);
      });
    }

    // Settings: Hotkey immediate save
    const hkSel = document.getElementById('setting-hotkey');
    hkSel?.addEventListener('change', async () => {
      const next = hkSel.value;
      try {
        const resp = await fetch('/api/config', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ hotkey: next }),
        });
        const data = await resp.json();
        if (!resp.ok || !data.ok) throw new Error(data.error || '儲存失敗');
        applyHotkeyLabel(data.hotkey || next);
        showOverlayToast('已切換熱鍵為 ' + (data.hotkey || next), false);
      } catch (err) {
        hkSel.value = state.hotkey || 'Ctrl+3';
        showOverlayToast('熱鍵設定失敗：' + err.message, true);
      }
    });

    // Settings: Opacity live slider
    const opRange = document.getElementById('setting-opacity');
    const opVal = document.getElementById('setting-opacity-val');
    let opTimer = null;
    opRange?.addEventListener('input', () => {
      const pct = parseInt(opRange.value, 10) || 93;
      state.opacity = pct;
      if (opVal) opVal.textContent = pct + '%';
      clearTimeout(opTimer);
      opTimer = setTimeout(() => {
        fetch('/api/window/opacity', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ opacity: pct }),
        }).catch(() => {});
      }, 40);
    });

    const arbWatchInp = document.getElementById('setting-arb-watch');
    const arbWatchVal = document.getElementById('setting-arb-watch-val');
    arbWatchInp?.addEventListener('input', () => {
      const raw = parseInt(arbWatchInp.value, 10);
      if (arbWatchVal) arbWatchVal.textContent = (Number.isFinite(raw) ? raw : 10) + ' 分鐘';
    });

    // Settings: AI Provider preset auto-fill
    const provSel = document.getElementById('setting-ai-provider');
    const baseInp = document.getElementById('setting-ai-baseurl');
    const keyInp = document.getElementById('setting-ai-key');
    const modInp = document.getElementById('setting-ai-model');
    const effortSel = document.getElementById('setting-ai-reasoning-effort');

    provSel?.addEventListener('change', () => {
      const preset = AI_PRESETS[provSel.value];
      if (!preset) return;
      if (provSel.value !== 'custom') {
        if (baseInp) baseInp.value = preset.baseURL || '';
        if (modInp) modInp.value = preset.model || '';
        const regionInp = document.getElementById('setting-ai-region');
        const apiVerInp = document.getElementById('setting-ai-api-version');
        const vRegInp = document.getElementById('setting-ai-vertex-region');
        if (regionInp && preset.region) regionInp.value = preset.region;
        if (apiVerInp && preset.apiVersion) apiVerInp.value = preset.apiVersion;
        if (vRegInp && preset.vertexRegion) vRegInp.value = preset.vertexRegion;
      }
      syncAIProviderFields(provSel.value);
      setSettingsStatus('', false);
    });

    // Settings: Show/hide API key
    const toggleKeyBtn = document.getElementById('btn-toggle-key');
    toggleKeyBtn?.addEventListener('click', () => {
      if (!keyInp) return;
      keyInp.type = keyInp.type === 'password' ? 'text' : 'password';
      toggleKeyBtn.textContent = keyInp.type === 'password' ? '👁' : '🙈';
    });

    // Settings: Test connection
    const testBtn = document.getElementById('btn-ai-test');
    testBtn?.addEventListener('click', async () => {
      testBtn.disabled = true;
      testBtn.textContent = '測試中…';
      setSettingsStatus('正在測試 AI 連線…', false);
      try {
        const resp = await fetch('/api/ai/test', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            provider: provSel ? provSel.value : 'custom',
            baseURL: baseInp ? baseInp.value.trim() : '',
            apiKey: keyInp ? keyInp.value.trim() : '',
            hasKeyOverride: !!(keyInp && keyInp.value.trim()),
            model: modInp ? modInp.value.trim() : '',
            reasoningEffort: effortSel ? effortSel.value.trim() : '',
            accessKey: document.getElementById('setting-ai-access-key') ? document.getElementById('setting-ai-access-key').value.trim() : '',
            secretKey: document.getElementById('setting-ai-secret-key') ? document.getElementById('setting-ai-secret-key').value.trim() : '',
            sessionToken: document.getElementById('setting-ai-session-token') ? document.getElementById('setting-ai-session-token').value.trim() : '',
            region: document.getElementById('setting-ai-region') ? document.getElementById('setting-ai-region').value.trim() : '',
            apiVersion: document.getElementById('setting-ai-api-version') ? document.getElementById('setting-ai-api-version').value.trim() : '',
            vertexProject: document.getElementById('setting-ai-vertex-project') ? document.getElementById('setting-ai-vertex-project').value.trim() : '',
            vertexRegion: document.getElementById('setting-ai-vertex-region') ? document.getElementById('setting-ai-vertex-region').value.trim() : '',
            vertexJSON: document.getElementById('setting-ai-vertex-json') ? document.getElementById('setting-ai-vertex-json').value.trim() : '',
            hasAccessKeyOverride: !!(document.getElementById('setting-ai-access-key') && document.getElementById('setting-ai-access-key').value.trim()),
            hasSecretKeyOverride: !!(document.getElementById('setting-ai-secret-key') && document.getElementById('setting-ai-secret-key').value.trim()),
            hasSessionTokenOverride: !!(document.getElementById('setting-ai-session-token') && document.getElementById('setting-ai-session-token').value.trim()),
            hasVertexJSONOverride: !!(document.getElementById('setting-ai-vertex-json') && document.getElementById('setting-ai-vertex-json').value.trim()),
          }),
        });
        const data = await resp.json();
        if (!data.ok) {
          setSettingsStatus('連線失敗：' + (data.error || '未知錯誤'), true);
        } else {
          setSettingsStatus('✅ 連線成功！模型 ' + data.model + '（' + data.latencyMs + ' ms）', false);
        }
      } catch (err) {
        setSettingsStatus('連線測試失敗：' + err.message, true);
      } finally {
        testBtn.disabled = false;
        testBtn.textContent = '🔌 測試連線';
      }
    });

    // Settings: Save
    const saveBtn = document.getElementById('btn-settings-save');
    saveBtn?.addEventListener('click', async () => {
      saveBtn.disabled = true;
      try {
        const payload = {
          hotkey: hkSel ? hkSel.value : state.hotkey,
          opacity: opRange ? parseInt(opRange.value, 10) : state.opacity,
          aiProvider: provSel ? provSel.value : state.aiProvider,
          aiBaseURL: baseInp ? baseInp.value.trim() : '',
          aiAPIKey: keyInp ? keyInp.value.trim() : '',
          aiModel: modInp ? modInp.value.trim() : '',
          aiReasoningEffort: effortSel ? effortSel.value.trim() : '',
          aiAccessKey: document.getElementById('setting-ai-access-key') ? document.getElementById('setting-ai-access-key').value.trim() : '',
          aiSecretKey: document.getElementById('setting-ai-secret-key') ? document.getElementById('setting-ai-secret-key').value.trim() : '',
          aiSessionToken: document.getElementById('setting-ai-session-token') ? document.getElementById('setting-ai-session-token').value.trim() : '',
          aiRegion: document.getElementById('setting-ai-region') ? document.getElementById('setting-ai-region').value.trim() : '',
          aiAPIVersion: document.getElementById('setting-ai-api-version') ? document.getElementById('setting-ai-api-version').value.trim() : '',
          aiVertexProject: document.getElementById('setting-ai-vertex-project') ? document.getElementById('setting-ai-vertex-project').value.trim() : '',
          aiVertexRegion: document.getElementById('setting-ai-vertex-region') ? document.getElementById('setting-ai-vertex-region').value.trim() : '',
          aiVertexJSON: document.getElementById('setting-ai-vertex-json') ? document.getElementById('setting-ai-vertex-json').value.trim() : '',
          aiAutoSelectMods: document.getElementById('setting-ai-autoselect') ? document.getElementById('setting-ai-autoselect').checked : true,
          arbWatchMinutes: clampArbWatchMinutes(document.getElementById('setting-arb-watch') ? document.getElementById('setting-arb-watch').value : state.arbWatchMinutes),
          poeLogPath: document.getElementById('setting-poe-log') ? document.getElementById('setting-poe-log').value.trim() : '',
        };
        const resp = await fetch('/api/config', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const data = await resp.json();
        if (!resp.ok || !data.ok) throw new Error(data.error || '儲存失敗');
        state.hotkey = data.hotkey || state.hotkey;
        state.opacity = data.opacity || state.opacity;
        state.aiProvider = data.aiProvider || state.aiProvider;
        state.aiBaseURL = data.aiBaseURL || '';
        state.aiAPIKeyMasked = data.aiAPIKeyMasked || '';
        state.aiAPIKeyConfigured = !!data.aiAPIKeyConfigured;
        if (keyInp) {
          keyInp.value = '';
          keyInp.placeholder = state.aiAPIKeyConfigured
            ? ('已設定（' + (state.aiAPIKeyMasked || '****') + '），留空表示維持原 Key')
            : 'sk-...';
        }
        state.aiModel = data.aiModel || '';
        if (typeof data.aiReasoningEffort === 'string') state.aiReasoningEffort = data.aiReasoningEffort;
        state.aiConfigured = !!data.aiConfigured;
        state.aiAccessKeyMasked = data.aiAccessKeyMasked || '';
        state.aiAccessKeyConfigured = !!data.aiAccessKeyConfigured;
        state.aiSecretKeyConfigured = !!data.aiSecretKeyConfigured;
        state.aiSessionTokenConfigured = !!data.aiSessionTokenConfigured;
        state.aiRegion = data.aiRegion || '';
        state.aiAPIVersion = data.aiAPIVersion || '';
        state.aiVertexProject = data.aiVertexProject || '';
        state.aiVertexRegion = data.aiVertexRegion || '';
        state.aiVertexJSONConfigured = !!data.aiVertexJSONConfigured;
        ['setting-ai-access-key', 'setting-ai-secret-key', 'setting-ai-session-token', 'setting-ai-vertex-json'].forEach((id) => {
          const el = document.getElementById(id);
          if (el) el.value = '';
        });
        if (typeof data.arbWatchMinutes === 'number') {
          pushArbWatchMinutes(data.arbWatchMinutes);
          const watchInp = document.getElementById('setting-arb-watch');
          const watchVal = document.getElementById('setting-arb-watch-val');
          if (watchInp) watchInp.value = String(data.arbWatchMinutes);
          if (watchVal) watchVal.textContent = data.arbWatchMinutes + ' 分鐘';
        }
        updateStatusDot();
        setSettingsStatus('✅ 設定已儲存至本機 config.json', false);
        showOverlayToast('設定已儲存', false);
      } catch (err) {
        setSettingsStatus('儲存失敗：' + err.message, true);
      } finally {
        saveBtn.disabled = false;
      }
    });


    // Settings: Experience panel actions
    const expRefreshBtn = document.getElementById('btn-exp-refresh');
    expRefreshBtn?.addEventListener('click', async () => {
      expRefreshBtn.disabled = true;
      expRefreshBtn.textContent = '刷新中…';
      setExpStatus('正在採樣本賽季即時匯率與近期高價掛單…', false);
      try {
        const resp = await fetch('/api/experience/refresh?league=' + encodeURIComponent(state.league || ''), { method: 'POST', headers: { 'Content-Type': 'application/json' } });
        const data = await resp.json();
        if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
        state.expData = data.experience;
        state.expTrend = data.currencyTrend || '';
        renderExperiencePanel();
        setExpStatus('✅ 已更新本賽季市場經驗', false);
      } catch (err) {
        setExpStatus('刷新失敗：' + err.message, true);
      } finally {
        expRefreshBtn.disabled = false;
        expRefreshBtn.textContent = '🔄 立即重掃';
      }
    });

    const expDistillBtn = document.getElementById('btn-exp-distill');
    expDistillBtn?.addEventListener('click', async () => {
      expDistillBtn.disabled = true;
      expDistillBtn.textContent = '提煉中…';
      setExpStatus('正在整理本地實戰賣貨經驗…', false);
      try {
        const resp = await fetch('/api/experience/distill?league=' + encodeURIComponent(state.league || ''), { method: 'POST', headers: { 'Content-Type': 'application/json' } });
        const data = await resp.json();
        if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
        state.expData = data.experience;
        renderExperiencePanel();
        setExpStatus('✅ 已提煉最新實戰賣貨經驗', false);
      } catch (err) {
        setExpStatus('提煉失敗：' + err.message, true);
      } finally {
        expDistillBtn.disabled = false;
        expDistillBtn.textContent = '🧠 重新提煉實戰回饋';
      }
    });

    const expClearBtn = document.getElementById('btn-exp-clear');
    expClearBtn?.addEventListener('click', async () => {
      if (!window.confirm('確定要清空「' + (state.league || '') + '」賽季的所有市場經驗與實戰回饋紀錄嗎？')) return;
      try {
        const resp = await fetch('/api/experience?league=' + encodeURIComponent(state.league || ''), { method: 'DELETE', headers: { 'Content-Type': 'application/json' } });
        const data = await resp.json();
        if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
        state.expData = data.experience;
        state.expTrend = '';
        renderExperiencePanel();
        setExpStatus('✅ 已清空本賽季經驗', false);
      } catch (err) {
        setExpStatus('清空失敗：' + err.message, true);
      }
    });

    const expAddBtn = document.getElementById('btn-exp-add');
    const expManualInput = document.getElementById('exp-manual-input');
    const submitManualLesson = async () => {
      const text = expManualInput ? expManualInput.value.trim() : '';
      if (!text) return;
      if (expAddBtn) expAddBtn.disabled = true;
      try {
        const resp = await fetch('/api/experience/lesson', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ league: state.league, text, category: '自訂規則' }),
        });
        const data = await resp.json();
        if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
        if (expManualInput) expManualInput.value = '';
        state.expData = data.experience;
        renderExperiencePanel();
        setExpStatus('✅ 已新增自訂經驗規則', false);
      } catch (err) {
        setExpStatus('新增失敗：' + err.message, true);
      } finally {
        if (expAddBtn) expAddBtn.disabled = false;
      }
    };
    expAddBtn?.addEventListener('click', submitManualLesson);
    expManualInput?.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        submitManualLesson();
      }
    });

    // Keyboard shortcuts
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        if (state.settingsOpen) closeSettingsDrawer();
        else hideOverlay();
      }
    });

    document.addEventListener('paste', (e) => {
      const tag = (e.target && e.target.tagName) || '';
      if (tag === 'TEXTAREA' || tag === 'INPUT') return;
      const text = (e.clipboardData && e.clipboardData.getData('text/plain')) || '';
      if (P.looksLikeItem(text)) {
        e.preventDefault();
        loadItemText(text, true);
      }
    });
  }

  window.__POE2_GET_LEAGUE__ = () => state.league || P.DEFAULT_LEAGUE;
  bindChromeEvents();
  render();
  loadConfig();
  refreshStatusAndLeagues();
  setInterval(async () => {
    try {
      const r = await fetch('/api/status', { cache: 'no-store' });
      if (r.ok) {
        const j = await r.json();
        state.verifyReady = !!j.verifyReady;
        state.extensionConnected = !!j.extensionConnected;
        state.mode = j.mode || 'direct';
        if (typeof j.aiConfigured === 'boolean') state.aiConfigured = j.aiConfigured;
        if (j.version) applyAppVersion(j.version);
        updateStatusDot();
      }
    } catch (_) { /* ignore */ }
  }, 10000);
})();
