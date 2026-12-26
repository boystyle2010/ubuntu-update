/* settings.js — Settings sheet (iOS style): edited as a draft with a
   "N unsaved changes · Discard · Save" bar, like Home OS / AppManager Pro. */
let settingsPage = 'main';
let showChanges = false;

const ACCENTS = [
  { hex: '#38bdf8', name: 'Sky' },
  { hex: '#8b5cf6', name: 'Violet' },
  { hex: '#ec4899', name: 'Pink' },
  { hex: '#10b981', name: 'Emerald' },
  { hex: '#f59e0b', name: 'Amber' },
];
const WALLPAPERS = ['aurora', 'midnight', 'sunset', 'forest', 'graphite'];
const TEXT_SIZES = ['small', 'default', 'large', 'huge'];
const CORNER_STYLES = ['rounded', 'squircle', 'sharp'];
const PKG_RE = /^[a-z0-9][a-z0-9.+\-]{0,127}(:[a-z0-9\-]{1,20})?$/; // name, or name:arch
const HEX_RE = /^#[0-9a-f]{6}$/i;
const TRACKED_KEYS = [
  'theme', 'theme_color', 'wallpaper', 'text_size', 'corner_style', 'glass_blur', 'surface_opacity', 'splash', 'pwa_zoom',
  'language', 'check_interval_hours', 'auto_security', 'confirm_before_upgrade', 'include_phased', 'notify_reboot', 'exclude', 'schedule', 'snapshot'
];

function accentName(hex) {
  const a = ACCENTS.find(c => c.hex === String(hex || '').toLowerCase());
  return a ? t('accent_' + a.name.toLowerCase()) : String(hex || '').toUpperCase();
}
function textSizeName(id) { return t('size_' + (id || 'default')); }
function cornerName(id) { return t('corner_' + (id || 'rounded')); }
function themeName(id) { return t('theme_' + (id || 'system')); }
function wallpaperName(id) { return t('wp_' + (id || 'aurora')); }

/* ---------- draft / save bar ---------- */
function valueLabel(k, v) {
  switch (k) {
    case 'theme': return themeName(v);
    case 'theme_color': return accentName(v);
    case 'wallpaper': return wallpaperName(v);
    case 'text_size': return textSizeName(v);
    case 'corner_style': return cornerName(v);
    case 'glass_blur': return v + ' px';
    case 'surface_opacity': return v + ' %';
    case 'language': return v === 'en' ? 'English' : 'Tiếng Việt';
    case 'check_interval_hours': return v > 0 ? v + 'h' : t('interval_off');
    case 'exclude': return (v || []).length ? (v || []).join(', ') : '—';
    case 'schedule': return schedSummary(v);
    case 'snapshot': return snapSummary(v);
    case 'splash': return v === 'off' ? t('off') : t('on');
    case 'pwa_zoom': return v === 'on' ? t('on') : t('off');
    default: return v ? t('on') : t('off');
  }
}
function changedKeys() {
  const base = current.settings || {};
  const d = draft || {};
  return TRACKED_KEYS.filter(k => {
    if (k === 'exclude') return JSON.stringify((base.exclude || []).slice().sort()) !== JSON.stringify((d.exclude || []).slice().sort());
    if (k === 'schedule') return JSON.stringify(normSched(base.schedule)) !== JSON.stringify(normSched(d.schedule));
    if (k === 'snapshot') return JSON.stringify(normSnap(base.snapshot)) !== JSON.stringify(normSnap(d.snapshot));
    return base[k] !== d[k];
  });
}
function normSched(s) {
  s = s || {};
  return [!!s.enabled, !!s.security_only, (s.days || []).slice().sort(), s.time, !!s.auto_reboot, s.reboot_from, s.reboot_to];
}
function normSnap(s) {
  s = s || {};
  return [!!s.enabled, s.method || 'auto', (s.target || '').trim(), s.keep || 0];
}
function snapSummary(s) {
  s = s || {};
  if (!s.enabled) return t('off');
  const m = s.method || 'auto';
  const name = t('snap_method_' + m) === 'snap_method_' + m ? m : t('snap_method_' + m);
  return s.keep ? name + ' · ' + tf('snapshot_keep_n', { n: s.keep }) : name;
}
function ensureSnap() {
  if (!draft.snapshot || typeof draft.snapshot !== 'object') draft.snapshot = { enabled: false, method: 'auto', target: '' };
  if (!draft.snapshot.method) draft.snapshot.method = 'auto';
  return draft.snapshot;
}
function countUnsavedChanges() { return changedKeys().length; }

function updateSaveBar() {
  const bar = document.getElementById('settingsSaveBar');
  if (!bar) return;
  const keys = changedKeys();
  if (!keys.length) { bar.classList.remove('show'); showChanges = false; return; }
  const label = keys.length === 1 ? t('unsaved_one') : tf('unsaved_many', { n: keys.length });
  bar.innerHTML = `<div class="glass r-card p-2 pl-3.5" style="border-radius:inherit">
    ${showChanges ? `<div class="changes-list mb-2 px-1 pt-1">${keys.map(k => `<div class="flex items-center justify-between gap-3 py-1 text-[.76rem]">
        <span class="muted shrink-0">${esc(t('key_' + k))}</span>
        <span class="truncate text-right"><span class="faint line-through">${esc(valueLabel(k, current.settings[k]))}</span> → <b class="accent-text">${esc(valueLabel(k, draft[k]))}</b></span></div>`).join('')}</div>` : ''}
    <div class="flex items-center justify-between gap-2">
      <button onclick="showChanges=!showChanges;updateSaveBar()" class="flex min-w-0 items-center gap-2 text-left">
        <span class="flex h-6 min-w-[24px] items-center justify-center r-chip px-1.5 text-[.72rem] font-bold text-white" style="background:var(--accent)">${keys.length}</span>
        <span class="truncate text-[.84rem] font-semibold underline decoration-dotted underline-offset-4">${esc(label)}</span>
      </button>
      <div class="flex shrink-0 items-center gap-1.5">
        <button onclick="discardSettings()" class="btn btn-soft px-3.5 py-2 text-[.78rem]">${esc(t('discard'))}</button>
        <button onclick="saveSettings()" class="btn btn-accent px-4 py-2 text-[.78rem]">${esc(t('save_short'))}</button>
      </div>
    </div></div>`;
  bar.classList.add('show');
}

function previewDraft() {
  applyLook(draft);
  applyLanguage(draft.language || 'vi');
}

function discardSettings() {
  draft = JSON.parse(JSON.stringify(current.settings));
  previewDraft();
  render();
  renderSettings();
}

let _savingSettings = false;
async function saveSettings() {
  if (_savingSettings) return false;
  _savingSettings = true;
  const sent = JSON.parse(JSON.stringify(draft));
  let d;
  try { d = await postConfirmed('/api/settings', sent, { message: t('pw_msg_settings'), confirm: t('save_short') }); }
  finally { _savingSettings = false; }
  if (!d) return false; // password dialog closed: the changes stay unsaved
  if (d.ok) {
    current.settings = sent;
    previewDraft();
    showToast(t('saved_ok'));
    renderSettings();
    refresh();
    return true;
  }
  if (d.error) toastAuth(d); else showToast(t('save_failed'));
  return false;
}

/* ---------- open / close / navigation ---------- */
function openSettings(page) {
  if (!isSettingsOpen()) draft = JSON.parse(JSON.stringify(current.settings));
  settingsPage = page || 'main';
  const ov = document.getElementById('settingsOverlay');
  ov.classList.remove('closing');
  ov.classList.add('open');
  document.body.style.overflow = 'hidden';
  enterPage(settingsPage);
}
function openSettingsPage(p) { openSettings(p); }

async function closeSettings() {
  const n = countUnsavedChanges();
  if (n) {
    const ok = await uiConfirm({
      icon: 'warn', tone: 'warn',
      title: n === 1 ? t('unsaved_one') : tf('unsaved_many', { n }),
      message: t('close_unsaved_msg'),
      confirm: t('discard_close'), cancel: t('keep_editing')
    });
    if (!ok) return;
  }
  stopCleanerPoll();
  const ov = document.getElementById('settingsOverlay');
  if (isSettingsOpen()) fadeOut(ov, () => ov.classList.remove('closing'));
  ov.classList.remove('open');
  document.body.style.overflow = '';
  settingsPage = 'main';
  draft = JSON.parse(JSON.stringify(current.settings));
  previewDraft();
  render();
}

let _homeScroll = 0;
function goSettingsPage(p) {
  const body = document.getElementById('settingsBody');
  if (settingsPage === 'main' && body) _homeScroll = body.scrollTop;
  settingsPage = p;
  showChanges = false;
  enterPage(p);
}
function enterPage(p) {
  if (p === 'cleaner') return openCleanerPage();
  if (p === 'security') return openSecurityPage();
  if (EXTRA_ENTER[p]) { const body = document.getElementById('settingsBody'); if (body) body.scrollTop = 0; return EXTRA_ENTER[p](); }
  if (p === 'about') askHomeosUpdateInfo();
  renderSettings();
  const body = document.getElementById('settingsBody');
  if (body) body.scrollTop = p === 'main' ? _homeScroll : 0;
}

const PAGE_TITLES = { appearance: 'appearance', language: 'language', general: 'general_row', cleaner: 'cleaner_title', security: 'security_title', about: 'about' };

function renderHead() {
  const head = document.getElementById('settingsHead');
  if (!head) return;
  head.classList.toggle('sub', settingsPage !== 'main');
  const x = `<button onclick="closeSettings()" class="round-btn" aria-label="Close">${uiIcon('close', 'rb-ic')}</button>`;
  if (settingsPage === 'main') {
    head.innerHTML = `<div class="flex items-center justify-between gap-3"><h2 class="text-[1.9rem] font-bold tracking-tight">${esc(t('settings'))}</h2>${x}</div>`;
  } else {
    head.innerHTML = `<div class="grid grid-cols-[44px_1fr_44px] items-center gap-2.5">
      <button onclick="goSettingsPage('main')" class="round-btn" aria-label="Back">${uiIcon('back', 'rb-ic')}</button>
      <h2 class="truncate text-center text-[18px] font-bold">${esc(t(PAGE_TITLES[settingsPage] || EXTRA_TITLES[settingsPage] || 'settings'))}</h2>${x}</div>`;
  }
}

const LIVE_PAGES = ['cleaner', 'about'];
function renderSettings() {
  const el = document.getElementById('settingsBody');
  if (!el) return;
  renderHead();
  const pages = { appearance: appearancePage, language: languagePage, general: generalPage, cleaner: cleanerPage, security: securityPage, about: aboutPage };
  const html = (pages[settingsPage] || EXTRA_PAGES[settingsPage] || mainPage)();
  // Pages that redraw by themselves while something runs keep their spinners and
  // bars. Pages with text fields are rebuilt, which also clears typed passwords.
  if (LIVE_PAGES.includes(settingsPage) && el._page === settingsPage) setHtml(el, html);
  else { el.innerHTML = html; el._html = html; }
  el._page = settingsPage;
  if (settingsPage === 'security') mountOtpInputs();
  updateSaveBar();
}

document.addEventListener('DOMContentLoaded', () => {
  const body = document.getElementById('settingsBody');
  if (body) body.addEventListener('scroll', () => document.getElementById('settingsHead').classList.toggle('scrolled', body.scrollTop > 4), { passive: true });
});

function navRow(icon, tile, title, sub, onclick, extra) {
  return `<button class="row" onclick="${onclick}">
    <span class="app-tile ${tile}">${icon}</span>
    <span class="min-w-0 flex-1"><b class="truncate">${esc(title)}</b>${sub ? `<small class="truncate">${esc(sub)}</small>` : ''}</span>
    ${extra || ''}<span class="chev">${uiIcon('chevron', 'h-5 w-5')}</span>
  </button>`;
}

/* ---------- main page ---------- */
function mainPage() {
  const light = window.UU_IS_LIGHT ? window.UU_IS_LIGHT(draft.theme || 'system') : false;
  const intervalSub = draft.check_interval_hours > 0 ? tf('auto_update_every', { h: draft.check_interval_hours }) : t('auto_update_off');
  const junk = cleanerState.report ? tf('cleaner_sub_n', { size: cleanerState.report.total_junk }) : t('cleaner_sub');
  return `
    <div class="glass mt-2">
      <div class="row">
        <span class="app-tile t-indigo">${uiIcon('moon', '')}</span>
        <span class="min-w-0 flex-1"><b>${esc(t('dark_mode'))}</b><small>${esc(draft.theme === 'system' ? t('theme_follow_device') : themeName(draft.theme))}</small></span>
        <button class="switch ${light ? '' : 'on'}" role="switch" aria-checked="${!light}" aria-label="Dark mode" onclick="draft.theme='${light ? 'dark' : 'light'}';previewDraft();renderSettings()"></button>
      </div>
    </div>

    <p class="group-label">${esc(t('personalization'))}</p>
    <div class="glass">
      ${navRow(uiIcon('appearance', ''), 't-purple', t('appearance'), `${accentName(draft.theme_color)} · ${cornerName(draft.corner_style)} · ${wallpaperName(draft.wallpaper)}`, "goSettingsPage('appearance')")}
      ${navRow(uiIcon('globe', ''), 't-pink', t('language'), draft.language === 'en' ? 'English' : 'Tiếng Việt', "goSettingsPage('language')")}
    </div>

    <p class="group-label">${esc(t('system'))}</p>
    <div class="glass">
      ${navRow(uiIcon('gear', ''), 't-amber', t('general_row'), intervalSub, "goSettingsPage('general')")}
      ${navRow(uiIcon('clock', ''), 't-indigo', t('sched_title'), schedSummary(draft.schedule), "goSettingsPage('autoupdate')")}
      ${navRow(DLG_ICONS.trash, 't-green', t('cleaner_title'), junk, "goSettingsPage('cleaner')")}
      ${navRow(uiIcon('terminal', ''), 't-gray', t('term_title'), termState.info ? (termState.info.enabled ? t('on') : t('off')) : t('term_row_sub'), "goSettingsPage('terminal')")}
      ${navRow(uiIcon('chip', ''), 't-blue', t('system_title'), (current.boot && current.boot.running) || current.kernel || '', "goSettingsPage('system')",
        current.release_upgrade ? `<span class="badge b-accent">${esc(current.release_upgrade)}</span>` : '')}
    </div>

    <p class="group-label">${esc(t('connections'))}</p>
    <div class="glass">
      ${navRow(uiIcon('bell', ''), 't-red', t('notify_title'), t('notify_row_sub'), "goSettingsPage('notify')")}
      ${navRow(uiIcon('home', ''), 't-accent', t('homeos_title'), t('homeos_row_sub'), "goSettingsPage('homeos')")}
      ${navRow(uiIcon('key', ''), 't-amber', t('tokens_title'), t('tokens_row_sub'), "goSettingsPage('tokens')")}
    </div>

    <p class="group-label">${esc(t('account'))}</p>
    <div class="glass">
      ${navRow(uiIcon('shield', ''), 't-blue', t('security_title'), current.default_password ? t('pw_default_short') : (current.auth_enabled ? t('security_sub') : t('pw_none_short')), "goSettingsPage('security')",
        (current.default_password || !current.auth_enabled) ? `<span class="badge b-bad">!</span>` : '')}
      ${navRow(uiIcon('list', ''), 't-purple', t('audit_title'), t('audit_row_sub'), "goSettingsPage('audit')")}
      ${navRow(uiIcon('info', ''), 't-gray', t('about'), `Ubuntu Update ${current.app_version || 'dev'}`, "goSettingsPage('about')",
        current.app_update_avail ? `<span class="badge b-bad">${esc(t('new_badge'))}</span>` : '')}
      ${current.auth_enabled ? `<button class="row" onclick="logout()"><span class="app-tile t-red">${DLG_ICONS.logout}</span><span class="min-w-0 flex-1"><b class="text-rose-500">${esc(t('logout'))}</b><small>${esc(t('logout_sub'))}</small></span></button>` : ''}
    </div>`;
}

/* ---------- appearance ---------- */
function appearancePage() {
  const s = draft;
  const blur = s.glass_blur ?? 40;
  const op = s.surface_opacity ?? 10;
  const accent = (s.theme_color || '#38bdf8').toLowerCase();
  const isPreset = ACCENTS.some(c => c.hex === accent);
  return `
    <p class="group-label !mt-2">${esc(t('preview'))}</p>
    <div class="relative overflow-hidden r-card p-3.5" style="background:var(--wp);box-shadow:inset 0 0 0 1px var(--divider)">
      <div class="glass p-3.5">
        <div class="flex items-center gap-3">
          <img src="/icons/icon-512-maskable.png" alt="" class="r-icon h-11 w-11 shrink-0 shadow-md">
          <div class="min-w-0 flex-1"><b class="block truncate text-[.95rem]">Ubuntu Update</b>
            <small class="muted block text-[.74rem]">${(current.packages || []).length} ${esc(t('packages'))} · ${esc(t('security_badge'))} ${current.security_count || 0}</small></div>
          <span class="badge b-accent">HOST</span>
        </div>
        <div class="mt-3 flex gap-2">
          <span class="btn btn-accent flex-1 py-2 text-[.76rem]">${esc(t('update'))}</span>
          <span class="btn glass-ctl flex-1 py-2 text-[.76rem]">${esc(t('preview'))}</span>
        </div>
      </div>
    </div>

    <p class="group-label">${esc(t('theme'))}</p>
    <div class="seg">${['system', 'light', 'dark'].map(v => `<button class="${(s.theme || 'system') === v ? 'active' : ''}" onclick="draft.theme='${v}';previewDraft();renderSettings()">${esc(themeName(v))}</button>`).join('')}</div>

    <p class="group-label"><span>${esc(t('theme_color'))}</span><span class="val">${esc(accentName(accent))}</span></p>
    <div class="glass flex items-center justify-between gap-2 p-3.5">
      <div class="flex min-w-0 items-center gap-2">
        ${ACCENTS.map(c => `<button class="swatch ${accent === c.hex ? 'on' : ''}" style="background:${c.hex};color:${c.hex}" aria-label="${esc(t('accent_' + c.name.toLowerCase()))}" aria-pressed="${accent === c.hex}" onclick="setAccent('${c.hex}')">${accent === c.hex ? uiIcon('check', '') : ''}</button>`).join('')}
      </div>
      <label class="color-pick shrink-0" title="${esc(t('custom_color'))}">
        <input id="hexField" class="field hex-field" value="${esc(accent.toUpperCase())}" maxlength="7" spellcheck="false" autocapitalize="characters"
          onclick="event.preventDefault();this.focus()" onchange="setAccentText(this.value)" onkeydown="if(event.key==='Enter'){this.blur()}" aria-label="Hex">
        <input type="color" value="${esc(accent)}" oninput="setAccent(this.value, true)" onchange="renderSettings()" aria-label="${esc(t('custom_color'))}" style="${isPreset ? '' : 'box-shadow:0 0 0 2px var(--base),0 0 0 4px var(--accent);border-radius:50%'}">
      </label>
    </div>

    <p class="group-label"><span>${esc(t('wallpaper'))}</span><span class="val">${esc(wallpaperName(s.wallpaper))}</span></p>
    <div class="grid grid-cols-5 gap-2">
      ${WALLPAPERS.map(w => `<button class="opt !p-1.5 ${s.wallpaper === w ? 'on' : ''}" onclick="draft.wallpaper='${w}';previewDraft();renderSettings()" aria-label="${esc(wallpaperName(w))}">
        <span class="wp-thumb block" data-wp="${w}" style="--wp:${wallpaperThumb(w)}"></span>
        <span class="mt-1 block text-[.64rem] font-semibold leading-tight">${esc(wallpaperName(w))}</span></button>`).join('')}
    </div>

    <p class="group-label"><span>${esc(t('text_size'))}</span><span class="val">${esc(textSizeName(s.text_size))}</span></p>
    <div class="seg">${TEXT_SIZES.map((id, i) => `<button class="${s.text_size === id ? 'active' : ''}" style="font-size:${12 + i * 2.5}px" onclick="draft.text_size='${id}';previewDraft();renderSettings()">Aa</button>`).join('')}</div>

    <p class="group-label"><span>${esc(t('ui_style'))}</span><span class="val">${esc(cornerName(s.corner_style))}</span></p>
    <div class="grid grid-cols-3 gap-2.5">
      ${CORNER_STYLES.map(id => {
        const r = { rounded: '9999px', squircle: '9px', sharp: '2px' }[id];
        const card = { rounded: '14px', squircle: '8px', sharp: '2px' }[id];
        return `<button onclick="draft.corner_style='${id}';previewDraft();renderSettings()" class="opt ${s.corner_style === id ? 'on' : ''}">
          <span class="mx-auto flex h-11 w-[72px] flex-col justify-center gap-1.5 p-1.5" style="border-radius:${card};background:var(--subtle-2)">
            <span class="block h-2.5 w-full" style="background:var(--accent);border-radius:${r}"></span>
            <span class="block h-2.5 w-2/3" style="background:var(--faint);border-radius:${r}"></span></span>
          <span class="mt-2 block text-[.76rem] font-semibold">${esc(cornerName(id))}</span></button>`;
      }).join('')}
    </div>

    <p class="group-label">${esc(t('glass_material'))}</p>
    <div class="glass space-y-4 p-4">
      <div>
        <div class="flex justify-between text-[.86rem]"><b>${esc(t('glass_blur'))}</b><span id="blurVal" class="accent-text font-mono font-semibold">${blur} px</span></div>
        <input type="range" min="0" max="64" value="${blur}" class="range mt-2.5" style="--fill:${(blur / 64 * 100).toFixed(1)}%"
          oninput="draft.glass_blur=+this.value;this.style.setProperty('--fill',(this.value/64*100)+'%');document.getElementById('blurVal').textContent=this.value+' px';applyLook(draft);updateSaveBar()">
      </div>
      <div>
        <div class="flex justify-between text-[.86rem]"><b>${esc(t('surface_opacity'))}</b><span id="opVal" class="accent-text font-mono font-semibold">${op} %</span></div>
        <input type="range" min="4" max="30" value="${op}" class="range mt-2.5" style="--fill:${((op - 4) / 26 * 100).toFixed(1)}%"
          oninput="draft.surface_opacity=+this.value;this.style.setProperty('--fill',((this.value-4)/26*100)+'%');document.getElementById('opVal').textContent=this.value+' %';applyLook(draft);updateSaveBar()">
      </div>
      <button onclick="draft.glass_blur=40;draft.surface_opacity=10;applyLook(draft);renderSettings()" class="btn btn-soft w-full py-2 text-[.78rem]">${esc(t('reset_default'))}</button>
    </div>

    <p class="group-label">${esc(t('splash_title'))}</p>
    <div class="glass" data-splash-settings>
      ${toggleRow(t('splash_toggle'), t('splash_sub'), s.splash !== 'off', "draft.splash=draft.splash==='off'?'on':'off';renderSettings()")}
      <div class="row"><span class="min-w-0 flex-1 text-[.86rem] font-semibold">${esc(t('splash_preview'))}</span>
        <button onclick="if(window.UU_SPLASH_PREVIEW)UU_SPLASH_PREVIEW()" class="btn btn-soft accent-text px-4 py-1.5 text-[.78rem]" data-splash-preview>${esc(t('splash_preview_btn'))}</button></div>
    </div>

    <p class="group-label">${esc(t('zoom_title'))}</p>
    <div class="glass" data-zoom-settings>
      ${toggleRow(t('zoom_toggle'), t('zoom_sub'), s.pwa_zoom === 'on', "draft.pwa_zoom=draft.pwa_zoom==='on'?'off':'on';applyLook(draft);renderSettings()")}
    </div>
    <p class="px-1 pt-1.5 text-[.72rem] muted leading-relaxed">${esc(t('zoom_help'))}</p>`;
}

function wallpaperThumb(w) {
  const light = document.documentElement.classList.contains('light');
  const g = (shape, at, c) => `radial-gradient(${shape} at ${at}, ${c} 0%, transparent 72%)`;
  const BASES = { aurora: ['#090f1d', '#e5eef9'], midnight: ['#0a0f1c', '#e7eaf7'], sunset: ['#140b14', '#f9ecef'], forest: ['#07130f', '#e5f3ec'], graphite: ['#0d1016', '#eceff4'] };
  const base = (BASES[w] || BASES.aurora)[light ? 1 : 0];
  const map = {
    aurora: [g('ellipse 90% 60%', '10% 40%', 'rgba(14,165,233,.55)'), g('ellipse 80% 60%', '95% 60%', 'rgba(192,38,211,.45)'), g('ellipse 90% 50%', '40% 100%', 'rgba(79,70,229,.45)')],
    midnight: [g('ellipse 100% 70%', '50% 50%', 'rgba(99,102,241,.55)')],
    sunset: [g('ellipse 90% 60%', '15% 40%', 'rgba(244,63,94,.55)'), g('ellipse 80% 60%', '85% 80%', 'rgba(245,158,11,.45)')],
    forest: [g('ellipse 90% 60%', '85% 40%', 'rgba(16,185,129,.55)'), g('ellipse 80% 60%', '15% 85%', 'rgba(20,184,166,.35)')],
    graphite: [g('ellipse 100% 70%', '50% 50%', 'color-mix(in srgb, var(--accent) 40%, transparent)')],
  };
  return [...(map[w] || map.aurora), base].join(',');
}

function setAccent(hex, live) {
  if (!HEX_RE.test(hex)) return;
  draft.theme_color = hex.toLowerCase();
  applyLook(draft);
  if (live) {
    const f = document.getElementById('hexField');
    if (f) f.value = draft.theme_color.toUpperCase();
    updateSaveBar();
  } else renderSettings();
}
function setAccentText(v) {
  let s = String(v || '').trim();
  if (!s.startsWith('#')) s = '#' + s;
  if (/^#[0-9a-f]{3}$/i.test(s)) s = '#' + s.slice(1).split('').map(c => c + c).join('');
  if (HEX_RE.test(s)) setAccent(s);
  else { showToast(t('invalid_hex')); renderSettings(); }
}

/* ---------- language ---------- */
function languagePage() {
  const langs = [
    { id: 'vi', flag: 'vi', name: 'Tiếng Việt', sub: 'Vietnamese' },
    { id: 'en', flag: 'us', name: 'English', sub: 'English (US)' },
  ];
  return `<div class="glass mt-2">
    ${langs.map(l => `<button class="row" onclick="draft.language='${l.id}';previewDraft();render();renderSettings()">
      <span class="flag-icon r-chip" style="width:34px;height:24px;overflow:hidden;flex:none;box-shadow:0 1px 4px rgba(0,0,0,.25)">${(FLAG_ICONS[l.flag] || '').replace('<svg ', '<svg style="width:100%;height:100%;display:block" ')}</span>
      <span class="min-w-0 flex-1"><b>${l.name}</b><small>${l.sub}</small></span>
      ${draft.language === l.id ? `<span class="accent-text">${uiIcon('check', 'h-5 w-5')}</span>` : ''}
    </button>`).join('')}
  </div>`;
}

/* ---------- general ---------- */
function toggleRow(label, sub, on, fn) {
  return `<div class="row"><span class="min-w-0 flex-1"><b>${esc(label)}</b>${sub ? `<small>${esc(sub)}</small>` : ''}</span>
    <button class="switch ${on ? 'on' : ''}" role="switch" aria-checked="${on}" aria-label="${esc(label)}" onclick="${fn}"></button></div>`;
}
function generalPage() {
  const ex = draft.exclude || [];
  const held = current.held || [];
  const snap = ensureSnap();
  const methods = ['auto', 'timeshift', 'btrfs', 'zfs'];
  return `
    <p class="group-label !mt-2">${esc(t('check_interval'))}</p>
    <div class="seg">${[0, 1, 2, 6, 12, 24].map(v => `<button class="${draft.check_interval_hours === v ? 'active' : ''}" onclick="draft.check_interval_hours=${v};renderSettings()">${v === 0 ? esc(t('interval_off')) : v + 'h'}</button>`).join('')}</div>

    <p class="group-label">${esc(t('behaviour'))}</p>
    <div class="glass">
      ${toggleRow(t('auto_sec'), t('auto_sec_sub'), !!draft.auto_security, 'draft.auto_security=!draft.auto_security;renderSettings()')}
      ${toggleRow(t('confirm_before'), t('confirm_before_sub'), draft.confirm_before_upgrade !== false, 'draft.confirm_before_upgrade=!draft.confirm_before_upgrade;renderSettings()')}
      ${toggleRow(t('include_phased'), t('include_phased_sub'), !!draft.include_phased, 'draft.include_phased=!draft.include_phased;renderSettings()')}
      ${toggleRow(t('notify_reboot'), '', draft.notify_reboot !== false, 'draft.notify_reboot=!draft.notify_reboot;renderSettings()')}
    </div>

    <p class="group-label">${esc(t('snapshot_title'))}</p>
    <div class="glass">
      ${toggleRow(t('snapshot_enable'), t('snapshot_sub'), !!snap.enabled, 'ensureSnap().enabled=!ensureSnap().enabled;renderSettings()')}
    </div>
    ${snap.enabled ? `<div class="seg mt-2">${methods.map(m => `<button class="${(snap.method || 'auto') === m ? 'active' : ''}" onclick="ensureSnap().method='${m}';renderSettings()">${esc(t('snap_method_' + m))}</button>`).join('')}</div>
      ${snap.method === 'btrfs' ? `<div class="glass mt-2 p-3.5"><label class="muted text-[.74rem] font-semibold">${esc(t('snapshot_target'))}</label>
        <input id="snapTarget" class="field mt-1.5" placeholder="/timeshift" value="${esc(snap.target || '')}" autocapitalize="none" spellcheck="false" oninput="ensureSnap().target=this.value"></div>` : ''}
      ${snap.method !== 'timeshift' ? `<p class="group-label">${esc(t('snapshot_keep'))}</p>
        <div class="seg">${[...new Set([0, 3, 5, 10, snap.keep || 0])].sort((a, b) => a - b).map(n => `<button class="${(snap.keep || 0) === n ? 'active' : ''}" onclick="ensureSnap().keep=${Number(n)};renderSettings()">${n ? Number(n) : esc(t('snapshot_keep_all'))}</button>`).join('')}</div>
        <p class="faint mt-2 px-2 text-[.72rem] leading-relaxed">${esc(t(snap.keep ? 'snapshot_keep_note' : 'snapshot_keep_all_note'))}</p>` : ''}
      <p class="faint mt-2 px-2 text-[.72rem] leading-relaxed">${esc(t('snapshot_note'))}</p>` : ''}

    <p class="group-label">${esc(t('excluded_title'))}</p>
    <div class="glass p-3.5">
      <div class="flex gap-2">
        <input id="excludeInput" type="text" placeholder="docker-ce" class="field flex-1 !py-2.5" autocapitalize="none" spellcheck="false" onkeydown="if(event.key==='Enter')addExclude()">
        <button onclick="addExclude()" class="btn btn-accent shrink-0 px-4 text-[.84rem]">${esc(t('add'))}</button>
      </div>
      <div class="mt-3 flex flex-wrap gap-2">
        ${ex.length ? ex.map(n => `<span class="r-chip inline-flex items-center gap-1.5 py-1 pl-3 pr-1 text-[.76rem] font-semibold" style="background:var(--subtle-2)">${esc(n)}
          <button onclick="removeExclude('${esc(n)}')" class="r-chip grid h-5 w-5 place-items-center muted hover:opacity-100" aria-label="Remove">${uiIcon('close', 'h-3 w-3')}</button></span>`).join('')
          : `<span class="muted text-[.78rem]">${esc(t('none_excluded'))}</span>`}
      </div>
    </div>

    <p class="group-label">${esc(t('held_title'))}</p>
    <div class="glass">
      ${held.length ? held.map(n => `<div class="row"><span class="min-w-0 flex-1 truncate font-mono text-[.8rem]">${esc(n)}</span>
        <button onclick="unholdPkg('${esc(n)}')" class="btn btn-soft accent-text px-3 py-1.5 text-[.74rem]">${esc(t('unhold'))}</button></div>`).join('')
        : `<p class="muted px-4 py-3.5 text-[.8rem]">${esc(t('none_held'))}</p>`}
    </div>`;
}

function addExclude() {
  const inp = document.getElementById('excludeInput');
  if (!inp) return;
  const v = inp.value.trim().toLowerCase();
  if (!v) return;
  if (!PKG_RE.test(v)) { showToast(t('invalid_pkg_name')); return; }
  if (!draft.exclude) draft.exclude = [];
  if (!draft.exclude.includes(v)) draft.exclude.push(v);
  renderSettings();
  setTimeout(() => { const i = document.getElementById('excludeInput'); if (i) i.focus(); }, 0);
}
function removeExclude(n) {
  draft.exclude = (draft.exclude || []).filter(x => x !== n);
  renderSettings();
}

/* ---------- about ---------- */
const GH_REPO = 'https://github.com/boystyle2010/ubuntu-update';
function linkRow(icon, tile, title, sub, href) {
  return `<a class="row" href="${href}" target="_blank" rel="noopener noreferrer">
    <span class="app-tile ${tile}">${uiIcon(icon, '')}</span>
    <span class="min-w-0 flex-1"><b>${esc(title)}</b><small class="truncate">${esc(sub)}</small></span>
    <span class="chev">${uiIcon('external', 'h-4 w-4')}</span></a>`;
}
// Release notes are plain text from GitHub: escaped first, then a tiny subset
// of Markdown (headings, bullets, **bold**, `code`) is turned into tags.
function renderNotes(md) {
  const lines = esc(md || '').split(/\r?\n/);
  let html = '', inList = false;
  const inline = s => s.replace(/\*\*(.+?)\*\*/g, '<b>$1</b>').replace(/`([^`]+)`/g, '<code class="font-mono text-[.92em]">$1</code>');
  for (const raw of lines) {
    const line = raw.trim();
    const li = line.match(/^[-*]\s+(.*)/);
    if (li) { if (!inList) { html += '<ul>'; inList = true; } html += `<li>${inline(li[1])}</li>`; continue; }
    if (inList) { html += '</ul>'; inList = false; }
    const h = line.match(/^#{1,4}\s+(.*)/);
    if (h) html += `<h4>${inline(h[1])}</h4>`;
    else if (line) html += `<p>${inline(line)}</p>`;
  }
  if (inList) html += '</ul>';
  return html;
}
let aboutState = { checking: false, notesOpen: false };
function aboutPage() {
  const cur = current.app_version || 'dev';
  const latest = current.latest_version || '';
  const avail = !!current.app_update_avail;
  const relUrl = current.latest_release_url || (GH_REPO + '/releases');
  const status = aboutState.checking
    ? `<span class="badge b-gray">${spinner()} ${esc(t('app_checking'))}</span>`
    : avail ? `<span class="badge b-bad">${esc(tf('app_new_ver', { v: latest }))}</span>`
    : latest ? `<span class="badge b-ok">${esc(t('app_uptodate'))}</span>` : `<span class="badge b-gray">${esc(t('app_not_checked'))}</span>`;
  const host = current.mode_code === 'host';
  const isPwa = window.matchMedia && matchMedia('(display-mode: standalone)').matches || navigator.standalone;
  return `
    <div class="glass mt-2 p-5 text-center">
      <img src="/icons/icon-512-maskable.png" alt="" class="brand-icon mx-auto h-20 w-20 shadow-xl">
      <h3 class="mt-3 text-[1.25rem] font-bold">Ubuntu Update</h3>
      <p class="muted mx-auto mt-1 max-w-xs text-[.8rem] leading-relaxed">${esc(t('about_desc'))}</p>
      <div class="mt-3 flex flex-wrap justify-center gap-1.5">
        <span class="badge b-accent font-mono">${esc(cur)}</span>
        <span class="badge ${host ? 'b-ok' : 'b-warn'}">${host ? 'Host Mode' : 'Container Mode'}</span>
        <span class="badge b-gray">amd64 · arm64</span>
      </div>
    </div>

    <p class="group-label">${esc(t('app_update_title'))}</p>
    <div class="glass p-4">
      <div class="flex items-center justify-between gap-3">
        <div class="min-w-0">
          <p class="text-[.9rem] font-bold">${esc(t('installed'))} <span class="font-mono">${esc(cur)}</span></p>
          <p class="muted mt-0.5 text-[.74rem]">${esc(t('latest'))} <span class="font-mono">${esc(latest || '—')}</span>${current.latest_published ? ' · ' + esc(formatStamp(current.latest_published)) : ''}</p>
        </div>
        ${status}
      </div>
      ${avail ? `<div class="tile mt-3 p-3 text-[.78rem] leading-relaxed">
          <p class="font-semibold">${esc(t('how_to_update'))}</p>
          <ul class="muted mt-1 list-disc pl-4"><li>${esc(t('how_casaos'))}</li><li>${esc(t('how_appmanager'))}</li><li><code class="font-mono">docker compose pull &amp;&amp; docker compose up -d</code></li></ul>
        </div>` : ''}
      ${current.latest_notes ? `<button onclick="aboutState.notesOpen=!aboutState.notesOpen;renderSettings()" class="btn btn-soft mt-3 w-full justify-between px-4 py-2.5 text-[.8rem]">
          <span>${esc(tf('release_notes_of', { v: latest }))}</span><span style="transform:rotate(${aboutState.notesOpen ? 90 : 0}deg);transition:transform .2s">${uiIcon('chevron', 'h-4 w-4')}</span></button>
        ${aboutState.notesOpen ? `<div class="notes tile mt-2 max-h-80 overflow-auto p-3 text-[.78rem] leading-relaxed">${renderNotes(current.latest_notes)}</div>` : ''}` : ''}
      <div class="mt-3 grid grid-cols-2 gap-2">
        <button onclick="checkAppUpdateUI()" ${aboutState.checking ? 'disabled' : ''} class="btn btn-soft py-2.5 text-[.8rem]">${esc(t('app_check_update'))}</button>
        <a href="${esc(relUrl)}" target="_blank" rel="noopener noreferrer" class="btn ${avail ? 'btn-accent' : 'btn-soft'} py-2.5 text-[.8rem]">${esc(t('app_view_release'))}</a>
      </div>
      ${homeosUpdateCard()}
      <p class="faint mt-2 text-center text-[.68rem]">${current.app_checked_at ? esc(tf('last_checked_at', { t: formatStamp(current.app_checked_at) })) : ''}</p>
    </div>

    <p class="group-label">${esc(t('this_server'))}</p>
    <div class="glass">
      ${infoRow(t('host'), current.host || '—')}
      ${infoRow(t('kernel'), current.kernel || '—', true)}
      ${infoRow(t('uptime'), (current.uptime || '—').replace(/^up\s+/, ''))}
      ${infoRow(t('display'), (isPwa ? t('display_pwa') : t('display_browser')) + ' · ' + (document.documentElement.classList.contains('light') ? themeName('light') : themeName('dark')))}
    </div>

    <p class="group-label">${esc(t('links'))}</p>
    <div class="glass">
      ${linkRow('code', 't-purple', t('source_code'), 'github.com/boystyle2010/ubuntu-update', GH_REPO)}
      ${linkRow('doc', 't-amber', t('releases_changelog'), 'Releases · CHANGELOG.md', GH_REPO + '/blob/main/CHANGELOG.md')}
      ${linkRow('cube', 't-blue', t('ghcr_image'), 'ghcr.io/boystyle2010/ubuntu-update', 'https://github.com/boystyle2010/ubuntu-update/pkgs/container/ubuntu-update')}
      ${linkRow('bug', 't-pink', t('report_bug'), 'Issues', GH_REPO + '/issues')}
    </div>
    <p class="faint mt-5 text-center text-[.7rem] leading-relaxed">© 2026 boystyle2010 · ${esc(t('license_text'))}<br>
      <a href="${GH_REPO}/blob/main/LICENSE" target="_blank" rel="noopener noreferrer" class="accent-text font-semibold">MIT License</a></p>`;
}
function infoRow(k, v, mono) {
  return `<div class="row"><span class="muted w-24 shrink-0 text-[.8rem]">${esc(k)}</span><span class="min-w-0 flex-1 truncate text-right text-[.82rem] font-semibold ${mono ? 'font-mono' : ''}">${esc(v)}</span></div>`;
}

async function checkAppUpdateUI() {
  aboutState.checking = true;
  renderSettings();
  try {
    const r = await apiFetch('/api/app-update/check', { method: 'POST' });
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error();
    Object.assign(current, {
      app_version: d.app_version || current.app_version, latest_version: d.latest_version || '',
      latest_release_url: d.latest_url || '', app_update_avail: !!d.app_update_avail,
      latest_notes: d.latest_notes || '', latest_published: d.latest_published || '', app_checked_at: d.app_checked_at || ''
    });
    showToast(current.app_update_avail ? tf('app_new_ver', { v: current.latest_version }) : t('app_uptodate'));
  } catch {
    showToast(t('app_check_failed'));
  } finally {
    aboutState.checking = false;
    renderSettings();
    render();
  }
}

/* ---------- disk & junk cleaner ---------- */
const JUNK_ICONS = { apt_cache: 'database', apt_autoremove: 'cube', journal: 'doc', old_logs: 'doc', tmp_files: 'cloud', crash_reports: 'bug', snap_old: 'cube' };
let cleanerState = {
  loading: false, report: null, job: null, open: {},
  selected: new Set(['apt_cache', 'apt_autoremove', 'journal', 'crash_reports', 'snap_old']),
};
let _cleanerTimer = null;
function stopCleanerPoll() { clearTimeout(_cleanerTimer); _cleanerTimer = null; }

async function openCleanerPage() {
  settingsPage = 'cleaner';
  renderSettings();
  const body = document.getElementById('settingsBody');
  if (body) body.scrollTop = 0;
  // A clean-up may already be running (started earlier / another device).
  try {
    const d = await (await apiFetch('/api/cleaner/status')).json();
    cleanerState.job = d.job;
    if (d.report) cleanerState.report = d.report;
    if (d.job && d.job.running) { pollCleaner(); renderSettings(); return; }
  } catch {}
  scanCleanerUI();
}

async function scanCleanerUI() {
  cleanerState.loading = true;
  renderSettings();
  try {
    const r = await apiFetch('/api/cleaner/scan', { method: 'POST' });
    const d = await r.json();
    if (d.ok && d.report) cleanerState.report = d.report;
    if (r.status === 409) pollCleaner();
  } catch {} finally {
    cleanerState.loading = false;
    if (settingsPage === 'cleaner') renderSettings();
    loadJunkHint();
  }
}

function toggleJunkItem(id) {
  if (cleanerState.selected.has(id)) cleanerState.selected.delete(id);
  else cleanerState.selected.add(id);
  renderSettings();
}

function fmtBytesJS(b) {
  if (!b || b <= 0) return '0 B';
  if (b >= 1073741824) return (b / 1073741824).toFixed(2) + ' GB';
  if (b >= 1048576) return (b / 1048576).toFixed(1) + ' MB';
  if (b >= 1024) return (b / 1024).toFixed(1) + ' KB';
  return b + ' B';
}
function junkMeta(it) {
  const sub = {
    apt_autoremove: tf('junk_apt_autoremove_sub', { n: it.count || 0 }),
    crash_reports: tf('junk_crash_reports_sub', { n: it.count || 0 }),
    snap_old: tf('junk_snap_old_sub', { n: it.count || 0 }),
  }[it.id] || t('junk_' + it.id + '_sub');
  return [t('junk_' + it.id), sub];
}

function cleanerPage() {
  const rep = cleanerState.report;
  const job = cleanerState.job;
  const running = !!(job && job.running);
  if (!rep && (cleanerState.loading || running)) {
    return `<div class="glass mt-2 p-8 text-center"><div class="accent-text mx-auto w-fit">${spinner()}</div>
      <p class="muted mt-3 text-[.84rem]">${esc(running ? t('cleaner_cleaning') : t('cleaner_scanning'))}</p></div>`;
  }
  const disk = (rep && rep.disk) || { used_percent: 0, total: '—', used: '—', free: '—' };
  const items = (rep && rep.items) || [];
  let selBytes = 0;
  items.forEach(it => { if (cleanerState.selected.has(it.id)) selBytes += it.bytes; });
  const pct = Math.min(100, disk.used_percent || 0);
  const tone = pct >= 90 ? 'var(--bad)' : pct >= 75 ? 'var(--warn)' : 'var(--accent)';

  let jobBox = '';
  if (running) {
    const idx = job.step_index || 0, tot = job.step_total || 1;
    const stepName = job.step === 'rescan' ? t('cleaner_rescanning') : (job.step && job.step !== 'scan' ? t('junk_' + job.step) : t('cleaner_starting'));
    jobBox = `<div class="glass mt-2 p-4"><div class="flex items-center justify-between gap-2 text-[.84rem]"><b>${esc(t('cleaner_cleaning'))}</b><span class="muted font-mono text-[.74rem]">${Math.min(idx, tot)}/${tot}</span></div>
      <div class="bar mt-2.5"><i style="width:${(Math.max(idx - 1, 0) / tot * 100).toFixed(0)}%"></i></div>
      <p class="muted mt-2 truncate text-[.76rem]">${esc(stepName)}</p></div>`;
  } else if (job && job.finished_at) {
    const failed = (job.failed || []).length;
    jobBox = `<div class="glass mt-2 flex items-center gap-3 p-3.5">
      <span class="app-tile ${failed ? 't-amber' : 't-green'}">${failed ? DLG_ICONS.warn : uiIcon('check', '')}</span>
      <div class="min-w-0 flex-1"><b class="text-[.88rem]">${esc(tf('cleaner_freed_toast', { size: job.freed || '0 B' }))}</b>
      <small class="muted block text-[.74rem]">${esc((job.changed || []).length ? t('cleaner_changed') : failed ? tf('cleaner_some_failed', { n: failed }) : tf('cleaner_done_at', { t: job.finished_at }))}</small></div></div>`;
  }

  return `${jobBox}
    <div class="glass mt-2 p-4">
      <div class="flex items-end justify-between gap-2">
        <div><p class="muted text-[.72rem] font-semibold uppercase tracking-wider">${esc(t('cleaner_disk'))}</p>
          <p class="mt-0.5 text-[1.5rem] font-bold leading-none">${pct.toFixed(1)}<span class="muted text-[.9rem]"> %</span></p></div>
        <span class="muted text-[.74rem]">${esc(disk.used)} / ${esc(disk.total)}</span>
      </div>
      <div class="bar mt-3"><i style="width:${pct.toFixed(1)}%;background:${tone}"></i></div>
      <div class="mt-3 grid grid-cols-3 gap-2 text-center">
        <div class="tile py-2"><span class="muted block text-[.68rem]">${esc(t('cleaner_used'))}</span><b class="mt-0.5 block font-mono text-[.8rem]">${esc(disk.used)}</b></div>
        <div class="tile py-2"><span class="muted block text-[.68rem]">${esc(t('cleaner_free'))}</span><b class="mt-0.5 block font-mono text-[.8rem] text-emerald-500">${esc(disk.free)}</b></div>
        <div class="tile py-2"><span class="muted block text-[.68rem]">${esc(t('cleaner_total_junk'))}</span><b class="mt-0.5 block font-mono text-[.8rem] text-amber-500">${esc(rep ? rep.total_junk : '0 B')}</b></div>
      </div>
    </div>

    <p class="group-label"><span>${esc(t('cleaner_items'))}</span><span class="val">${rep ? esc(tf('scanned_at', { t: rep.scanned_at })) : ''}</span></p>
    <div class="glass">
      ${items.map(it => {
        const [title, sub] = junkMeta(it);
        const on = cleanerState.selected.has(it.id);
        const empty = it.bytes <= 0 && !(it.count > 0);
        const open = !!cleanerState.open[it.id];
        return `<div class="row ${empty ? 'opacity-75' : ''}" style="align-items:flex-start">
          <span class="app-tile ${it.risk === 'review' ? 't-amber' : 't-green'} mt-0.5">${uiIcon(JUNK_ICONS[it.id] || 'database', '')}</span>
          <div class="min-w-0 flex-1">
            <div class="flex items-center justify-between gap-2"><b class="truncate text-[.88rem]">${esc(title)}</b>
              <span class="shrink-0 font-mono text-[.74rem] font-bold ${it.bytes > 0 ? 'accent-text' : 'faint'}">${esc(it.size)}</span></div>
            <small>${esc(sub)}</small>
            ${it.risk === 'review' && it.count ? `<small class="mt-1 !text-amber-500">${esc(t('junk_review_hint'))}</small>` : ''}
            ${it.details && it.details.length ? `<button onclick="cleanerState.open['${it.id}']=!cleanerState.open['${it.id}'];renderSettings()" class="accent-text mt-1 text-[.74rem] font-semibold">${esc(open ? t('hide_details') : tf('show_details', { n: it.count || it.details.length }))}</button>
              ${open ? `<div class="tile mt-1.5 max-h-40 overflow-auto px-2.5 py-2 font-mono text-[.7rem] leading-relaxed">${it.details.map(esc).join('<br>')}</div>` : ''}` : ''}
          </div>
          <button class="switch mt-0.5 ${on ? 'on' : ''}" role="switch" aria-checked="${on}" aria-label="${esc(title)}" ${running ? 'disabled' : ''} onclick="toggleJunkItem('${it.id}')"></button>
        </div>`;
      }).join('')}
    </div>
    <p class="faint mt-2 px-2 text-[.7rem] leading-relaxed">${esc(t('cleaner_safe_note'))}</p>

    <div class="mt-4 flex gap-2.5">
      <button onclick="scanCleanerUI()" ${cleanerState.loading || running ? 'disabled' : ''} class="btn glass-ctl px-4 py-3 text-[.84rem]">${cleanerState.loading ? spinner() : ''}${esc(t('cleaner_rescan'))}</button>
      <button onclick="runCleanerUI()" ${running || cleanerState.loading || cleanerState.selected.size === 0 ? 'disabled' : ''} class="btn btn-accent flex-1 py-3 text-[.84rem]">
        ${running ? spinner() + esc(t('cleaner_cleaning')) : esc(tf('cleaner_run', { size: fmtBytesJS(selBytes) }))}</button>
    </div>`;
}

async function runCleanerUI() {
  const items = ((cleanerState.report || {}).items || []).filter(it => cleanerState.selected.has(it.id));
  if (!items.length) return;
  const total = items.reduce((a, it) => a + it.bytes, 0);
  const ok = await uiConfirm({
    icon: 'trash', tone: items.some(it => it.risk === 'review') ? 'warn' : 'accent',
    title: tf('confirm_clean_title', { size: fmtBytesJS(total) }),
    message: t('confirm_clean_msg'),
    will: items.filter(it => it.bytes > 0 || it.count > 0).map(it => `${junkMeta(it)[0]} — ${it.size}`).concat(items.some(it => !(it.bytes > 0 || it.count > 0)) ? [t('will_check_empty')] : []),
    confirm: t('cleanup')
  });
  if (!ok) return;
  const r = await apiFetch('/api/cleaner/run', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ids: items.map(it => it.id) })
  });
  const d = await r.json().catch(() => ({}));
  if (!r.ok || !d.ok) {
    if (d.error === 'busy') showToast(t('cleaner_busy'));
    else toastAuth(d);
    if (d.error === 'scan_first') scanCleanerUI();
    return;
  }
  cleanerState.job = { running: true, step: 'scan', step_index: 0, step_total: items.length };
  renderSettings();
  pollCleaner();
}

async function pollCleaner() {
  stopCleanerPoll();
  try {
    const d = await (await apiFetch('/api/cleaner/status')).json();
    const wasRunning = cleanerState.job && cleanerState.job.running;
    cleanerState.job = d.job;
    if (d.report) cleanerState.report = d.report;
    if (d.job && d.job.running) {
      _cleanerTimer = setTimeout(pollCleaner, 1200);
    } else if (wasRunning) {
      showToast(tf('cleaner_freed_toast', { size: d.job.freed || '0 B' }));
      refresh();
      loadJunkHint();
    }
  } catch { _cleanerTimer = setTimeout(pollCleaner, 3000); }
  if (settingsPage === 'cleaner' && isSettingsOpen()) renderSettings();
}

/* ---------- security & 2FA ---------- */
let secState = { username: 'admin', totp_enabled: false, setupSecret: '', setupUrl: '', busy: false };
let otpEnable = null, otpDisable = null;

async function openSecurityPage() {
  settingsPage = 'security';
  endOTPSetup();
  secState.setupUrl = '';
  renderSettings();
  const body = document.getElementById('settingsBody');
  if (body) body.scrollTop = 0;
  try {
    const d = await (await apiFetch('/api/auth/info')).json();
    if (d.ok) { secState.username = d.username || 'admin'; secState.totp_enabled = !!d.totp_enabled; secState.backup_left = d.backup_left || 0; renderSettings(); }
  } catch {}
}

function buildQRSvg(text) {
  if (typeof qrcode === 'undefined' || !text) return '';
  try { const qr = qrcode(0, 'M'); qr.addData(text); qr.make(); return qr.createSvgTag({ scalable: true, margin: 2 }); } catch { return ''; }
}

function securityPage() {
  const qrSvg = secState.setupUrl ? buildQRSvg(secState.setupUrl) : '';
  const authOn = current.auth_enabled !== false;
  return `
    ${!authOn ? `<div class="glass mt-2 flex gap-3 p-3.5"><span class="app-tile t-red">${DLG_ICONS.warn}</span><p class="text-[.8rem] leading-snug"><b>${esc(t('pw_none_title'))}</b><br><span class="muted">${esc(t('pw_none_text'))}</span></p></div>` : ''}
    ${current.default_password ? `<div class="glass mt-2 flex gap-3 p-3.5"><span class="app-tile t-red">${DLG_ICONS.warn}</span><p class="text-[.8rem] leading-snug"><b>${esc(t('pw_default_title'))}</b><br><span class="muted">${esc(t('pw_default_text'))}</span></p></div>` : ''}

    ${authOn ? `<p class="group-label">${esc(t('cred_section'))}</p>
    <div class="glass space-y-3 p-4">
      <label class="block"><span class="muted mb-1.5 ml-1 block text-[.72rem] font-semibold">${esc(t('new_user'))}</span>
        <input id="secNewUser" type="text" value="${esc(secState.username)}" class="field" autocomplete="username" autocapitalize="none" spellcheck="false"></label>
      <label class="block"><span class="muted mb-1.5 ml-1 block text-[.72rem] font-semibold">${esc(t('cur_pass'))}</span>
        <input id="secCurPass" type="password" autocomplete="current-password" class="field" placeholder="••••••••"></label>
      <label class="block"><span class="muted mb-1.5 ml-1 block text-[.72rem] font-semibold">${esc(t('new_pass'))}</span>
        <input id="secNewPass" type="password" autocomplete="new-password" class="field" placeholder="${esc(t('new_pass_ph'))}" oninput="pwStrength(this.value)"></label>
      <label class="block"><span class="muted mb-1.5 ml-1 block text-[.72rem] font-semibold">${esc(t('new_pass2'))}</span>
        <input id="secNewPass2" type="password" autocomplete="new-password" class="field" placeholder="••••••••"></label>
      <div><div class="bar !h-1.5"><i id="pwBar" style="width:0%"></i></div><p id="pwHint" class="faint mt-1 text-[.7rem]">${esc(t('pw_rules'))}</p></div>
      <button onclick="saveCredentialsUI()" ${secState.busy ? 'disabled' : ''} class="btn btn-accent w-full py-3 text-[.86rem]">${esc(t('update_cred'))}</button>
      <p class="faint text-[.7rem] leading-relaxed">${esc(t('cred_note'))}</p>
    </div>` : ''}

    <p class="group-label"><span>${esc(t('otp_section'))}</span><span class="badge ${secState.totp_enabled ? 'b-ok' : 'b-gray'}">${esc(secState.totp_enabled ? t('otp_on') : t('otp_off'))}</span></p>
    <div class="glass space-y-3.5 p-4">
      <p class="muted text-[.8rem] leading-relaxed">${esc(t('otp_desc'))}</p>
      ${!secState.totp_enabled && !secState.setupSecret ? `<button onclick="startOTPSetupUI()" ${authOn ? '' : 'disabled'} class="btn btn-accent w-full py-3 text-[.86rem]">${esc(t('otp_setup_btn'))}</button>
        ${authOn ? '' : `<p class="faint text-[.72rem]">${esc(t('otp_need_password'))}</p>`}` : ''}
      ${!secState.totp_enabled && secState.setupSecret ? `
        <p class="text-[.8rem] leading-relaxed">${esc(t('otp_scan_hint'))}</p>
        ${qrSvg ? `<div class="r-tile mx-auto h-48 w-48 overflow-hidden bg-white p-2 shadow-lg">${qrSvg}</div>` : ''}
        <div class="tile flex items-center gap-2 px-3 py-2.5">
          <code class="min-w-0 flex-1 break-all font-mono text-[.74rem] font-bold select-all">${esc(secState.setupSecret.replace(/(.{4})/g, '$1 ').trim())}</code>
          <button onclick="copyOTPSecret(this.previousElementSibling)" class="btn btn-soft accent-text shrink-0 px-3 py-1.5 text-[.74rem]">${esc(t('otp_copy'))}</button>
        </div>
        <p class="muted ml-1 text-[.72rem] font-semibold">${esc(t('otp_enter_code'))}</p>
        <div id="otpEnableBox"></div>
        <div class="grid grid-cols-2 gap-2">
          <button onclick="endOTPSetup();renderSettings()" class="btn btn-soft py-2.5 text-[.84rem]">${esc(t('cancel'))}</button>
          <button onclick="confirmOTPEnableUI()" class="btn btn-accent py-2.5 text-[.84rem]">${esc(t('otp_activate'))}</button>
        </div>` : ''}
      ${secState.totp_enabled ? `
        <input id="otpDisPass" type="password" autocomplete="current-password" placeholder="${esc(t('cur_pass'))}" class="field">
        <p class="muted ml-1 text-[.72rem] font-semibold">${esc(t('otp_enter_code'))}</p>
        <div id="otpDisableBox"></div>
        <button onclick="disableOTPUI()" class="btn btn-danger w-full py-3 text-[.86rem]">${esc(t('otp_disable_btn'))}</button>` : ''}
    </div>
    ${backupCodesSection()}`;
}

function mountOtpInputs() {
  const a = document.getElementById('otpEnableBox');
  otpEnable = a ? otpInput(a, { onComplete: () => confirmOTPEnableUI() }) : null;
  const b = document.getElementById('otpDisableBox');
  otpDisable = b ? otpInput(b, {}) : null;
}

function pwStrength(v) {
  let score = 0;
  if (v.length >= 8) score++;
  if (v.length >= 12) score++;
  if (/[a-z]/.test(v) && /[A-Z]/.test(v)) score++;
  if (/\d/.test(v)) score++;
  if (/[^A-Za-z0-9]/.test(v)) score++;
  const bar = document.getElementById('pwBar'), hint = document.getElementById('pwHint');
  if (!bar) return;
  const colors = ['var(--bad)', 'var(--bad)', 'var(--warn)', 'var(--warn)', 'var(--ok)', 'var(--ok)'];
  bar.style.width = (v ? Math.max(12, score / 5 * 100) : 0) + '%';
  bar.style.background = colors[score];
  hint.textContent = !v ? t('pw_rules') : v.length < 8 ? t('err_weak_pass') : t('pw_level_' + Math.min(3, Math.ceil(score / 1.7)));
}

async function saveCredentialsUI() {
  const val = id => (document.getElementById(id) || {}).value || '';
  const curPass = val('secCurPass'), newUser = val('secNewUser').trim(), newPass = val('secNewPass'), newPass2 = val('secNewPass2');
  const userChanged = newUser && newUser !== secState.username;
  if (!userChanged && !newPass) { showToast(t('nothing_changed')); return; }
  if (newPass && newPass.length < 8) { showToast(t('err_weak_pass')); return; }
  if (newPass !== newPass2) { showToast(t('err_pass_mismatch')); return; }
  if (!curPass) { showToast(t('err_need_cur_pass')); return; }
  const will = [];
  if (userChanged) will.push(tf('will_rename', { from: secState.username, to: newUser }));
  if (newPass) will.push(t('will_new_pass'), t('will_signout_others'));
  const ok = await uiConfirm({
    icon: 'lock', tone: 'warn',
    title: newPass ? t('confirm_pass_title') : t('confirm_user_title'),
    message: t('confirm_cred_msg'), will, confirm: t('confirm_change')
  });
  if (!ok) return;
  secState.busy = true;
  try {
    const r = await apiFetch('/api/auth/credentials', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ current_password: curPass, new_username: newUser, new_password: newPass })
    });
    const d = await r.json().catch(() => ({}));
    if (r.ok && d.ok) {
      secState.username = d.username;
      showToast(t('cred_saved'));
      await refresh();
    } else {
      const map = { invalid_username: t('err_invalid_user'), weak_password: t('err_weak_pass') };
      if (map[d.error]) showToast(map[d.error]); else toastAuth(d);
    }
  } finally {
    secState.busy = false;
    renderSettings();
  }
}

// The password typed to start 2FA setup also confirms its last step.
let otpSetupPw = {};
function endOTPSetup() { secState.setupSecret = ''; secState.setupUrl = ''; otpSetupPw = {}; }

async function startOTPSetupUI() {
  otpSetupPw = {};
  const d = await postConfirmed('/api/auth/otp/setup', {}, { message: t('pw_msg_otp'), keep: otpSetupPw });
  if (!d) return;
  if (d.ok) {
    secState.setupSecret = d.secret;
    secState.setupUrl = d.otpauth_url;
    renderSettings();
    if (otpEnable) otpEnable.focus();
  } else toastAuth(d);
}

function copyOTPSecret(el) {
  if (secState.setupSecret) copyText(secState.setupSecret, t('otp_copied'), el);
}

let _otpBusy = false;
async function confirmOTPEnableUI() {
  if (!otpEnable || _otpBusy) return;
  const code = otpEnable.value();
  if (code.length !== 6) { otpEnable.error(); return; }
  _otpBusy = true;
  try {
    const d = await postConfirmed('/api/auth/otp/enable', { code }, { message: t('pw_msg_otp'), keep: otpSetupPw });
    if (!d) return;
    if (d.ok) {
      secState.totp_enabled = true; endOTPSetup();
      secState.backup_left = (d.backup_codes || []).length;
      showToast(t('otp_enabled_toast'));
      renderSettings();
      if (d.backup_codes) showBackupCodes(d.backup_codes);
    } else {
      if (d.error === 'invalid_otp') otpEnable.error();
      toastAuth(d);
    }
  } finally { _otpBusy = false; }
}

async function disableOTPUI() {
  const curPass = (document.getElementById('otpDisPass') || {}).value || '';
  const code = otpDisable ? otpDisable.value() : '';
  if (!curPass) { showToast(t('err_need_cur_pass')); return; }
  if (code.length !== 6) { if (otpDisable) otpDisable.error(); return; }
  const ok = await uiConfirm({
    icon: 'warn', tone: 'danger', title: t('confirm_otp_off_title'),
    will: [t('will_otp_off_1'), t('will_otp_off_2')], confirm: t('otp_disable_btn')
  });
  if (!ok) return;
  const r = await apiFetch('/api/auth/otp/disable', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ current_password: curPass, code }) });
  const d = await r.json().catch(() => ({}));
  if (r.ok && d.ok) { secState.totp_enabled = false; showToast(t('otp_disabled_toast')); renderSettings(); }
  else {
    if (d.error === 'invalid_otp' && otpDisable) otpDisable.error();
    toastAuth(d);
  }
}
