'use strict';
(() => {
  const $ = (s, r = document) => r.querySelector(s);
  const $$ = (s, r = document) => Array.from(r.querySelectorAll(s));

  const TOKEN = new URLSearchParams(location.search).get('t') || sessionStorage.getItem('hlg-token') || '';
  if (TOKEN) sessionStorage.setItem('hlg-token', TOKEN);

  const S = {
    strings: {}, lang: 'en', languages: [], options: null, defaults: null, presets: {},
    links: {}, tints: [], browserMode: false, tab: 'create',
    source: null, frame: 0, current: null, customSize: false,
    games: [], running: [], targets: new Set(), targetsTouched: false, gamesLoaded: false,
    viewer: null, busy: false, pending: false, pvZoom: 'fit', pvBg: 'checker', wallURL: '',
  };

  // ------------------------------------------------------------ helpers
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  function t(key, ...args) {
    let s = S.strings[key];
    if (s == null) return key;
    args.forEach((a, i) => { s = s.split('{' + i + '}').join(String(a)); });
    return s;
  }

  async function api(path, body, opts = {}) {
    const headers = { 'X-Token': TOKEN };
    let payload;
    if (opts.raw) {
      headers['Content-Type'] = 'application/octet-stream';
      if (opts.filename) headers['X-Filename'] = encodeURIComponent(opts.filename);
      payload = body;
    } else {
      headers['Content-Type'] = 'application/json';
      payload = JSON.stringify(body || {});
    }
    let res;
    try {
      res = await fetch('/api/' + path, { method: 'POST', headers, body: payload });
    } catch (_) {
      throw new Error(t('err.connection'));
    }
    let data = null;
    try { data = await res.json(); } catch (_) { /* empty body */ }
    if (!res.ok) {
      const err = new Error((data && data.error) || res.statusText);
      err.code = data && data.code;
      throw err;
    }
    return data || {};
  }

  function toast(msg, kind = 'ok', ms = 4500) {
    const el = document.createElement('div');
    el.className = 'toast ' + kind;
    el.textContent = msg;
    $('#toasts').appendChild(el);
    setTimeout(() => {
      el.style.transition = 'opacity .3s';
      el.style.opacity = '0';
      setTimeout(() => el.remove(), 320);
    }, ms);
  }

  const fmtBytes = n => (n < 1024 ? n + ' B' : (n / 1024).toFixed(1) + ' KB');
  const allMods = () => S.games.flatMap(g => g.mods.map(m => ({ ...m, inst: g })));
  const modName = p => { const m = allMods().find(x => x.path === p); return m ? m.name : p; };

  function applyI18n(root = document) {
    $$('[data-i18n]', root).forEach(el => { el.textContent = t(el.dataset.i18n); });
    $$('[data-i18n-html]', root).forEach(el => { el.innerHTML = t(el.dataset.i18nHtml); });
    $$('[data-i18n-title]', root).forEach(el => { el.title = t(el.dataset.i18nTitle); });
    $$('[data-i18n-ph]', root).forEach(el => { el.placeholder = t(el.dataset.i18nPh); });
    document.documentElement.lang = S.lang;
    document.title = 'HL Graffiti — ' + t('app.tagline');
  }

  // ------------------------------------------------------------ options
  function fmtOpt(key, v) {
    switch (key) {
      case 'zoom': case 'ditherAmount': return Math.round(v * 100) + '%';
      case 'offsetX': case 'offsetY': return (v > 0 ? '+' : '') + Math.round(v * 100);
      case 'gamma': return Number(v).toFixed(2);
      case 'shrinkEdges': return v + ' px';
      case 'brightness': case 'contrast': case 'saturation': return (v > 0 ? '+' : '') + v;
      default: return String(v);
    }
  }

  function bindOptions() {
    $$('[data-opt]').forEach(el => {
      const key = el.dataset.opt;
      if (el.classList.contains('seg')) {
        el.addEventListener('click', e => {
          const b = e.target.closest('button[data-val]');
          if (b) setOpt(key, b.dataset.val);
        });
        return;
      }
      const ev = el.type === 'range' || el.type === 'color' ? 'input' : 'change';
      el.addEventListener(ev, () => {
        let v = el.type === 'checkbox' ? el.checked : el.value;
        if (el.type === 'range' || el.type === 'number') v = parseFloat(v);
        setOpt(key, v);
      });
    });
  }

  function setOpt(key, v, delay) {
    S.options[key] = v;
    syncControls();
    scheduleConvert(delay);
  }

  function sizeValue() {
    const o = S.options;
    if (!o.width || !o.height) return 'auto';
    const v = o.width + 'x' + o.height;
    if (!S.customSize && (S.presets[o.sizeLimit] || []).some(p => p.w + 'x' + p.h === v)) return v;
    return 'custom';
  }

  function renderSizePresets() {
    const o = S.options;
    const sel = $('#sizePreset');
    const auto = S.current && !o.width ? t('size.auto', S.current.width + '×' + S.current.height) : t('size.autoShort');
    let html = `<option value="auto">${esc(auto)}</option>`;
    for (const p of S.presets[o.sizeLimit] || []) html += `<option value="${p.w}x${p.h}">${p.w} × ${p.h}</option>`;
    html += `<option value="custom">${esc(t('size.custom'))}</option>`;
    sel.innerHTML = html;
    sel.value = sizeValue();
  }

  function syncControls() {
    const o = S.options;
    $$('[data-opt]').forEach(el => {
      const v = o[el.dataset.opt];
      if (el.classList.contains('seg')) {
        $$('button', el).forEach(b => b.classList.toggle('active', b.dataset.val === String(v)));
      } else if (el.type === 'checkbox') {
        el.checked = !!v;
      } else if (document.activeElement !== el || el.type === 'range') {
        el.value = v;
      }
    });
    $$('output[data-for]').forEach(out => { out.textContent = fmtOpt(out.dataset.for, o[out.dataset.for]); });
    document.body.dataset.mode = o.mode;
    document.body.dataset.removebg = o.removeBg;
    document.body.dataset.dither = o.dither;
    renderSizePresets();
    const custom = sizeValue() === 'custom';
    $('#customSize').classList.toggle('hidden', !custom);
    if (custom) {
      $('#customW').value = o.width;
      $('#customH').value = o.height;
    }
    $('#limitHint').textContent = t(o.sizeLimit === 'large' ? 'size.largeHint' : 'size.classicHint');
    $$('.swatch').forEach(s => s.classList.toggle('active', s.dataset.hex === String(o.tint).toLowerCase()));
  }

  function renderSwatches() {
    const box = $('#swatches');
    box.innerHTML = '';
    for (const c of S.tints) {
      const b = document.createElement('button');
      b.className = 'swatch';
      b.style.background = c.hex;
      b.dataset.hex = c.hex.toLowerCase();
      b.title = t('color.' + c.id);
      b.onclick = () => setOpt('tint', c.hex, 0);
      box.appendChild(b);
    }
    syncControls();
  }

  // ------------------------------------------------------------ convert & preview
  let convTimer = 0;
  function scheduleConvert(delay = 110) {
    if (!S.source) return;
    clearTimeout(convTimer);
    convTimer = setTimeout(runConvert, delay);
  }

  async function runConvert() {
    if (!S.source) return;
    if (S.busy) { S.pending = true; return; }
    S.busy = true;
    S.pending = false;
    const spin = setTimeout(() => $('#pvBusy').classList.remove('hidden'), 160);
    try {
      S.current = await api('convert', { options: S.options, frame: S.frame });
      renderPreview();
    } catch (e) {
      S.current = null;
      renderPreview();
      showStageError(e.message);
    } finally {
      clearTimeout(spin);
      $('#pvBusy').classList.add('hidden');
      S.busy = false;
      if (S.pending) runConvert();
    }
  }

  function showStageError(msg) {
    $('#pvEmpty').classList.add('hidden');
    const el = $('#pvError');
    el.textContent = msg;
    el.classList.remove('hidden');
  }

  function renderPreview() {
    const c = S.current;
    const img = $('#pvImg');
    $('#pvError').classList.add('hidden');
    $('#pvEmpty').classList.toggle('hidden', !!c || !!S.source);
    img.classList.toggle('hidden', !c);
    $('#pvBanner').classList.toggle('hidden', !(c && c.origin === 'viewer'));
    const info = $('#pvInfo');
    const warn = $('#pvWarn');
    info.innerHTML = '';
    warn.innerHTML = '';
    if (!c) {
      if (!S.source) $('#pvEmpty').classList.remove('hidden');
      renderSizePresets();
      return;
    }
    img.src = c.preview;
    applyZoom();
    const chips = [`<span class="chip"><b>${c.width} × ${c.height}</b> px</span>`];
    if (c.kind === 'gradient') {
      chips.push(`<span class="chip"><i class="dot" style="background:${esc(c.tint)}"></i>${esc(t('pv.kindGradient'))}</span>`);
    } else {
      chips.push(`<span class="chip">${esc(t('pv.kindColor'))} · ${esc(t('pv.colors', c.colors))}</span>`);
    }
    chips.push(`<span class="chip">${esc(t('pv.transparent', Math.round(c.transparent * 100)))}</span>`);
    chips.push(`<span class="chip">tempdecal.wad · <b>${esc(fmtBytes(c.fileSize))}</b></span>`);
    chips.push(`<span class="chip ok">✓ ${esc(t('pv.valid'))}</span>`);
    info.innerHTML = chips.join('');
    for (const w of c.warnings || []) {
      const li = document.createElement('li');
      li.textContent = t(w);
      warn.appendChild(li);
    }
    if (c.origin === 'viewer') $('#pvBannerText').textContent = t('pv.fromViewer', c.name);
    renderSizePresets();
  }

  function applyZoom() {
    const c = S.current;
    if (!c) return;
    const img = $('#pvImg');
    const stage = $('#stage');
    let scale;
    if (S.pvZoom === 'fit') {
      const aw = stage.clientWidth - 48;
      const ah = stage.clientHeight - 48;
      scale = Math.max(1, Math.min(aw / c.width, ah / c.height));
      if (scale >= 2) scale = Math.floor(scale * 2) / 2;
    } else {
      scale = Number(S.pvZoom);
    }
    img.style.width = Math.round(c.width * scale) + 'px';
    img.style.height = Math.round(c.height * scale) + 'px';
  }

  function setPvBg(bg) {
    S.pvBg = bg;
    const st = $('#stage');
    st.classList.remove('bg-checker', 'bg-wall', 'bg-dark', 'bg-light');
    st.classList.add('bg-' + bg);
    st.style.backgroundImage = bg === 'wall' ? `url(${S.wallURL})` : '';
    $$('#pvBg button').forEach(b => b.classList.toggle('active', b.dataset.val === bg));
  }

  // A procedural brick wall to judge the spray in a game-like setting.
  function makeWall() {
    const c = document.createElement('canvas');
    c.width = c.height = 256;
    const g = c.getContext('2d');
    g.fillStyle = '#4a4038';
    g.fillRect(0, 0, 256, 256);
    const bw = 64, bh = 32;
    for (let row = 0; row < 8; row++) {
      const off = row % 2 ? -32 : 0;
      for (let col = 0; col < 5; col++) {
        const x = off + col * bw;
        const k = ((row * 7 + (col % 4) * 3) % 5) * 7;
        g.fillStyle = `rgb(${118 + k},${100 + k * 0.8},${84 + k * 0.6})`;
        g.fillRect(x + 2, row * bh + 2, bw - 4, bh - 4);
      }
    }
    const id = g.getImageData(0, 0, 256, 256);
    let seed = 7;
    for (let i = 0; i < id.data.length; i += 4) {
      seed = (seed * 16807) % 2147483647;
      const n = ((seed / 2147483647) - 0.5) * 26;
      id.data[i] += n; id.data[i + 1] += n; id.data[i + 2] += n;
    }
    g.putImageData(id, 0, 0);
    return c.toDataURL();
  }

  // ------------------------------------------------------------ source
  function renderSource() {
    const s = S.source;
    $('#dzEmpty').classList.toggle('hidden', !!s);
    $('#dzLoaded').classList.toggle('hidden', !s);
    $('#frameField').classList.toggle('hidden', !s || s.frames <= 1);
    if (!s) return;
    $('#srcThumb').src = s.thumb;
    $('#srcName').textContent = s.name;
    $('#srcInfo').textContent = t('src.info', s.width, s.height, s.format) + (s.frames > 1 ? ' · ' + t('src.frames', s.frames) : '');
    if (s.frames > 1) {
      const fr = $('#frame');
      fr.max = s.frames - 1;
      fr.value = S.frame;
      updateFrameLabel();
    }
  }

  function updateFrameLabel() {
    const s = S.source;
    const lbl = s.labels && s.labels[S.frame];
    $('#frameOut').textContent = (S.frame + 1) + ' / ' + s.frames + (lbl && s.format !== 'GIF' ? ' · ' + lbl : '');
  }

  async function loadFile(file) {
    if (!file) return;
    if (/\.hpk$/i.test(file.name)) {
      switchTab('viewer');
      openViewerFile(file);
      return;
    }
    $('#pvBusy').classList.remove('hidden');
    try {
      const r = await api('load-image', file, { raw: true, filename: file.name || 'clipboard.png' });
      S.source = r;
      S.frame = 0;
      S.current = null;
      renderSource();
      renderPreview();
      switchTab('create');
      await runConvert();
    } catch (e) {
      toast(e.message, 'err', 7000);
    } finally {
      $('#pvBusy').classList.add('hidden');
    }
  }

  // ------------------------------------------------------------ install / save
  async function install() {
    if (!S.current) return toast(t('inst.nothing'), 'warn');
    const targets = [...S.targets];
    if (!targets.length) return toast(t('inst.noTarget'), 'warn');
    const btn = $('#btnInstall');
    btn.disabled = true;
    try {
      const r = await api('install', { targets, readOnly: $('#optReadOnly').checked, backup: $('#optBackup').checked });
      const ok = r.results.filter(x => x.ok).map(x => modName(x.path));
      if (ok.length) toast(t('inst.done', ok.join(', ')), 'ok', 6000);
      for (const b of r.results.filter(x => !x.ok)) toast(t('inst.failed', modName(b.path), b.error), 'err', 9000);
      if (r.running && r.running.length) toast(t('inst.running'), 'warn', 9000);
      loadGames(true);
    } catch (e) {
      toast(e.message, 'err');
    } finally {
      btn.disabled = false;
    }
  }

  function handleSaved(r) {
    if (!r || r.canceled) return;
    if (r.path) {
      toast(t('saved', r.path), 'ok');
      return;
    }
    if (r.download) {
      const bin = atob(r.download.data);
      const bytes = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
      const url = URL.createObjectURL(new Blob([bytes]));
      const a = document.createElement('a');
      a.href = url;
      a.download = r.download.name;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
    }
  }

  async function save(kind) {
    if (!S.current) return toast(t('err.nothing'), 'warn');
    try { handleSaved(await api('save', { kind })); } catch (e) { toast(e.message, 'err'); }
  }

  function renderTargets() {
    const box = $('#targets');
    if (!S.gamesLoaded) {
      box.innerHTML = `<div class="hint">${esc(t('inst.searching'))}</div>`;
      return;
    }
    const mods = allMods();
    if (!mods.length) {
      box.innerHTML = `<div class="note">${esc(t('inst.noGames'))} <a href="#" data-goto="games">${esc(t('inst.addGame'))}</a></div>`;
      return;
    }
    box.innerHTML = '';
    const multi = S.games.length > 1;
    for (const m of mods) {
      const on = S.targets.has(m.path);
      const el = document.createElement('label');
      el.className = 'target' + (on ? ' on' : '');
      el.title = m.path;
      el.innerHTML = `<input type="checkbox" ${on ? 'checked' : ''}>
        <div class="t-thumb checker">${m.thumb ? `<img src="${m.thumb}" alt="">` : ''}</div>
        <div class="t-text"><b>${esc(m.name)}</b><small>${esc(multi ? m.inst.name + ' · ' : '')}${esc(m.dir)}${m.spray.readOnly ? ' · 🔒' : ''}</small></div>`;
      el.querySelector('input').addEventListener('change', ev => {
        S.targetsTouched = true;
        if (ev.target.checked) S.targets.add(m.path); else S.targets.delete(m.path);
        el.classList.toggle('on', ev.target.checked);
      });
      box.appendChild(el);
    }
  }

  // ------------------------------------------------------------ games
  async function loadGames(quiet) {
    try {
      setGames(await api('games'));
    } catch (e) {
      if (!quiet) toast(e.message, 'err');
    }
  }

  function setGames(r) {
    S.games = r.installs || [];
    S.running = r.running || [];
    S.gamesLoaded = true;
    const paths = allMods().map(m => m.path);
    S.targets = new Set([...S.targets].filter(p => paths.includes(p)));
    if (!S.targets.size && !S.targetsTouched) {
      const mods = allMods();
      const pick = mods.find(m => m.dir.toLowerCase() === 'cstrike') || mods.find(m => m.dir.toLowerCase() === 'valve') || mods[0];
      if (pick) S.targets.add(pick.path);
    }
    renderTargets();
    renderGames();
    renderQuick();
    const warn = allMods().some(m => m.cfg.found && m.cfg.allowUpload === '0');
    $('#gamesBadge').classList.toggle('hidden', !warn);
  }

  function renderGames() {
    const list = $('#gamesList');
    const rn = $('#runningNote');
    rn.classList.toggle('hidden', !S.running.length);
    if (S.running.length) rn.textContent = t('games.running', S.running.join(', '));
    if (!S.gamesLoaded) {
      list.innerHTML = `<div class="empty">${esc(t('inst.searching'))}</div>`;
      return;
    }
    if (!S.games.length) {
      list.innerHTML = `<div class="empty">${esc(t('games.none'))}</div>`;
      return;
    }
    list.innerHTML = '';
    for (const g of S.games) {
      const sec = document.createElement('div');
      sec.className = 'install';
      sec.innerHTML = `<div class="install-head"><h3>${esc(g.name)}</h3>
        <span class="badge ${esc(g.source)}">${esc(t('games.source.' + g.source))}</span>
        <span class="path">${esc(g.root)}</span>
        ${g.source === 'custom' ? `<button class="btn small ghost danger" data-act="remove">${esc(t('games.remove'))}</button>` : ''}</div>
        <div class="mods"></div>`;
      const rm = sec.querySelector('[data-act=remove]');
      if (rm) rm.onclick = () => removeGame(g.root);
      const mods = sec.querySelector('.mods');
      for (const m of g.mods) mods.appendChild(modCard(m));
      list.appendChild(sec);
    }
  }

  function modCard(m) {
    const el = document.createElement('div');
    el.className = 'mod';
    const st = m.spray;
    const cfg = m.cfg;
    const chips = [];
    if (st.exists && st.valid) {
      chips.push(`<span class="chip"><b>${st.width}×${st.height}</b> · ${esc(t(st.kind === 'gradient' ? 'pv.kindGradient' : 'pv.kindColor'))}</span>`);
      chips.push(st.readOnly
        ? `<span class="chip ok">🔒 ${esc(t('games.locked'))}</span>`
        : `<span class="chip warn">${esc(t('games.unlocked'))}</span>`);
    } else if (st.exists) {
      chips.push(`<span class="chip bad">${esc(t('games.invalidSpray', st.errorCode ? t('err.wad.' + st.errorCode) : st.error))}</span>`);
    }
    if (cfg.found) {
      chips.push(cfg.allowUpload === '0'
        ? `<span class="chip bad">${esc(t('games.uploadOff'))}</span>`
        : `<span class="chip ok">${esc(t('games.uploadOn'))}</span>`);
      if (cfg.allowDownload === '0') chips.push(`<span class="chip warn">${esc(t('games.downloadOff'))}</span>`);
      chips.push(cfg.sprayKeys && cfg.sprayKeys.length
        ? `<span class="chip">${esc(t('games.sprayKey', cfg.sprayKeys.join(', ')))}</span>`
        : `<span class="chip warn">${esc(t('games.noSprayKey'))}</span>`);
    }
    el.innerHTML = `<div class="mod-top">
        <div class="mod-thumb checker">${m.thumb ? `<img src="${m.thumb}" alt="">` : `<div class="none">${esc(t('games.noSpray'))}</div>`}</div>
        <div class="mod-info"><div class="mod-name">${esc(m.name)}</div><div class="mod-dir">${esc(m.dir)}</div><div class="mod-chips">${chips.join('')}</div></div>
      </div>
      <div class="mod-actions"></div>`;
    const acts = el.querySelector('.mod-actions');
    const add = (label, fn, cls = '') => {
      const b = document.createElement('button');
      b.className = 'btn small ' + cls;
      b.textContent = label;
      b.onclick = fn;
      acts.appendChild(b);
    };
    if (cfg.found && (cfg.allowUpload === '0' || cfg.allowDownload === '0')) add(t('games.fixCfg'), () => modAction(m, 'fix-cfg'), 'primary');
    if (st.exists) add(t(st.readOnly ? 'games.unlock' : 'games.lock'), () => modAction(m, st.readOnly ? 'unlock' : 'lock'));
    if (st.hasBackup) add(t('games.restore'), () => modAction(m, 'restore'));
    if (st.valid) add(t('games.export'), () => modAction(m, 'export'));
    if (st.hpakSize > 0) {
      add(t('games.viewHpak'), () => { switchTab('viewer'); openModFile(m, 'custom.hpk'); });
      add(t('games.clearHpak'), () => { if (confirm(t('games.clearHpakConfirm'))) modAction(m, 'clear-hpak'); }, 'ghost danger');
    }
    add(t('games.openFolder'), () => modAction(m, 'open'), 'ghost');
    return el;
  }

  async function modAction(m, action) {
    try {
      const r = await api('mod-action', { path: m.path, action });
      if (action === 'export') { handleSaved(r); return; }
      const msg = { lock: 'games.lockedMsg', unlock: 'games.unlockedMsg', restore: 'games.restoredMsg', 'fix-cfg': 'games.cfgFixed', 'clear-hpak': 'games.hpakCleared' }[action];
      if (msg) toast(t(msg), 'ok');
      if (action !== 'open') loadGames(true);
    } catch (e) {
      toast(e.message, 'err', 8000);
    }
  }

  async function removeGame(root) {
    try { setGames(await api('games/remove', { root })); } catch (e) { toast(e.message, 'err'); }
  }

  // ------------------------------------------------------------ viewer
  function renderQuick() {
    const box = $('#quickSources');
    box.innerHTML = '';
    const items = [];
    for (const m of allMods()) for (const f of m.files) items.push({ m, f });
    if (!items.length) return;
    const lbl = document.createElement('span');
    lbl.className = 'label';
    lbl.textContent = t('viewer.quick');
    box.appendChild(lbl);
    for (const { m, f } of items) {
      const b = document.createElement('button');
      b.className = 'btn small';
      b.textContent = m.dir + ' · ' + t('viewer.file.' + f);
      b.title = m.path;
      b.onclick = () => openModFile(m, f);
      box.appendChild(b);
    }
  }

  async function openModFile(m, file) {
    try { renderViewer(await api('viewer/open-mod', { path: m.path, file })); } catch (e) { toast(e.message, 'err'); }
  }

  async function openViewerFile(file) {
    try {
      renderViewer(await api('viewer/open-file', file, { raw: true, filename: file.name }));
    } catch (e) {
      toast(e.message, 'err');
    }
  }

  function renderViewer(r) {
    S.viewer = r;
    if (!r) return;
    $('#viewerTitle').textContent = t('viewer.count', r.title, r.items.length);
    const empty = $('#viewerEmpty');
    empty.classList.toggle('hidden', r.items.length > 0);
    empty.textContent = t('viewer.noSprays');
    const grid = $('#viewerGrid');
    grid.innerHTML = '';
    for (const it of r.items) {
      const el = document.createElement('div');
      el.className = 'vitem';
      const kind = it.kind === 'gradient'
        ? `<span class="chip"><i class="dot" style="background:${esc(it.tint)}"></i>${esc(t('pv.kindGradient'))}</span>`
        : `<span class="chip">${esc(t('pv.colors', it.colors))}</span>`;
      el.innerHTML = `<div class="v-thumb checker"><img src="${it.thumb}" alt=""></div>
        <div class="v-name" title="${esc(it.md5 || it.name)}">${esc(it.name)}</div>
        <div class="v-meta"><span class="chip"><b>${it.width}×${it.height}</b></span>${kind}</div>
        <div class="v-actions"></div>`;
      const acts = el.querySelector('.v-actions');
      const add = (label, fn, cls = '') => {
        const b = document.createElement('button');
        b.className = 'btn small ' + cls;
        b.textContent = label;
        b.onclick = fn;
        acts.appendChild(b);
      };
      add(t('viewer.use'), () => viewerUse(it, 'install'), 'primary');
      add(t('viewer.edit'), () => viewerUse(it, 'edit'));
      add(t('viewer.png'), () => viewerSave(it, 'png'));
      add(t('viewer.wad'), () => viewerSave(it, 'wad'));
      grid.appendChild(el);
    }
  }

  async function viewerUse(it, mode) {
    try {
      const r = await api('viewer/use', { id: it.id, mode });
      switchTab('create');
      if (mode === 'edit') {
        S.source = r.source;
        S.frame = 0;
        S.current = null;
        renderSource();
        renderPreview();
        await runConvert();
      } else {
        S.current = r.current;
        renderPreview();
        toast(t('viewer.used'), 'ok', 6000);
      }
    } catch (e) {
      toast(e.message, 'err');
    }
  }

  async function viewerSave(it, kind) {
    try { handleSaved(await api('viewer/save', { id: it.id, mode: kind })); } catch (e) { toast(e.message, 'err'); }
  }

  // ------------------------------------------------------------ tabs, language, links
  function switchTab(name) {
    S.tab = name;
    document.body.dataset.tab = name;
    $$('.tab').forEach(b => b.classList.toggle('active', b.dataset.tab === name));
    $$('.pane').forEach(p => p.classList.toggle('active', p.id === 'pane-' + name));
    if (name === 'games') loadGames(true);
    if (name === 'create') requestAnimationFrame(applyZoom);
  }

  function renderLangSwitch() {
    const box = $('#langSwitch');
    box.innerHTML = '';
    for (const l of S.languages) {
      const b = document.createElement('button');
      b.textContent = l.code.toUpperCase();
      b.title = l.name;
      b.classList.toggle('active', l.code === S.lang);
      b.onclick = () => setLang(l.code);
      box.appendChild(b);
    }
  }

  async function setLang(code) {
    try {
      const r = await api('lang', { lang: code });
      S.lang = r.lang;
      S.strings = r.strings;
      renderAll();
    } catch (e) {
      toast(e.message, 'err');
    }
  }

  function renderAll() {
    applyI18n();
    renderLangSwitch();
    renderSwatches();
    syncControls();
    renderSource();
    renderPreview();
    renderTargets();
    renderGames();
    renderQuick();
    if (S.viewer) renderViewer(S.viewer);
  }

  async function openLink(url) {
    if (!url) return;
    try { await api('open-url', { url }); } catch (_) { window.open(url, '_blank', 'noopener'); }
  }

  // ------------------------------------------------------------ wiring
  function bindUI() {
    $$('.tab').forEach(b => { b.onclick = () => switchTab(b.dataset.tab); });

    const fileInput = $('#fileInput');
    const dz = $('#dropzone');
    dz.onclick = () => fileInput.click();
    dz.onkeydown = e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); fileInput.click(); } };
    fileInput.onchange = e => { loadFile(e.target.files[0]); e.target.value = ''; };

    $('#frame').addEventListener('input', e => {
      S.frame = Number(e.target.value);
      updateFrameLabel();
      scheduleConvert(60);
    });

    $('#sizePreset').addEventListener('change', e => {
      const v = e.target.value;
      const o = S.options;
      if (v === 'auto') {
        S.customSize = false;
        o.width = 0; o.height = 0;
      } else if (v === 'custom') {
        S.customSize = true;
        o.width = S.current ? S.current.width : 128;
        o.height = S.current ? S.current.height : 112;
      } else {
        S.customSize = false;
        [o.width, o.height] = v.split('x').map(Number);
      }
      syncControls();
      scheduleConvert(0);
    });
    for (const id of ['#customW', '#customH']) {
      $(id).addEventListener('change', () => {
        const fix = v => Math.min(256, Math.max(16, Math.round((Number(v) || 16) / 16) * 16));
        S.customSize = true;
        S.options.width = fix($('#customW').value);
        S.options.height = fix($('#customH').value);
        syncControls();
        scheduleConvert(0);
      });
    }

    $('#btnRotL').onclick = () => setOpt('rotate', (S.options.rotate + 270) % 360, 0);
    $('#btnRotR').onclick = () => setOpt('rotate', (S.options.rotate + 90) % 360, 0);
    $('#btnResetFrame').onclick = () => {
      Object.assign(S.options, { zoom: 1, offsetX: 0, offsetY: 0, rotate: 0, flipH: false, flipV: false });
      syncControls();
      scheduleConvert(0);
    };
    $('#btnResetAdj').onclick = () => {
      Object.assign(S.options, { brightness: 0, contrast: 0, saturation: 0, gamma: 1 });
      syncControls();
      scheduleConvert(0);
    };
    $('#btnResetAll').onclick = () => {
      S.options = { ...S.defaults };
      S.customSize = false;
      syncControls();
      scheduleConvert(0);
    };

    $('#pvZoom').addEventListener('click', e => {
      const b = e.target.closest('button[data-val]');
      if (!b) return;
      S.pvZoom = b.dataset.val;
      $$('#pvZoom button').forEach(x => x.classList.toggle('active', x === b));
      applyZoom();
    });
    $('#pvBg').addEventListener('click', e => {
      const b = e.target.closest('button[data-val]');
      if (b) setPvBg(b.dataset.val);
    });
    $('#pvPixel').addEventListener('change', e => $('#pvImg').classList.toggle('pixelated', e.target.checked));
    $('#pvLight').addEventListener('input', e => { $('#stage').style.filter = e.target.value < 100 ? `brightness(${e.target.value}%)` : ''; });
    window.addEventListener('resize', applyZoom);

    $('#btnBackToImage').onclick = () => {
      if (S.source) runConvert();
      else { S.current = null; renderPreview(); }
    };
    $('#btnInstall').onclick = install;
    $('#btnSaveWad').onclick = () => save('wad');
    $('#btnSavePng').onclick = () => save('png');

    $('#btnRescan').onclick = () => loadGames();
    $('#btnAddGame').onclick = async () => {
      try {
        const r = await api('games/add-dialog');
        if (!r.canceled) { setGames(r); toast(t('games.added'), 'ok'); }
      } catch (e) { toast(e.message, 'err'); }
    };
    const addPath = async () => {
      const p = $('#addPath').value.trim();
      if (!p) return;
      try {
        setGames(await api('games/add-path', { path: p }));
        $('#addPath').value = '';
        toast(t('games.added'), 'ok');
      } catch (e) { toast(e.message, 'err'); }
    };
    $('#btnAddPath').onclick = addPath;
    $('#addPath').addEventListener('keydown', e => { if (e.key === 'Enter') addPath(); });

    const vf = $('#viewerFile');
    $('#btnOpenFile').onclick = () => vf.click();
    vf.onchange = e => { if (e.target.files[0]) openViewerFile(e.target.files[0]); e.target.value = ''; };

    const modal = $('#supportModal');
    $('#btnSupport').onclick = () => modal.classList.remove('hidden');
    modal.addEventListener('click', e => { if (e.target === modal || e.target.closest('[data-close]')) modal.classList.add('hidden'); });

    document.addEventListener('click', e => {
      const link = e.target.closest('[data-link]');
      if (link) { e.preventDefault(); openLink(S.links[link.dataset.link]); return; }
      const go = e.target.closest('[data-goto]');
      if (go) { e.preventDefault(); switchTab(go.dataset.goto); return; }
      const ext = e.target.closest('a[href^="http"]');
      if (ext) { e.preventDefault(); openLink(ext.href); }
    });

    document.addEventListener('keydown', e => {
      if (e.key === 'Escape') modal.classList.add('hidden');
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'o') { e.preventDefault(); fileInput.click(); }
    });

    // Drag & drop anywhere in the window.
    let depth = 0;
    const hasFiles = e => e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files');
    const overlay = $('#dropOverlay');
    window.addEventListener('dragenter', e => { if (!hasFiles(e)) return; e.preventDefault(); depth++; overlay.classList.remove('hidden'); });
    window.addEventListener('dragleave', e => { if (!hasFiles(e)) return; depth = Math.max(0, depth - 1); if (!depth) overlay.classList.add('hidden'); });
    window.addEventListener('dragover', e => { if (hasFiles(e)) e.preventDefault(); });
    window.addEventListener('drop', e => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      depth = 0;
      overlay.classList.add('hidden');
      const f = e.dataTransfer.files[0];
      if (!f) return;
      if (S.tab === 'viewer' && /\.(wad|hpk)$/i.test(f.name)) openViewerFile(f);
      else loadFile(f);
    });

    // Paste a picture from the clipboard.
    window.addEventListener('paste', e => {
      for (const it of (e.clipboardData && e.clipboardData.items) || []) {
        if (it.kind !== 'file') continue;
        const f = it.getAsFile();
        if (f && (f.type.startsWith('image/') || /\.(tga|wad|bmp|webp)$/i.test(f.name))) {
          e.preventDefault();
          loadFile(f);
          return;
        }
      }
    });

    if (S.browserMode) {
      $('#btnQuit').classList.remove('hidden');
      $('#btnQuit').onclick = async () => {
        try { await api('quit'); } catch (_) { /* already gone */ }
        document.body.innerHTML = `<div class="empty" style="padding:90px 20px;font-size:16px">${esc(t('app.closed'))}</div>`;
      };
      const ping = () => api('ping').catch(() => {});
      ping();
      setInterval(ping, 15000);
      window.addEventListener('pagehide', () => navigator.sendBeacon('/api/bye?t=' + encodeURIComponent(TOKEN)));
    }
  }

  async function init() {
    if (!TOKEN) {
      document.body.innerHTML = '<div class="empty" style="padding:90px 20px">Please start HL Graffiti and use the window it opens.</div>';
      return;
    }
    const r = await api('init');
    Object.assign(S, {
      lang: r.lang, strings: r.strings, languages: r.languages, defaults: r.defaults,
      options: { ...r.options }, presets: r.presets, links: r.links, tints: r.tints, browserMode: r.browserMode,
    });
    S.targets = new Set(r.targets || []);
    S.targetsTouched = (r.targets || []).length > 0;
    $('#optReadOnly').checked = r.readOnly;
    $('#optBackup').checked = r.backup;
    $('#ver').textContent = r.version;
    S.wallURL = makeWall();
    bindOptions();
    bindUI();
    renderAll();
    setPvBg('checker');
    $$('#pvZoom button').forEach(b => b.classList.toggle('active', b.dataset.val === S.pvZoom));
    try {
      const st = await api('state');
      if (st.source) { S.source = st.source; S.frame = st.source.frame; renderSource(); }
      if (st.current) { S.current = st.current; renderPreview(); } else if (st.source) runConvert();
    } catch (_) { /* fresh start */ }
    loadGames(true);
    const tab = location.hash.slice(1);
    if (['games', 'viewer', 'help'].includes(tab)) switchTab(tab);
  }

  init().catch(e => {
    document.body.innerHTML = '<div class="empty" style="padding:90px 20px">' + esc(e.message) + '</div>';
  });
})();
