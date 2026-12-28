(() => {
  const $ = (id) => document.getElementById(id);
  const enabled = $('enabled');
  const s2t = $('s2tInput');
  const status = $('status');
  const bridgeStatus = $('bridgeStatus');
  const hint = $('hint');
  try {
    const ver = chrome.runtime.getManifest().version;
    const label = document.getElementById('ext-version');
    if (label && ver) label.textContent = 'v' + ver;
  } catch (_) { /* keep the fallback label */ }

  function modeValue() {
    const el = document.querySelector('input[name="mode"]:checked');
    return el ? el.value : 'zh';
  }
  function setMode(mode) {
    const el = document.querySelector('input[name="mode"][value="' + mode + '"]');
    if (el) el.checked = true;
  }

  function renderStatus(extra) {
    const D = globalThis.__POE2ZH_DICT__ || {};
    const c = D.counts || {};
    const lines = [
      '內建詞庫版本：' + (D.version || '未知'),
      '詞綴 stats：' + (c.stats ?? '?') + ' / ' + (c.statsTotal ?? '?'),
      '物品 items：' + (c.items ?? '?') + ' / ' + (c.itemsTotal ?? '?'),
      '通貨 static：' + (c.static ?? '?') + ' / ' + (c.staticTotal ?? '?'),
    ];
    if (extra) lines.push(extra);
    status.textContent = lines.join('\n');
    status.style.whiteSpace = 'pre-line';
  }

  if (bridgeStatus) {
    chrome.runtime.sendMessage({ type: 'getBridgeStatus' }, (res) => {
      if (chrome.runtime.lastError || !res) {
        bridgeStatus.textContent = '桌面浮窗連動：未偵測到桌面端';
        return;
      }
      bridgeStatus.textContent = res.connected
        ? '桌面浮窗連動：🟢 已連線（免登入查價通道）'
        : '桌面浮窗連動：未偵測到桌面端（啟動 PoE2PriceChecker.exe 後自動連線）';
    });
  }

  chrome.storage.local.get(['enabled', 'mode', 's2tInput', 'dictOverrideAt'], (data) => {
    enabled.checked = data.enabled !== false;
    s2t.checked = data.s2tInput !== false;
    let mode = data.mode || 'zh';
    if (data.enabled === false) mode = 'off';
    setMode(mode);
    renderStatus(data.dictOverrideAt ? '線上詞庫更新：' + new Date(data.dictOverrideAt).toLocaleString('zh-TW') : '');
  });

  function save() {
    const mode = modeValue();
    const on = enabled.checked && mode !== 'off';
    chrome.storage.local.set({
      enabled: on,
      mode: mode === 'off' ? 'zh' : mode,
      s2tInput: s2t.checked,
    });
    if (!enabled.checked) setMode('off');
  }

  enabled.addEventListener('change', () => {
    if (enabled.checked && modeValue() === 'off') setMode('zh');
    if (!enabled.checked) setMode('off');
    save();
  });
  s2t.addEventListener('change', save);
  document.querySelectorAll('input[name="mode"]').forEach((el) => {
    el.addEventListener('change', () => {
      enabled.checked = modeValue() !== 'off';
      save();
    });
  });

  $('openTrade').addEventListener('click', () => {
    chrome.tabs.create({ url: 'https://www.pathofexile.com/trade2/search/poe2' });
  });

  $('reload').addEventListener('click', () => {
    chrome.tabs.query({ active: true, currentWindow: true }, (tabs) => {
      const tab = tabs && tabs[0];
      if (tab && tab.id && /https:\/\/(www\.)?pathofexile\.com\/trade2\//.test(tab.url || '')) {
        chrome.tabs.reload(tab.id);
        hint.textContent = '已重新整理目前交易頁。';
      } else {
        hint.textContent = '目前分頁不是國際服交易市集。';
      }
    });
  });

  $('update').addEventListener('click', () => {
    const btn = $('update');
    btn.disabled = true;
    hint.textContent = '正在從 pathofexile.tw 更新詞庫…';
    chrome.runtime.sendMessage({ type: 'refreshDict' }, (res) => {
      btn.disabled = false;
      if (chrome.runtime.lastError) {
        hint.textContent = '更新失敗：' + chrome.runtime.lastError.message;
        return;
      }
      if (!res || !res.ok) {
        hint.textContent = '更新失敗：' + ((res && res.error) || '未知錯誤');
        return;
      }
      hint.textContent = '台服詞庫已更新。請重新整理交易頁。';
      renderStatus('線上詞庫更新：' + new Date(res.updatedAt).toLocaleString('zh-TW'));
    });
  });
})();
