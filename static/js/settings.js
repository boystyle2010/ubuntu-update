/* settings.js — Bảng Cài đặt iOS: Live Preview + Floating Save Bar đếm số thay đổi */
let settingsPage = 'main';

const THEME_COLORS = [
  { id: 'blue',   color: '#007aff' },
  { id: 'purple', color: '#af52de' },
  { id: 'pink',   color: '#ff2d55' },
  { id: 'green',  color: '#34c759' },
  { id: 'orange', color: '#ff9500' },
];
const TEXT_SIZES = ['small', 'default', 'large', 'huge'];
const CORNER_STYLES = ['rounded', 'squircle', 'sharp']; // <-- SỬA (bỏ 'pill' trùng lặp)
const PKG_RE = /^[a-z0-9][a-z0-9.+\-]{0,127}$/;
const TRACKED_KEYS = [
  'theme', 'soft_mode', 'theme_color', 'text_size', 'corner_style',
  'glass_blur', 'surface_opacity', 'language', 'check_interval_hours',
  'auto_security', 'confirm_before_upgrade', 'notify_reboot', 'exclude'
];

function colorName(id) { return t('color_' + (id || 'blue')); }
function textSizeName(id) { return t('size_' + (id || 'default')); }
function cornerName(id) { return t('corner_' + (id || 'rounded')); }

function countUnsavedChanges() {
  const base = current.settings || {};
  const d = draft || {};
  let n = 0;
  for (const k of TRACKED_KEYS) {
    if (k === 'exclude') {
      const a = JSON.stringify((base.exclude || []).slice().sort());
      const b = JSON.stringify((d.exclude || []).slice().sort());
      if (a !== b) n++;
    } else if (base[k] !== d[k]) {
      n++;
    }
  }
  return n;
}

function updateSaveBar() {
  const bar = document.getElementById('settingsSaveBar');
  if (!bar) return;
  const n = countUnsavedChanges();
  if (n <= 0) {
    bar.classList.remove('show');
    return;
  }
  const label = n === 1 ? t('unsaved_one') : tf('unsaved_many', { n });
  bar.innerHTML = `
    <div class="flex items-center justify-between gap-2.5">
      <div class="flex min-w-0 items-center gap-2.5">
        <span class="flex h-6 min-w-[24px] items-center justify-center rounded-full px-1.5 text-xs font-bold text-white" style="background:var(--accent)">${n}</span>
        <span class="truncate text-[13px] font-semibold">${esc(label)}</span>
      </div>
      <div class="flex shrink-0 items-center gap-1.5">
        <button onclick="discardSettings()" class="btn-ios rounded-full px-3 py-1.5 text-xs font-semibold" style="background:var(--surface-subtle)">${esc(t('discard'))}</button>
        <button onclick="saveSettings()" class="btn-ios btn-accent rounded-full px-4 py-1.5 text-xs font-semibold text-white">${esc(t('save_short'))}</button>
      </div>
    </div>`;
  bar.classList.add('show');
}

function discardSettings() {
  draft = JSON.parse(JSON.stringify(current.settings));
  applyTheme(draft.theme || 'system');
  applyLanguage(draft.language || 'vi');
  applyAppearance(draft);
  if (typeof render === 'function') render();
  renderSettings();
}

function applyAppearance(src) {
  const s = src || (typeof draft !== 'undefined' ? draft : current.settings) || {};
  document.body.dataset.themeColor = s.theme_color || 'blue';
  document.body.classList.remove('text-small', 'text-default', 'text-large', 'text-huge');
  document.body.classList.add('text-' + (s.text_size || 'default'));
  const root = document.documentElement;
  root.style.setProperty('--glass-blur', (s.glass_blur ?? 24) + 'px');
  root.style.setProperty('--glass-opacity', ((s.surface_opacity ?? 72) / 100).toFixed(2));
  applyCorner(s.corner_style || 'rounded');
  applySoft(!!s.soft_mode);
}

function setRow(icon, tile, title, sub, onclick, extra) {
  return `<button class="set-row" onclick="${onclick}">
    <span class="set-tile ${tile}">${uiIcon(icon, 'h-5 w-5')}</span>
    <span class="min-w-0 flex-1"><b>${esc(title)}</b><small>${esc(sub || '')}</small></span>
    ${extra || `<span class="set-chev">${uiIcon('chevron', 'h-5 w-5')}</span>`}
  </button>`;
}

function openSettings() {
  draft = JSON.parse(JSON.stringify(current.settings));
  settingsPage = 'main';
  const o = document.getElementById('settingsOverlay');
  o.classList.remove('hidden');
  o.classList.add('flex');
  renderSettings();
  const el = document.getElementById('settingsBody');
  if (el) el.scrollTop = 0;
}

function closeSettings() {
  const o = document.getElementById('settingsOverlay');
  o.classList.add('hidden');
  o.classList.remove('flex');
  settingsPage = 'main';
  const bar = document.getElementById('settingsSaveBar');
  if (bar) bar.classList.remove('show');
  // Khôi phục giao diện theo bản đã lưu nếu đóng mà chưa bấm Lưu
  applyTheme(current.settings.theme || 'system');
  applyLanguage(current.settings.language || 'vi');
  applyAppearance(current.settings);
  if (typeof render === 'function') render();
}

function goSettingsPage(p) {
  settingsPage = p;
  renderSettings();
  const el = document.getElementById('settingsBody');
  if (el) el.scrollTop = 0;
}

function renderSettings() {
  const el = document.getElementById('settingsBody');
  if (!el) return;
  applyLanguage(draft.language || 'vi');
  applyAppearance(draft);

  if (settingsPage === 'appearance') { el.innerHTML = appearancePage(); updateSaveBar(); return; }
  if (settingsPage === 'language')   { el.innerHTML = languagePage(); updateSaveBar(); return; }
  if (settingsPage === 'general')    { el.innerHTML = generalPage(); updateSaveBar(); return; }
  if (settingsPage === 'about')      { el.innerHTML = aboutPage(); updateSaveBar(); return; }

  const darkOn = document.documentElement.classList.contains('dark');
  const intervalSub = draft.check_interval_hours > 0
    ? tf('auto_update_every', { h: draft.check_interval_hours })
    : t('auto_update_off');

  el.innerHTML = `
  <div class="px-5 py-6">
    <div class="flex items-start justify-between">
      <div>
        <h2 class="text-[28px] font-bold tracking-tight">${esc(t('settings'))}</h2>
        <p class="mt-0.5 text-[13.5px] opacity-65">${esc(t('settings_sub'))}</p>
      </div>
      <button onclick="closeSettings()" class="btn-glass-icon" aria-label="Close">${uiIcon('close', 'h-[18px] w-[18px]')}</button>
    </div>
    <div class="set-card mt-5">
      <div class="set-row" style="cursor:default">
        <span class="set-tile indigo">${uiIcon('moon', 'h-5 w-5')}</span>
        <span class="min-w-0 flex-1"><b>${esc(t('dark_mode'))}</b><small>${esc(t('dark_mode_sub'))}</small></span>
        <button class="set-toggle accent ${darkOn ? 'on' : ''}" onclick="setThemeVal('${darkOn ? 'light' : 'dark'}')" aria-label="Dark Mode"></button>
      </div>
      <div class="set-row" style="cursor:default">
        <span class="set-tile blue">${uiIcon('cloud', 'h-5 w-5')}</span>
        <span class="min-w-0 flex-1"><b>${esc(t('soft_mode'))}</b><small>${esc(t('soft_mode_sub'))}</small></span>
        <button class="set-toggle accent ${draft.soft_mode ? 'on' : ''}" onclick="draft.soft_mode=!draft.soft_mode;applyAppearance(draft);renderSettings()" aria-label="Soft Mode"></button>
      </div>
    </div>

    <p class="set-group-label">${esc(t('personalization'))}</p>
    <div class="set-card">
      ${setRow('appearance', 'purple', t('appearance'), `${colorName(draft.theme_color)} · ${textSizeName(draft.text_size)} · ${cornerName(draft.corner_style)}`, "goSettingsPage('appearance')")}
      ${setRow('globe', 'pink', t('language'), draft.language === 'en' ? 'English' : 'Tiếng Việt', "goSettingsPage('language')")}
    </div>

    <p class="set-group-label">${esc(t('general'))}</p>
    <div class="set-card">
      ${setRow('gear', 'amber', t('general_row'), intervalSub, "goSettingsPage('general')")}
      ${setRow('database', 'green', t('cleanup_row'), t('cleanup_sub'), "cleanUp()")}
    </div>

    <p class="set-group-label">${esc(t('account'))}</p>
    <div class="set-card">
      ${setRow('info', 'indigo', t('about'), `Ubuntu Update • ${current.app_version || 'dev'}${current.app_update_avail ? ' • ' + current.latest_version : ''}`, "goSettingsPage('about')", current.app_update_avail ? `<span class="rounded-full bg-rose-500 px-2 py-0.5 text-[10px] font-bold text-white">NEW</span>` : '')}
      ${current.auth_enabled ? setRow('lock', 'red', t('logout'), t('logout_sub'), "logout()") : ''}
    </div>
  </div>`;
  updateSaveBar();
}

function subHeader(title) {
  return `<div class="px-5 py-6">
    <div class="flex items-center justify-between pb-4" style="border-bottom:1px solid var(--divider)">
      <button onclick="goSettingsPage('main')" class="btn-glass-icon" aria-label="Back">${uiIcon('back', 'h-[18px] w-[18px]')}</button>
      <h2 class="text-[18px] font-bold">${esc(title)}</h2>
      <button onclick="closeSettings()" class="btn-glass-icon" aria-label="Close">${uiIcon('close', 'h-[18px] w-[18px]')}</button>
    </div>`;
}

function appearancePage() {
  const s = draft;
  const blurVal = s.glass_blur ?? 24;
  const opVal = s.surface_opacity ?? 55;
  const activeCorner = s.corner_style === 'pill' ? 'rounded' : (s.corner_style || 'rounded');
  const activeColorHex = (THEME_COLORS.find(c => c.id === (s.theme_color || 'blue')) || THEME_COLORS[0]).color.toUpperCase();

  return subHeader(t('appearance')) + `
    <p class="set-group-label">${esc(t('preview'))}</p>
    <div class="preview-stage">
      <div class="set-card p-4" style="border:0;box-shadow:none">
        <div class="flex items-center gap-3">
          <img src="/icons/icon-192.png" alt="" class="h-12 w-12 shrink-0 rounded-[14px] shadow-md">
          <div class="min-w-0 flex-1">
            <b class="block truncate text-[16px]">Ubuntu Update</b>
            <small class="block text-[12.5px] opacity-65">Host Mode • ${current.packages.length} ${esc(t('packages'))}</small>
          </div>
          <span class="pill-radius btn-accent px-3.5 py-1 text-xs font-bold text-white">HOST</span>
        </div>
        <div class="preview-bar-glass mt-3.5"></div>
      </div>
    </div>

    <p class="set-group-label flex justify-between"><span>${esc(t('theme_color'))}</span><span style="color:var(--accent);text-transform:none">${esc(colorName(s.theme_color))}</span></p>
    <div class="set-card p-3.5"><div class="flex items-center justify-between gap-2">
      <div class="flex items-center gap-2.5">
        ${THEME_COLORS.map(c => `<button class="color-dot ${(s.theme_color || 'blue') === c.id ? 'on' : ''}" style="background:${c.color}" title="${esc(colorName(c.id))}" onclick="draft.theme_color='${c.id}';applyAppearance(draft);renderSettings()">${(s.theme_color || 'blue') === c.id ? uiIcon('check', 'h-4 w-4') : ''}</button>`).join('')}
      </div>
      <span class="hidden font-mono text-xs font-semibold opacity-65 sm:inline">${activeColorHex}</span>
    </div></div>

    <p class="set-group-label flex justify-between"><span>${esc(t('text_size'))}</span><span style="color:var(--accent);text-transform:none">${esc(textSizeName(s.text_size))}</span></p>
    <div class="set-card p-1.5"><div class="grid grid-cols-4 gap-1.5">
      ${TEXT_SIZES.map((id, i) => `<button onclick="draft.text_size='${id}';applyAppearance(draft);renderSettings()" class="text-size-btn py-2.5 font-bold ${s.text_size === id ? 'active' : 'opacity-65'}" style="font-size:${13 + i * 2.5}px">Aa</button>`).join('')}
    </div></div>

    <p class="set-group-label flex justify-between"><span>${esc(t('ui_style'))}</span><span style="color:var(--accent);text-transform:none">${esc(cornerName(activeCorner))}</span></p>
    <div class="grid grid-cols-3 gap-2.5">
      ${CORNER_STYLES.map(id => {
        const r = id === 'rounded' ? '9999px' : id === 'squircle' ? '10px' : '3px';
        const on = activeCorner === id;
        return `<button onclick="setCornerVal('${id}')" class="set-card px-2 py-3.5 text-center" style="${on ? 'border-color:var(--accent);box-shadow:0 0 0 1px var(--accent), var(--glass-shadow)' : ''}">
          <span class="mx-auto block h-8 w-16" style="background:var(--accent);border-radius:${r}"></span>
          <span class="mt-2.5 block text-[12.5px] font-semibold" style="color:${on ? 'var(--accent)' : 'var(--text-muted)'}">${esc(cornerName(id))}</span>
        </button>`;
      }).join('')}
    </div>

    <p class="set-group-label">${esc(t('glass_material'))}</p>
    <div class="set-card space-y-4 p-4">
      <div>
        <div class="flex justify-between text-[13.5px]"><b>${esc(t('glass_blur'))}</b><span id="blurValLabel" class="font-mono font-semibold" style="color:var(--accent)">${blurVal}px</span></div>
        <input type="range" min="0" max="60" value="${blurVal}" class="set-range mt-2" style="--fill:${(blurVal / 60 * 100).toFixed(0)}%"
          oninput="draft.glass_blur=+this.value;applyAppearance(draft);this.style.setProperty('--fill',(this.value/60*100)+'%');document.getElementById('blurValLabel').textContent=this.value+'px';updateSaveBar()">
      </div>
      <div>
        <div class="flex justify-between text-[13.5px]"><b>${esc(t('surface_opacity'))}</b><span id="opValLabel" class="font-mono font-semibold" style="color:var(--accent)">${opVal}%</span></div>
        <input type="range" min="15" max="95" value="${opVal}" class="set-range mt-2" style="--fill:${((opVal - 15) / 80 * 100).toFixed(0)}%"
          oninput="draft.surface_opacity=+this.value;applyAppearance(draft);this.style.setProperty('--fill',((this.value-15)/80*100)+'%');document.getElementById('opValLabel').textContent=this.value+'%';updateSaveBar()">
      </div>
    </div>
  </div>`;
}

function languagePage() {
  const langs = [
    { id: 'vi', flag: 'vi', name: 'Tiếng Việt', sub: 'Vietnamese' },
    { id: 'en', flag: 'us', name: 'English', sub: 'English (US)' },
  ];
  return subHeader(t('language')) + `
    <div class="set-card mt-5">
      ${langs.map(l => `<button class="set-row" onclick="setLangVal('${l.id}')">
        <span class="flag-icon">${FLAG_ICONS[l.flag] || ''}</span>
        <span class="min-w-0 flex-1"><b>${l.name}</b><small>${l.sub}</small></span>
        ${draft.language === l.id ? `<span style="color:var(--accent)">${uiIcon('check', 'h-5 w-5')}</span>` : ''}
      </button>`).join('')}
    </div>
  </div>`;
}

function generalPage() {
  const ex = draft.exclude || [];
  const held = current.held || [];
  return subHeader(t('general_row')) + `
    <div class="set-card mt-5 space-y-3 p-4">
      <p class="text-[13.5px] font-bold">${esc(t('check_interval'))}</p>
      <div class="grid grid-cols-6 gap-1 rounded-xl p-1" style="background:var(--surface-subtle)">
        ${[0, 1, 2, 6, 12, 24].map(v => `<button onclick="draft.check_interval_hours=${v};renderSettings()" class="rounded-lg py-2 text-[12.5px] font-bold ${draft.check_interval_hours === v ? 'text-white' : 'opacity-65'}" style="${draft.check_interval_hours === v ? 'background:var(--accent)' : ''}">${v === 0 ? esc(t('interval_off')) : v + 'h'}</button>`).join('')}
      </div>
      ${[
        [t('auto_sec'), !!draft.auto_security, "draft.auto_security=!draft.auto_security;renderSettings()"],
        [t('confirm_before'), draft.confirm_before_upgrade !== false, "draft.confirm_before_upgrade=!draft.confirm_before_upgrade;renderSettings()"],
        [t('notify_reboot'), draft.notify_reboot !== false, "draft.notify_reboot=!draft.notify_reboot;renderSettings()"]
      ].map(([label, on, fn]) => `
        <div class="flex items-center justify-between gap-3 rounded-xl px-3.5 py-2.5" style="background:var(--surface-subtle)">
          <span class="text-[13.5px] font-medium">${esc(label)}</span>
          <button class="set-toggle accent ${on ? 'on' : ''}" onclick="${fn}"></button>
        </div>`).join('')}
    </div>

    <div class="set-card mt-4 p-4">
      <p class="text-[13.5px] font-bold">${esc(t('excluded_title'))}</p>
      <div class="mt-2.5 flex gap-2">
        <input id="excludeInput" type="text" placeholder="docker-ce" class="ios-input w-full px-3.5 py-2 text-sm">
        <button onclick="addExclude()" class="btn-ios btn-accent shrink-0 rounded-xl px-4 py-2 text-sm font-semibold text-white">${esc(t('add'))}</button>
      </div>
      <div class="mt-3 flex flex-wrap gap-2">
        ${ex.length ? ex.map(n => `<span class="inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold" style="background:var(--surface-subtle)">${esc(n)} <button onclick="removeExclude('${esc(n)}')" class="opacity-65 hover:opacity-100">×</button></span>`).join('') : `<span class="text-xs opacity-55">${esc(t('none_excluded'))}</span>`}
      </div>

      <p class="mt-5 text-[13.5px] font-bold">${esc(t('held_title'))}</p>
      <div class="mt-2 space-y-1.5 text-sm">
        ${held.length ? held.map(n => `<div class="flex items-center justify-between rounded-xl px-3 py-1.5" style="background:var(--surface-subtle)"><span class="font-mono text-xs">${esc(n)}</span><button onclick="unholdPkg('${esc(n)}')" style="color:var(--accent)" class="text-xs font-bold">${esc(t('unhold'))}</button></div>`).join('') : `<span class="text-xs opacity-55">${esc(t('none_held'))}</span>`}
      </div>
    </div>
  </div>`;
}

const GH_REPO = 'https://github.com/boystyle2010/ubuntu-update';
function aboutLink(icon, tile, title, sub, href) {
  return `<a class="set-row" href="${href}" target="_blank" rel="noopener" style="text-decoration:none;color:inherit">
    <span class="set-tile ${tile}">${uiIcon(icon, 'h-5 w-5')}</span>
    <span class="min-w-0 flex-1"><b>${esc(title)}</b><small>${esc(sub)}</small></span>
    <span class="set-chev">${uiIcon('external', 'h-4 w-4')}</span>
  </a>`;
}

function aboutPage() {
  const curVer = current.app_version || 'dev';
  const latest = current.latest_version || '';
  const avail = !!current.app_update_avail;
  const relUrl = current.latest_release_url || (GH_REPO + '/releases');

  let updateBanner = '';
  if (avail && latest) {
    updateBanner = `<div class="mt-4 rounded-2xl border border-rose-500/40 bg-rose-500/10 p-3.5 text-left">
      <div class="flex items-center justify-between gap-2">
        <span class="text-[13px] font-bold text-rose-500">${esc(tf('app_new_ver', { v: latest }))}</span>
        <a href="${esc(relUrl)}" target="_blank" rel="noopener" class="btn-ios btn-accent pill-radius px-3 py-1 text-xs font-semibold text-white" style="text-decoration:none">${esc(t('app_view_release'))}</a>
      </div>
    </div>`;
  } else if (latest) {
    updateBanner = `<p class="mt-3 text-xs font-medium text-emerald-500">✓ ${esc(t('app_uptodate'))} (${esc(latest)})</p>`;
  }

  return subHeader(t('about')) + `
    <div class="set-card mt-5 p-6 text-center">
      <img src="/icons/icon-192.png" alt="Ubuntu Update" class="mx-auto h-20 w-20 rounded-[22px] shadow-lg">
      <h3 class="mt-3.5 text-[20px] font-bold">Ubuntu Update</h3>
      <p class="mx-auto mt-1.5 max-w-xs text-[13px] leading-relaxed opacity-70">${esc(t('about_desc'))}</p>
      <div class="mt-3.5 flex justify-center gap-2">
        <span class="pill-radius px-3 py-1 font-mono text-xs font-bold" style="background:var(--accent-soft);color:var(--accent)">${esc(curVer)}</span>
        <span class="pill-radius bg-emerald-500/15 px-3 py-1 font-mono text-xs font-bold text-emerald-500">Host Mode</span>
      </div>
      ${updateBanner}
      <button id="btnAppCheck" onclick="checkAppUpdateUI()" class="btn-ios ctrl-radius mt-4 w-full py-2.5 text-[13px] font-semibold" style="background:var(--surface-subtle)">${esc(t('app_check_update'))}</button>
    </div>

    <div class="set-card mt-4">
      ${aboutLink('code', 'purple', t('source_code'), 'github.com/boystyle2010/ubuntu-update', GH_REPO)}
      ${aboutLink('doc', 'amber', t('releases_changelog'), 'Releases • CHANGELOG.md', GH_REPO + '/releases')}
      ${aboutLink('cube', 'blue', t('ghcr_image'), 'ghcr.io/boystyle2010/ubuntu-update', 'https://ghcr.io/boystyle2010/ubuntu-update')}
      ${aboutLink('bug', 'pink', t('report_bug'), 'Issues & Discussions', GH_REPO + '/issues')}
    </div>

    <div class="set-card mt-4 p-4">
      <b class="text-sm">${esc(t('license_title'))}</b>
      <p class="mt-1 text-xs leading-relaxed opacity-65">Copyright © 2026 Ubuntu Update GUI. ${esc(t('license_text'))}</p>
      <a href="${GH_REPO}/blob/main/LICENSE" target="_blank" rel="noopener" class="mt-2 inline-block text-xs font-bold" style="color:var(--accent)">${esc(t('read_license'))}</a>
    </div>
  </div>`;
}

async function checkAppUpdateUI() {
  const btn = document.getElementById('btnAppCheck');
  if (btn) { btn.disabled = true; btn.textContent = t('app_checking'); }
  try {
    const r = await apiFetch('/api/app-update/check', { method: 'POST' });
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error();
    current.app_version = d.app_version || current.app_version;
    current.latest_version = d.latest_version || '';
    current.latest_release_url = d.latest_url || '';
    current.app_update_avail = !!d.app_update_avail;
    renderSettings();
    render();
    showToast(current.app_update_avail ? tf('app_new_ver', { v: current.latest_version }) : t('app_uptodate'));
  } catch {
    showToast(t('app_check_failed'));
    if (btn) { btn.disabled = false; btn.textContent = t('app_check_update'); }
  }
}

function setThemeVal(val) {
  draft.theme = val;
  applyTheme(val);
  renderSettings();
}

function setCornerVal(c) {
  draft.corner_style = c;
  applyCorner(c);
  renderSettings();
}

function addExclude() {
  const inp = document.getElementById('excludeInput');
  if (!inp) return;
  const v = inp.value.trim();
  if (!v) return;
  if (!PKG_RE.test(v)) {
    showToast(t('invalid_pkg_name'));
    return;
  }
  if (!draft.exclude) draft.exclude = [];
  if (!draft.exclude.includes(v)) draft.exclude.push(v);
  renderSettings();
}

function removeExclude(n) {
  draft.exclude = (draft.exclude || []).filter(x => x !== n);
  renderSettings();
}

async function saveSettings() {
  const r = await apiFetch('/api/settings', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(draft)
  });
  if (r.ok) {
    current.settings = JSON.parse(JSON.stringify(draft));
    applyTheme(draft.theme);
    applyLanguage(draft.language);
    applyAppearance(draft);
    updateSaveBar();
    showToast(t('saved_ok'));
    refresh();
  } else {
    showToast(t('save_failed'));
  }
}
