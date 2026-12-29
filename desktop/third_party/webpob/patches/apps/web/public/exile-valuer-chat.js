/**
 * Right-side chat dock for 流亡估價師's local WebPoB window.
 * Polls /api/webpob/session and posts /api/webpob/chat. Not a WebPoB official UI.
 */
(function () {
  'use strict';
  if (window.__exileValuerChatReady) return;
  window.__exileValuerChatReady = true;

  var DOCK_W = 380;
  var POLL_MS = 500;
  var COLLAPSE_KEY = 'exileValuerChatCollapsed';

  var state = {
    messages: [],
    chatRunning: false,
    sending: false,
    chatStartedAt: 0,
    chatStatusTw: '',
    chatActivity: [],
    collapsed: false,
  };
  var pollTimer = 0;

  function $(id) {
    return document.getElementById(id);
  }

  function readCollapsed() {
    try {
      return localStorage.getItem(COLLAPSE_KEY) === '1';
    } catch (e) {
      return false;
    }
  }

  function writeCollapsed(on) {
    try {
      localStorage.setItem(COLLAPSE_KEY, on ? '1' : '0');
    } catch (e) { /* ignore */ }
  }

  function injectStyle() {
    if ($('exile-valuer-chat-style')) return;
    var css = [
      '#exile-valuer-chat-dock{position:fixed;top:82px;right:0;bottom:0;width:' + DOCK_W + 'px;z-index:2147483001;',
      'display:flex;flex-direction:column;background:#15120e;border-left:1px solid #5a4626;color:#f5f1e8;',
      'font:14px/1.5 "Microsoft YaHei UI","Segoe UI",sans-serif;pointer-events:auto;}',
      '#exile-valuer-chat-dock.collapsed{width:40px;background:transparent;border-left:0;pointer-events:none;}',
      '#exile-valuer-chat-dock.collapsed .ev-chat-body{display:none;}',
      '#exile-valuer-chat-toggle,#exile-valuer-chat-open{flex:0 0 auto;height:32px;padding:0 10px;border:1px solid #5a4626;background:#1d1812;color:#ebd08c;',
      'font-size:12px;cursor:pointer;border-radius:6px;pointer-events:auto;}',
      '#exile-valuer-chat-open{display:none;position:absolute;top:12px;right:0;width:40px;height:88px;padding:8px 0;',
      'writing-mode:vertical-rl;letter-spacing:2px;border-radius:6px 0 0 6px;}',
      '#exile-valuer-chat-dock.collapsed #exile-valuer-chat-open{display:block;}',
      '.ev-chat-body{display:flex;flex-direction:column;flex:1;min-height:0;}',
      '.ev-chat-header{display:flex;align-items:center;gap:8px;padding:10px 12px;border-bottom:1px solid #5a4626;',
      'background:linear-gradient(180deg,#1d1812 0%,#15120e 100%);}',
      '.ev-chat-title{flex:1;font-weight:700;color:#ebd08c;font-size:14px;}',
      '.ev-chat-log{flex:1;min-height:0;overflow-y:auto;padding:12px;display:flex;flex-direction:column;gap:10px;}',
      '.ev-chat-empty{color:#d4ccbc;font-size:13px;}',
      '.ev-msg{max-width:95%;display:flex;flex-direction:column;gap:3px;}',
      '.ev-msg.user{align-self:flex-end;}',
      '.ev-msg.agent{align-self:flex-start;}',
      '.ev-msg-role{font-size:11px;font-weight:700;color:#ebd08c;}',
      '.ev-msg.user .ev-msg-role{text-align:right;color:#7ab3ff;}',
      '.ev-msg-text{padding:8px 10px;border-radius:8px;background:#1a1714;border:1px solid #33291c;white-space:pre-wrap;word-break:break-word;}',
      '.ev-msg.agent .ev-msg-text{border-color:#5a4626;}',
      '.ev-chat-live{display:none;margin:0 12px 8px;padding:8px 10px;border:1px solid #5a4626;border-radius:6px;background:#12100e;}',
      '.ev-chat-live.active{display:block;}',
      '.ev-live-row{display:flex;align-items:center;gap:8px;}',
      '.ev-live-dot{width:8px;height:8px;border-radius:50%;background:#7ab3ff;flex:0 0 auto;',
      'animation:ev-live-pulse 1.2s ease-out infinite;}',
      '@keyframes ev-live-pulse{0%{box-shadow:0 0 0 0 rgba(122,179,255,.55)}70%{box-shadow:0 0 0 8px rgba(122,179,255,0)}100%{box-shadow:0 0 0 0 rgba(122,179,255,0)}}',
      '.ev-live-status{flex:1;font-size:13px;color:#7ab3ff;}',
      '.ev-live-elapsed{font-size:11px;color:#d4ccbc;white-space:nowrap;}',
      '.ev-live-activity{margin:6px 0 0 16px;padding:0;font-size:12px;color:#d4ccbc;}',
      '.ev-chat-compose{display:flex;gap:8px;align-items:flex-end;padding:0 12px 10px;}',
      '.ev-chat-compose textarea{flex:1;min-height:72px;resize:vertical;padding:8px;background:#12100e;border:1px solid #33291c;',
      'border-radius:6px;color:#f5f1e8;font:13px/1.45 inherit;}',
      '.ev-chat-compose button{padding:8px 14px;background:#c8a45d;color:#12100e;border:0;border-radius:6px;font-weight:700;cursor:pointer;}',
      '.ev-chat-compose button:disabled,.ev-chat-compose textarea:disabled{opacity:.55;cursor:not-allowed;}',
      '.ev-chat-import{margin:0 12px 12px;font-size:12px;color:#d4ccbc;}',
      '.ev-chat-import textarea{width:100%;min-height:48px;margin-top:6px;padding:6px;background:#12100e;border:1px solid #33291c;',
      'border-radius:6px;color:#f5f1e8;font:12px/1.4 inherit;}',
      'body.exile-valuer-chat-open #root{margin-right:' + DOCK_W + 'px;}',
      'body.exile-valuer-chat-open #exile-valuer-webpob-chrome{right:' + DOCK_W + 'px;}',
    ].join('');
    var el = document.createElement('style');
    el.id = 'exile-valuer-chat-style';
    el.textContent = css;
    document.head.appendChild(el);
  }

  function applyLayout() {
    var dock = $('exile-valuer-chat-dock');
    if (!dock) return;
    dock.classList.toggle('collapsed', state.collapsed);
    document.body.classList.toggle('exile-valuer-chat-open', !state.collapsed);
    var btn = $('exile-valuer-chat-toggle');
    if (btn) btn.textContent = '收合';
    var chrome = $('exile-valuer-webpob-chrome');
    if (chrome) chrome.style.right = state.collapsed ? '0' : DOCK_W + 'px';
    var root = $('root');
    if (root) root.style.marginRight = state.collapsed ? '0' : DOCK_W + 'px';
  }

  function renderLog() {
    var host = $('exile-valuer-chat-log');
    if (!host) return;
    host.replaceChildren();
    if (!state.messages.length) {
      var empty = document.createElement('div');
      empty.className = 'ev-chat-empty';
      empty.textContent = '直接說你想玩的 BD。沒配置 AI 時會告訴你：這個功能需要 AI 支援。請先在設定中配置 AI。';
      host.appendChild(empty);
      return;
    }
    state.messages.forEach(function (m) {
      var wrap = document.createElement('div');
      wrap.className = 'ev-msg ' + (m.role === 'user' ? 'user' : 'agent');
      var role = document.createElement('div');
      role.className = 'ev-msg-role';
      role.textContent = m.role === 'user' ? '你' : 'Agent';
      var text = document.createElement('div');
      text.className = 'ev-msg-text';
      text.textContent = m.text || '';
      wrap.appendChild(role);
      wrap.appendChild(text);
      host.appendChild(wrap);
    });
    host.scrollTop = host.scrollHeight;
  }

  function renderLive() {
    var host = $('exile-valuer-chat-live');
    if (!host) return;
    var running = !!(state.chatRunning || state.sending);
    host.classList.toggle('active', running);
    host.replaceChildren();
    if (!running) return;
    var row = document.createElement('div');
    row.className = 'ev-live-row';
    var dot = document.createElement('span');
    dot.className = 'ev-live-dot';
    var status = document.createElement('span');
    status.className = 'ev-live-status';
    status.textContent = state.chatStatusTw || '正在思考流派方向…';
    var elapsed = document.createElement('span');
    elapsed.className = 'ev-live-elapsed';
    var started = Number(state.chatStartedAt) || Date.now();
    elapsed.textContent = Math.max(0, Math.floor((Date.now() - started) / 1000)) + ' 秒';
    row.appendChild(dot);
    row.appendChild(status);
    row.appendChild(elapsed);
    host.appendChild(row);
    if (state.chatActivity && state.chatActivity.length) {
      var ul = document.createElement('ul');
      ul.className = 'ev-live-activity';
      state.chatActivity.forEach(function (line) {
        var li = document.createElement('li');
        li.textContent = line;
        ul.appendChild(li);
      });
      host.appendChild(ul);
    }
  }

  function setBusy(on) {
    var ta = $('exile-valuer-chat-input');
    var btn = $('exile-valuer-chat-send');
    var busy = !!(on || state.chatRunning || state.sending);
    if (ta) ta.disabled = busy;
    if (btn) btn.disabled = busy;
  }

  function pollSession() {
    fetch('/api/webpob/session', { cache: 'no-store', headers: { Accept: 'application/json' } })
      .then(function (resp) { return resp.json(); })
      .then(function (data) {
        if (!data || !data.ok) return;
        if (Array.isArray(data.messages) && data.messages.length) state.messages = data.messages;
        state.chatRunning = !!data.chatRunning;
        if (data.chatStartedAt) state.chatStartedAt = data.chatStartedAt;
        state.chatStatusTw = data.chatStatusTw || state.chatStatusTw;
        state.chatActivity = Array.isArray(data.chatActivity) ? data.chatActivity : state.chatActivity;
        renderLog();
        renderLive();
        setBusy(false);
      })
      .catch(function () { /* keep polling */ });
  }

  function sendChat() {
    if (state.chatRunning || state.sending) return;
    var ta = $('exile-valuer-chat-input');
    var importEl = $('exile-valuer-chat-import');
    var message = ta && 'value' in ta ? String(ta.value || '').trim() : '';
    var xml = importEl && 'value' in importEl ? String(importEl.value || '').trim() : '';
    if (!message) return;
    ta.value = '';
    state.messages = state.messages.concat([{ role: 'user', text: message }]);
    state.sending = true;
    state.chatRunning = true;
    state.chatStartedAt = Date.now();
    state.chatStatusTw = '正在思考流派方向…';
    state.chatActivity = ['正在思考流派方向…'];
    renderLog();
    renderLive();
    setBusy(true);
    pollSession();
    fetch('/api/webpob/chat', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ message: message, xml: xml }),
    }).then(function (resp) {
      if (!resp.ok) {
        return resp.json().catch(function () { return {}; }).then(function (errBody) {
          var msg = errBody && errBody.error && errBody.error.message ? errBody.error.message : ('HTTP ' + resp.status);
          throw new Error(msg);
        });
      }
      return resp.json();
    }).then(function (data) {
      if (data && Array.isArray(data.messages)) state.messages = data.messages;
      renderLog();
      pollSession();
    }).catch(function (err) {
      state.messages = state.messages.concat([{ role: 'agent', text: '配裝失敗：' + (err && err.message ? err.message : err) }]);
      renderLog();
    }).finally(function () {
      state.sending = false;
      setBusy(false);
      renderLive();
      pollSession();
    });
  }

  function injectDock() {
    if ($('exile-valuer-chat-dock')) return;
    injectStyle();
    state.collapsed = readCollapsed();
    var dock = document.createElement('div');
    dock.id = 'exile-valuer-chat-dock';
    dock.setAttribute('data-testid', 'exile-valuer-chat-dock');
    dock.innerHTML = [
      '<button type="button" id="exile-valuer-chat-open" aria-label="展開聊天">展開聊天</button>',
      '<div class="ev-chat-body">',
      '  <div class="ev-chat-header">',
      '    <div class="ev-chat-title">BD 研究大師 · 聊天配裝</div>',
      '    <button type="button" id="exile-valuer-chat-toggle" aria-label="收合聊天">收合</button>',
      '  </div>',
      '  <div id="exile-valuer-chat-log" class="ev-chat-log"></div>',
      '  <div id="exile-valuer-chat-live" class="ev-chat-live"></div>',
      '  <div class="ev-chat-compose">',
      '    <textarea id="exile-valuer-chat-input" rows="3" placeholder="說說你想玩的配裝"></textarea>',
      '    <button type="button" id="exile-valuer-chat-send">發送</button>',
      '  </div>',
      '  <details class="ev-chat-import">',
      '    <summary>既有配裝（可選，XML 或分享碼）</summary>',
      '    <textarea id="exile-valuer-chat-import" rows="2" placeholder="空白則從本機空白 PoE2 配裝開始"></textarea>',
      '  </details>',
      '</div>',
    ].join('');
    document.body.appendChild(dock);

    function onToggle() {
      state.collapsed = !state.collapsed;
      writeCollapsed(state.collapsed);
      applyLayout();
    }
    var toggle = $('exile-valuer-chat-toggle');
    var openBtn = $('exile-valuer-chat-open');
    if (toggle) toggle.addEventListener('click', onToggle);
    if (openBtn) openBtn.addEventListener('click', onToggle);

    var send = $('exile-valuer-chat-send');
    if (send) send.addEventListener('click', sendChat);
    var input = $('exile-valuer-chat-input');
    if (input) {
      input.addEventListener('keydown', function (ev) {
        if (ev.key === 'Enter' && !ev.shiftKey) {
          ev.preventDefault();
          sendChat();
        }
      });
    }
    applyLayout();
    renderLog();
    pollSession();
    window.setInterval(pollSession, POLL_MS);
  }

  function boot() {
    injectDock();
  }
  if (document.body) boot();
  else document.addEventListener('DOMContentLoaded', boot, { once: true });
})();
