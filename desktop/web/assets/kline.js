(() => {
  'use strict';

  const PALETTES = {
    'green-up': {
      up: '#0ecb81',
      down: '#f6465d',
      upFill: 'rgba(14, 203, 129, 0.28)',
      downFill: 'rgba(246, 70, 93, 0.28)',
      label: '綠漲紅跌',
    },
    'red-up': {
      up: '#f6465d',
      down: '#0ecb81',
      upFill: 'rgba(246, 70, 93, 0.28)',
      downFill: 'rgba(14, 203, 129, 0.28)',
      label: '紅漲綠跌',
    },
  };

  function getSavedPalette() {
    try {
      const v = localStorage.getItem('poe2_kline_palette');
      if (v === 'red-up' || v === 'green-up') return v;
    } catch (_) {}
    return 'green-up';
  }

  function savePalette(key) {
    try {
      localStorage.setItem('poe2_kline_palette', key);
    } catch (_) {}
  }

  function fmtPrice(v) {
    const n = Number(v);
    if (!Number.isFinite(n)) return '-';
    const abs = Math.abs(n);
    if (abs >= 1000) return n.toFixed(0);
    if (abs >= 100) return n.toFixed(1);
    if (abs >= 10) return n.toFixed(2);
    if (abs >= 1) return n.toFixed(3);
    return n.toFixed(4);
  }

  function fmtVol(v) {
    const n = Number(v);
    if (!Number.isFinite(n)) return '0';
    if (n >= 1000000) return (n / 1000000).toFixed(2) + 'M';
    if (n >= 1000) return (n / 1000).toFixed(1) + 'K';
    return n >= 10 ? n.toFixed(0) : n.toFixed(1);
  }

  function calcMA(candles, period) {
    const out = new Array(candles.length).fill(null);
    let sum = 0;
    for (let i = 0; i < candles.length; i++) {
      sum += candles[i].close;
      if (i >= period) sum -= candles[i - period].close;
      if (i >= period - 1) out[i] = sum / period;
    }
    return out;
  }

  class PoE2KlineChart {
    constructor(canvas, opts = {}) {
      this.canvas = canvas;
      this.ctx = canvas.getContext('2d');
      this.candles = [];
      this.timeframe = '1h';
      this.showMA = opts.showMA !== false;
      this.paletteKey = opts.paletteKey || getSavedPalette();
      this.onHover = typeof opts.onHover === 'function' ? opts.onHover : null;

      // View window (indices into this.candles) for zoom/pan
      this.viewStart = 0;
      this.viewEnd = 0;

      // Crosshair state
      this.hoverIdx = -1;
      this.hoverY = null;
      this.dragging = false;
      this.dragStartX = 0;
      this.dragStartViewStart = 0;

      this._bindEvents();
    }

    setData(candles, timeframe) {
      this.candles = Array.isArray(candles) ? candles : [];
      this.timeframe = timeframe || '1h';
      this.viewStart = 0;
      this.viewEnd = this.candles.length;
      this.hoverIdx = -1;
      this.hoverY = null;
      this.draw();
    }

    setOptions({ showMA, paletteKey }) {
      if (typeof showMA === 'boolean') this.showMA = showMA;
      if (paletteKey && PALETTES[paletteKey]) {
        this.paletteKey = paletteKey;
        savePalette(paletteKey);
      }
      this.draw();
    }

    setHoverIndex(idx) {
      if (idx >= 0 && idx < this.candles.length) {
        this.hoverIdx = idx;
        this.hoverY = null;
        this.draw();
        if (this.onHover) {
          this.onHover(this.candles[idx], idx > 0 ? this.candles[idx - 1] : null, idx);
        }
      } else {
        this.hoverIdx = -1;
        this.hoverY = null;
        this.draw();
        if (this.onHover) this.onHover(null, null, -1);
      }
    }

    _bindEvents() {
      const c = this.canvas;
      this._onMouseMove = (e) => {
        if (this._destroyed || !this.candles.length) return;
        const rect = c.getBoundingClientRect();
        const x = e.clientX - rect.left;
        const y = e.clientY - rect.top;

        if (this.dragging) {
          const visCount = Math.max(1, this.viewEnd - this.viewStart);
          const plotW = Math.max(1, rect.width - 74);
          const dxBars = Math.round(((this.dragStartX - x) / plotW) * visCount);
          let ns = this.dragStartViewStart + dxBars;
          ns = Math.max(0, Math.min(this.candles.length - visCount, ns));
          this.viewStart = ns;
          this.viewEnd = ns + visCount;
          this.draw();
          return;
        }

        const idx = this._xToIndex(x, rect.width);
        this.hoverIdx = idx;
        this.hoverY = y;
        this.draw();
        if (this.onHover && idx >= 0 && idx < this.candles.length) {
          this.onHover(this.candles[idx], idx > 0 ? this.candles[idx - 1] : null, idx);
        }
      };

      this._onMouseLeave = () => {
        if (this._destroyed) return;
        this.dragging = false;
        this.hoverIdx = -1;
        this.hoverY = null;
        this.draw();
        if (this.onHover) this.onHover(null, null, -1);
      };

      this._onMouseDown = (e) => {
        if (this._destroyed || e.button !== 0 || this.candles.length <= 2) return;
        const rect = c.getBoundingClientRect();
        this.dragging = true;
        this.dragStartX = e.clientX - rect.left;
        this.dragStartViewStart = this.viewStart;
      };

      this._onWindowMouseUp = () => {
        this.dragging = false;
      };

      this._onWheel = (e) => {
        if (this._destroyed || this.candles.length <= 6) return;
        e.preventDefault();
        const visCount = this.viewEnd - this.viewStart;
        const delta = e.deltaY > 0 ? 3 : -3;
        const minBars = Math.min(8, this.candles.length);
        const newCount = Math.max(minBars, Math.min(this.candles.length, visCount + delta));
        if (newCount === visCount) return;
        // Anchor zoom to right edge (latest candle)
        this.viewEnd = Math.min(this.candles.length, this.viewEnd);
        this.viewStart = Math.max(0, this.viewEnd - newCount);
        this.draw();
      };

      c.addEventListener('mousemove', this._onMouseMove);
      c.addEventListener('mouseleave', this._onMouseLeave);
      c.addEventListener('mousedown', this._onMouseDown);
      window.addEventListener('mouseup', this._onWindowMouseUp);
      c.addEventListener('wheel', this._onWheel, { passive: false });
    }

    destroy() {
      if (this._destroyed) return;
      this._destroyed = true;
      if (this._onWindowMouseUp) {
        window.removeEventListener('mouseup', this._onWindowMouseUp);
        this._onWindowMouseUp = null;
      }
      if (this.canvas) {
        if (this._onMouseMove) this.canvas.removeEventListener('mousemove', this._onMouseMove);
        if (this._onMouseLeave) this.canvas.removeEventListener('mouseleave', this._onMouseLeave);
        if (this._onMouseDown) this.canvas.removeEventListener('mousedown', this._onMouseDown);
        if (this._onWheel) this.canvas.removeEventListener('wheel', this._onWheel);
      }
      this._onMouseMove = null;
      this._onMouseLeave = null;
      this._onMouseDown = null;
      this._onWheel = null;
      this.onHover = null;
      this.candles = [];
      this.ctx = null;
      this.canvas = null;
    }

    _xToIndex(x, width) {
      const padLeft = 10;
      const padRight = 64;
      const plotW = Math.max(1, width - padLeft - padRight);
      const visCount = Math.max(1, this.viewEnd - this.viewStart);
      const rel = (x - padLeft) / plotW;
      if (rel < 0 || rel > 1) return -1;
      const offset = Math.min(visCount - 1, Math.max(0, Math.floor(rel * visCount)));
      return this.viewStart + offset;
    }

    draw() {
      const canvas = this.canvas;
      const ctx = this.ctx;
      if (!canvas || !ctx) return;

      const rect = canvas.getBoundingClientRect();
      const width = Math.max(300, Math.floor(rect.width || canvas.clientWidth || 680));
      const height = Math.max(220, Math.floor(rect.height || canvas.clientHeight || 300));
      const dpr = Math.min(window.devicePixelRatio || 1, 2.5);

      if (canvas.width !== Math.floor(width * dpr) || canvas.height !== Math.floor(height * dpr)) {
        canvas.width = Math.floor(width * dpr);
        canvas.height = Math.floor(height * dpr);
      }

      ctx.save();
      ctx.scale(dpr, dpr);

      // Dark exchange terminal background
      ctx.fillStyle = '#0d1016';
      ctx.fillRect(0, 0, width, height);

      if (!this.candles.length) {
        ctx.fillStyle = '#8b95a5';
        ctx.font = '13px "Microsoft YaHei UI", "Segoe UI", sans-serif';
        ctx.textAlign = 'center';
        ctx.fillText('暫無此交易對 K 線資料', width / 2, height / 2);
        ctx.restore();
        return;
      }

      const pal = PALETTES[this.paletteKey] || PALETTES['green-up'];
      const padLeft = 10;
      const padRight = 64;
      const padTop = 26;
      const padBottom = 22;
      const plotW = width - padLeft - padRight;
      const totalPlotH = height - padTop - padBottom;
      const priceH = Math.floor(totalPlotH * 0.72);
      const volGap = 10;
      const volTop = padTop + priceH + volGap;
      const volH = Math.max(28, totalPlotH - priceH - volGap);

      const vis = this.candles.slice(this.viewStart, this.viewEnd);
      const n = vis.length;
      if (!n) {
        ctx.restore();
        return;
      }

      // Compute MAs on full series for continuity
      const p1 = this.timeframe === '1d' ? 5 : 3;
      const p2 = this.timeframe === '1d' ? 10 : 6;
      const ma1Full = calcMA(this.candles, p1);
      const ma2Full = calcMA(this.candles, p2);
      const ma1 = ma1Full.slice(this.viewStart, this.viewEnd);
      const ma2 = ma2Full.slice(this.viewStart, this.viewEnd);

      // Price range
      let minP = Infinity;
      let maxP = -Infinity;
      let maxV = 0;
      for (let i = 0; i < n; i++) {
        const b = vis[i];
        if (b.low < minP) minP = b.low;
        if (b.high > maxP) maxP = b.high;
        if (b.volume > maxV) maxV = b.volume;
        if (this.showMA) {
          if (ma1[i] !== null) { minP = Math.min(minP, ma1[i]); maxP = Math.max(maxP, ma1[i]); }
          if (ma2[i] !== null) { minP = Math.min(minP, ma2[i]); maxP = Math.max(maxP, ma2[i]); }
        }
      }
      if (!Number.isFinite(minP) || !Number.isFinite(maxP)) {
        ctx.restore();
        return;
      }
      const span = maxP - minP;
      const padP = span > 0 ? span * 0.08 : Math.max(maxP * 0.05, 0.1);
      minP = Math.max(0, minP - padP);
      maxP = maxP + padP;
      if (maxV <= 0) maxV = 1;

      const yOfPrice = (p) => padTop + ((maxP - p) / (maxP - minP)) * priceH;
      const priceOfY = (y) => maxP - ((y - padTop) / priceH) * (maxP - minP);
      const step = plotW / n;
      const xOfIdx = (i) => padLeft + (i + 0.5) * step;

      // 1. Subtle horizontal price gridlines + right-axis price labels
      const gridRows = 4;
      ctx.strokeStyle = 'rgba(255, 255, 255, 0.055)';
      ctx.lineWidth = 1;
      ctx.font = '11px "JetBrains Mono", "Consolas", monospace';
      ctx.fillStyle = '#8b95a5';
      ctx.textAlign = 'left';
      ctx.textBaseline = 'middle';

      for (let g = 0; g <= gridRows; g++) {
        const y = Math.round(padTop + (priceH * g) / gridRows) + 0.5;
        ctx.beginPath();
        ctx.moveTo(padLeft, y);
        ctx.lineTo(padLeft + plotW, y);
        ctx.stroke();

        const pVal = maxP - ((maxP - minP) * g) / gridRows;
        ctx.fillText(fmtPrice(pVal), padLeft + plotW + 6, y);
      }

      // Vertical time gridlines + bottom axis labels
      const labelStep = Math.max(1, Math.ceil(n / 6));
      ctx.textAlign = 'center';
      ctx.textBaseline = 'top';
      for (let i = 0; i < n; i += labelStep) {
        const x = Math.round(xOfIdx(i)) + 0.5;
        ctx.strokeStyle = 'rgba(255, 255, 255, 0.04)';
        ctx.beginPath();
        ctx.moveTo(x, padTop);
        ctx.lineTo(x, volTop + volH);
        ctx.stroke();

        const lbl = vis[i].time_label || '';
        const shortLbl = this.timeframe === '1h' && lbl.length > 6 ? lbl.slice(6) : lbl;
        ctx.fillStyle = '#7e8899';
        ctx.fillText(shortLbl, x, volTop + volH + 5);
      }

      // Divider line between price pane and volume pane + right-axis border
      ctx.strokeStyle = 'rgba(200, 164, 93, 0.2)';
      ctx.beginPath();
      ctx.moveTo(padLeft, volTop - 4.5);
      ctx.lineTo(width, volTop - 4.5);
      ctx.moveTo(padLeft + plotW + 0.5, padTop);
      ctx.lineTo(padLeft + plotW + 0.5, volTop + volH);
      ctx.stroke();

      // Subtle volume max label
      ctx.fillStyle = '#6f7989';
      ctx.textAlign = 'left';
      ctx.textBaseline = 'top';
      ctx.fillText('量 ' + fmtVol(maxV), padLeft + plotW + 6, volTop);

      // 2. Volume bars
      const bodyW = Math.max(3, Math.min(18, Math.floor(step * 0.64)));
      for (let i = 0; i < n; i++) {
        const b = vis[i];
        const isUp = b.close >= b.open;
        const cx = xOfIdx(i);
        const vh = Math.max(2, (b.volume / maxV) * volH);
        const vy = volTop + volH - vh;
        ctx.fillStyle = isUp ? pal.upFill : pal.downFill;
        ctx.fillRect(Math.round(cx - bodyW / 2), Math.round(vy), bodyW, Math.round(vh));
        ctx.fillStyle = isUp ? pal.up : pal.down;
        ctx.fillRect(Math.round(cx - bodyW / 2), Math.round(vy), bodyW, 1.5);
      }

      // 3. Candlesticks (wicks + bodies)
      for (let i = 0; i < n; i++) {
        const b = vis[i];
        const isUp = b.close >= b.open;
        const color = isUp ? pal.up : pal.down;
        const cx = Math.round(xOfIdx(i)) + 0.5;
        const yHigh = yOfPrice(b.high);
        const yLow = yOfPrice(b.low);
        const yOpen = yOfPrice(b.open);
        const yClose = yOfPrice(b.close);

        // Wick
        ctx.strokeStyle = color;
        ctx.lineWidth = 1.2;
        ctx.beginPath();
        ctx.moveTo(cx, yHigh);
        ctx.lineTo(cx, yLow);
        ctx.stroke();

        // Body
        const topY = Math.min(yOpen, yClose);
        const bH = Math.max(2, Math.abs(yClose - yOpen));
        ctx.fillStyle = color;
        ctx.fillRect(Math.round(cx - bodyW / 2), Math.round(topY), bodyW, Math.round(bH));
      }

      // 4. Moving average lines
      if (this.showMA) {
        const drawLine = (arr, color) => {
          ctx.strokeStyle = color;
          ctx.lineWidth = 1.4;
          ctx.beginPath();
          let started = false;
          for (let i = 0; i < n; i++) {
            if (arr[i] === null) continue;
            const x = xOfIdx(i);
            const y = yOfPrice(arr[i]);
            if (!started) {
              ctx.moveTo(x, y);
              started = true;
            } else {
              ctx.lineTo(x, y);
            }
          }
          ctx.stroke();
        };
        drawLine(ma1, '#f0b90b');
        drawLine(ma2, '#9c7cf8');
      }

      // 5. Current price dashed line + right-axis price pill
      const last = vis[n - 1];
      const lastY = yOfPrice(last.close);
      const lastUp = last.close >= last.open;
      const lastColor = lastUp ? pal.up : pal.down;

      ctx.save();
      ctx.setLineDash([4, 3]);
      ctx.strokeStyle = lastColor;
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(padLeft, Math.round(lastY) + 0.5);
      ctx.lineTo(padLeft + plotW, Math.round(lastY) + 0.5);
      ctx.stroke();
      ctx.restore();

      this._drawAxisPill(ctx, padLeft + plotW + 2, lastY, 60, 18, fmtPrice(last.close), lastColor, '#0d1016');

      // 6. MA legend at top-left
      const focusLocalIdx = (this.hoverIdx >= this.viewStart && this.hoverIdx < this.viewEnd)
        ? (this.hoverIdx - this.viewStart)
        : (n - 1);
      if (this.showMA) {
        ctx.font = '11px "JetBrains Mono", "Consolas", monospace';
        ctx.textAlign = 'left';
        ctx.textBaseline = 'middle';
        const v1 = ma1[focusLocalIdx] !== null ? fmtPrice(ma1[focusLocalIdx]) : '-';
        const v2 = ma2[focusLocalIdx] !== null ? fmtPrice(ma2[focusLocalIdx]) : '-';
        ctx.fillStyle = '#f0b90b';
        ctx.fillText('MA' + p1 + ': ' + v1, padLeft + 4, 13);
        ctx.fillStyle = '#9c7cf8';
        ctx.fillText('MA' + p2 + ': ' + v2, padLeft + 92, 13);
      }

      // 7. Interactive Crosshair
      if (this.hoverIdx >= this.viewStart && this.hoverIdx < this.viewEnd) {
        const li = this.hoverIdx - this.viewStart;
        const b = vis[li];
        const cx = Math.round(xOfIdx(li)) + 0.5;
        const cy = (this.hoverY !== null && this.hoverY >= padTop && this.hoverY <= padTop + priceH)
          ? Math.round(this.hoverY) + 0.5
          : Math.round(yOfPrice(b.close)) + 0.5;

        ctx.save();
        ctx.setLineDash([3, 3]);
        ctx.strokeStyle = 'rgba(235, 208, 140, 0.55)';
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(cx, padTop);
        ctx.lineTo(cx, volTop + volH);
        ctx.moveTo(padLeft, cy);
        ctx.lineTo(padLeft + plotW, cy);
        ctx.stroke();
        ctx.restore();

        // Highlight dot on candle close
        ctx.fillStyle = '#ebd08c';
        ctx.beginPath();
        ctx.arc(cx, yOfPrice(b.close), 3, 0, Math.PI * 2);
        ctx.fill();

        // Live right-axis Y price pill
        const cursorPrice = (this.hoverY !== null && this.hoverY >= padTop && this.hoverY <= padTop + priceH)
          ? priceOfY(this.hoverY)
          : b.close;
        this._drawAxisPill(ctx, padLeft + plotW + 2, cy, 60, 18, fmtPrice(cursorPrice), '#2b3344', '#f5f1e8');

        // Live bottom-axis X time pill
        const tLbl = b.time_label || '';
        const tw = Math.max(58, tLbl.length * 6.8 + 10);
        const tx = Math.max(padLeft, Math.min(padLeft + plotW - tw, cx - tw / 2));
        this._drawAxisPill(ctx, tx, volTop + volH + 11, tw, 17, tLbl, '#2b3344', '#f5f1e8');
      }

      ctx.restore();
    }

    _drawAxisPill(ctx, x, centerY, w, h, text, bg, fg) {
      const y = Math.round(centerY - h / 2);
      ctx.fillStyle = bg;
      ctx.beginPath();
      ctx.roundRect(x, y, w, h, 3);
      ctx.fill();
      ctx.fillStyle = fg;
      ctx.font = 'bold 10.5px "JetBrains Mono", "Consolas", monospace';
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      ctx.fillText(text, x + w / 2, y + h / 2 + 0.5);
    }
  }

  window.PoE2KlineChart = PoE2KlineChart;
  window.PoE2KlinePalettes = PALETTES;
  window.PoE2KlineGetPalette = getSavedPalette;
})();
