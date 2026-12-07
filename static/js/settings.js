/* settings.js — Giao diện Cài đặt kiểu AppManager (theo ảnh mẫu).
   Trang chính: Dark Mode, PERSONALIZATION (Appearance, Language),
   GENERAL (General, Storage & SSD, Notifications, Servers),
   SECURITY & ACCOUNTS (Vulnerability Scan, Security, SSO).
   Trang con: Appearance (màu, cỡ chữ, kiểu UI, kính), Language (cờ SVG),
   General (các cài đặt cập nhật cũ). */
let settingsPage = 'main';
const THEME_COLORS = [
  { id: 'blue', label: 'Blue', color: '#38bdf8' },
  { id: 'purple', label: 'Purple', color: '#a855f7' },
  { id: 'pink', label: 'Pink', color: '#ec4899' },
  { id: 'green', label: 'Green', color: '#10b981' },
  { id: 'orange', label: 'Orange', color: '#f59e0b' },
];
const TEXT_SIZES = [
  { id: 'small', label: 'Small', cls: 'text-small' },
  { id: 'default', label: 'Default', cls: 'text-default' },
  { id: 'large', label: 'Large', cls: 'text-large' },
  { id: 'huge', label: 'Huge', cls: 'text-huge' },
];
const CORNER_STYLES = [
  { id: 'rounded', label: 'Rounded' },
  { id: 'squircle', label: 'Soft' },
  { id: 'sharp', label: 'Crisp' },
  { id: 'pill', label: 'Pill' },
];
function colorName(id) { return (THEME_COLORS.find(c => c.id === id) || {}).label || id; }
function textSizeName(id) { return (TEXT_SIZES.find(c => c.id === id) || {}).label || id; }
function cornerName(id) { return (CORNER_STYLES.find(c => c.id === id) || {}).label || id; }

function applyAppearance() {
  const s = (typeof draft !== 'undefined' ? draft : current.settings) || {};
  document.body.dataset.themeColor = s.theme_color || 'pink';
  document.body.classList.remove('text-small', 'text-default', 'text-large', 'text-huge');
  document.body.classList.add('text-' + (s.text_size || 'default'));
  const root = document.documentElement;
  root.style.setProperty('--glass-blur', (s.glass_blur ?? 20) + 'px');
  root.style.setProperty('--glass-opacity', ((s.surface_opacity ?? 85) / 100).toFixed(2));
  applyCorner(s.corner_style || 'rounded');
}

function setRow(icon, tile, title, sub, onclick, extra) {
  return `<button class="set-row" onclick="${onclick}">
    <span class="set-tile ${tile}">${uiIcon(icon, 'h-6 w-6')}</span>
    <span class="min-w-0 flex-1"><b>${title}</b><small>${sub || ''}</small></span>
    ${extra || `<span class="set-chev">${uiIcon('chevron', 'h-5 w-5')}</span>`}
  </button>`;
}
function openSettings() {
  draft = JSON.parse(JSON.stringify(current.settings));
  settingsPage = 'main';
  renderSettings();
  const o = document.getElementById('settingsOverlay');
  o.classList.remove('hidden'); o.classList.add('flex');
}
function closeSettings() {
  const o = document.getElementById('settingsOverlay');
  o.classList.add('hidden'); o.classList.remove('flex');
  settingsPage = 'main';
}
function goSettingsPage(p) { settingsPage = p; renderSettings(); }

function renderSettings() {
  const el = document.getElementById('settingsBody');
  if (!el) return;
  applyLanguage(draft.language || 'vi');
  applyAppearance();
  if (settingsPage === 'appearance') { el.innerHTML = appearancePage(); return; }
  if (settingsPage === 'language') { el.innerHTML = languagePage(); return; }
  if (settingsPage === 'general') { el.innerHTML = generalPage(); return; }
  if (settingsPage === 'about') { el.innerHTML = aboutPage(); return; }
  const darkOn = draft.theme === 'dark';
  el.innerHTML = `
  <div class="settings-page px-5 py-6">
    <div class="flex items-start justify-between">
      <div><h2>${t('settings')}</h2><p class="mt-1 text-[15px] text-slate-400">${t('settings_sub')}</p></div>
      <button onclick="closeSettings()" class="btn-glass" aria-label="Close">×</button>
    </div>

    <div class="set-card mt-6">
      <div class="set-row" style="cursor:default">
        <span class="set-tile indigo">${uiIcon('moon', 'h-6 w-6')}</span>
        <span class="min-w-0 flex-1"><b>${t('dark_mode')}</b><small>${t('dark_mode_sub')}</small></span>
        <button class="set-toggle ${darkOn ? 'on' : ''}" onclick="setThemeVal(draft.theme==='dark'?'light':'dark')" aria-label="Dark Mode"></button>
      </div>
    </div>

    <p class="set-group-label">${t('personalization')}</p>
    <div class="set-card">
      ${setRow('appearance', 'purple', t('appearance'), `${colorName(draft.theme_color || 'pink')} · ${textSizeName(draft.text_size || 'default')} · ${cornerName(draft.corner_style || 'rounded')}`, "goSettingsPage('appearance')")}
      ${setRow('globe', 'pink', t('language'), draft.language === 'en' ? 'English' : 'Tiếng Việt', "goSettingsPage('language')")}
    </div>

    <p class="set-group-label">${t('general')}</p>
    <div class="set-card">
      ${setRow('gear', 'pink', t('general_row'), tf('auto_update_every', { h: draft.check_interval_hours || 6 }), "goSettingsPage('general')")}
      ${setRow('database', 'green', t('storage'), t('storage_sub'), "cleanUp()")}
      ${setRow('bell', 'amber', t('notifications'), draft.notify_reboot !== false ? t('notif_on') : t('notif_off'), "goSettingsPage('general')")}
    </div>

    <div class="set-card mt-6">
      ${setRow('info', 'purple', t('about'), 'Ubuntu Update • v1.0.0', "goSettingsPage('about')")}
    </div>

    <div class="mt-6 flex flex-wrap gap-2">
      <button onclick="saveSettings()" class="btn-ios rounded-full px-5 py-2.5 text-sm font-bold text-white" style="background:var(--accent)">${t('save')}</button>
      <button onclick="closeSettings()" class="btn-ios rounded-full bg-white/10 px-5 py-2.5 text-sm font-bold">${t('close')}</button>
    </div>
    <p class="mt-4 text-center font-mono text-xs text-slate-500">Ubuntu Update • Go + Tailwind 4 • v1.0</p>
  </div>`;
}

function subHeader(title) {
  return `<div class="settings-page px-5 py-6">
    <div class="flex items-center justify-between border-b border-slate-700/60 pb-4">
      <button onclick="goSettingsPage('main')" class="btn-glass" aria-label="Back">${uiIcon('back', 'h-5 w-5')}</button>
      <h2 style="font-size:22px">${title}</h2>
      <button onclick="closeSettings()" class="btn-glass" aria-label="Close">×</button>
    </div>`;
}

function appearancePage() {
  const s = draft;
  const previewIcon = appIconSvg('nextcloud') || APP_ICONS['app'] || '';
  return subHeader(t('appearance')) + `
    <div class="set-card mt-5 p-4">
      <div class="flex items-center gap-3">
        <span class="set-tile pink" style="width:56px;height:56px">${previewIcon.replace('<svg ', '<svg style="width:32px;height:32px" ')}</span>
        <span><b style="font-size:17px">Ubuntu Update</b><br><small style="color:#94a3b8">${tf('update_avail', { n: current.packages.length })}</small></span>
      </div>
      <div class="mt-4 flex items-center gap-3">
        <button onclick="upgradeAll()" class="btn-ios rounded-full px-5 py-2.5 text-sm font-bold text-white" style="background:var(--accent)">${t('update')}</button>
        <span class="rounded-full border border-pink-500/50 px-3 py-1 text-xs font-bold" style="color:var(--accent)">AUTO</span>
        <button class="set-toggle pink ${s.auto_security ? 'on' : ''}" style="margin-left:auto" onclick="draft.auto_security=!draft.auto_security;renderSettings()"></button>
      </div>
    </div>

    <p class="set-group-label" style="display:flex;justify-content:space-between"><span>${t('theme_color')}</span><span style="color:var(--accent);text-transform:none;letter-spacing:0">${colorName(s.theme_color || 'pink')}</span></p>
    <div class="set-card p-5"><div class="flex justify-between">
      ${THEME_COLORS.map(c => `<button class="color-dot ${s.theme_color === c.id ? 'on' : ''}" style="background:${c.color}" title="${c.label}" onclick="draft.theme_color='${c.id}';applyAppearance();renderSettings()"></button>`).join('')}
    </div></div>

    <p class="set-group-label" style="display:flex;justify-content:space-between"><span>${t('text_size')}</span><span style="color:var(--accent);text-transform:none;letter-spacing:0">${textSizeName(s.text_size || 'default')}</span></p>
    <div class="set-card p-2"><div class="grid grid-cols-4 gap-1">
      ${TEXT_SIZES.map((c, i) => `<button onclick="draft.text_size='${c.id}';applyAppearance();renderSettings()" class="rounded-full py-3 font-bold ${s.text_size === c.id ? 'text-white' : 'text-slate-400'}" style="${s.text_size === c.id ? 'background:var(--accent-soft);border:1px solid var(--accent)' : ''};font-size:${14 + i * 3}px">Aa</button>`).join('')}
    </div></div>

    <p class="set-group-label" style="display:flex;justify-content:space-between"><span>${t('ui_style')}</span><span style="color:var(--accent);text-transform:none;letter-spacing:0">${cornerName(s.corner_style || 'rounded')}</span></p>
    <div class="grid grid-cols-2 gap-3">
      ${CORNER_STYLES.map(c => {
        const r = c.id === 'rounded' ? '24px' : c.id === 'squircle' ? '20px' : c.id === 'sharp' ? '6px' : '32px';
        return `<button onclick="setCornerVal('${c.id}')" class="set-card p-4 text-center" style="${s.corner_style === c.id ? 'border-color:var(--accent)' : ''}">
          <span class="mx-auto block h-10 w-24" style="background:var(--accent);border-radius:${r}"></span>
          <span class="mt-3 block font-bold" style="color:${s.corner_style === c.id ? 'var(--accent)' : '#94a3b8'}">${c.label}</span>
        </button>`;
      }).join('')}
    </div>

    <p class="set-group-label">${t('glass_material')}</p>
    <div class="set-card p-5">
      <div class="h-20 rounded-2xl" style="background:linear-gradient(90deg,#0ea5e9,#a855f7,#ec4899);opacity:.85"></div>
      <div class="mt-4 flex justify-between"><b>${t('glass_blur')}</b><span>${s.glass_blur ?? 20}px</span></div>
      <input type="range" min="0" max="60" value="${s.glass_blur ?? 20}" class="set-range mt-2" style="--fill:${((s.glass_blur ?? 20) / 60 * 100).toFixed(0)}%" oninput="draft.glass_blur=+this.value;applyAppearance();this.style.setProperty('--fill',(this.value/60*100)+'%');this.parentElement.querySelector('span').textContent=this.value+'px'">
      <div class="mt-5 flex justify-between"><b>${t('surface_opacity')}</b><span>${s.surface_opacity ?? 85}%</span></div>
      <input type="range" min="10" max="100" value="${s.surface_opacity ?? 85}" class="set-range mt-2" style="--fill:${s.surface_opacity ?? 85}%" oninput="draft.surface_opacity=+this.value;applyAppearance();this.style.setProperty('--fill',this.value+'%')">
    </div>
    <div class="mt-6"><button onclick="saveSettings()" class="btn-ios w-full rounded-full py-3 text-sm font-bold text-white" style="background:var(--accent)">${t('save')}</button></div>
  </div>`;
}

function languagePage() {
  const langs = [
    { id: 'vi', name: 'Tiếng Việt', sub: 'Vietnamese' },
    { id: 'en', name: 'English', sub: 'English' },
  ];
  return subHeader(t('language')) + `
    <div class="set-card mt-5">
      ${langs.map(l => `<button class="set-row" onclick="setLangVal('${l.id}')">
        <span class="flag-icon">${FLAG_ICONS[l.id] || ''}</span>
        <span class="min-w-0 flex-1"><b>${l.name}</b><small>${l.sub}</small></span>
        ${draft.language === l.id ? `<span style="color:var(--accent)">${uiIcon('check', 'h-6 w-6')}</span>` : ''}
      </button>`).join('')}
    </div>
    <div class="mt-6"><button onclick="saveSettings()" class="btn-ios w-full rounded-full py-3 text-sm font-bold text-white" style="background:var(--accent)">${t('save')}</button></div>
  </div>`;
}

/* Trang About — theo ảnh mẫu, chỉ dùng thông tin thật của app này.
   Link GitHub dùng placeholder boystyle2010/ubuntu-update: bạn thay bằng repo thật
   sau khi push lên GitHub (xem README → "Đưa lên GitHub").
   Không có Docker Hub image (app chỉ push lên GHCR) nên không thêm hàng đó. */
const GH_REPO = 'https://github.com/boystyle2010/ubuntu-update';
function aboutLink(icon, tile, title, sub, href) {
  return `<a class="set-row" href="${href}" target="_blank" rel="noopener" style="text-decoration:none;color:inherit">
    <span class="set-tile ${tile}" style="width:44px;height:44px">${uiIcon(icon, 'h-5 w-5')}</span>
    <span class="min-w-0 flex-1"><b>${title}</b><small>${sub}</small></span>
    <span class="set-chev">${uiIcon('external', 'h-5 w-5')}</span>
  </a>`;
}
function aboutPage() {
  const appIcon = APP_ICONS['app'] || '';
  return subHeader(t('about')) + `
    <div class="set-card mt-5 p-6 text-center">
      <span class="mx-auto block h-24 w-24 overflow-hidden rounded-[28px] shadow-lg" style="border-radius:28px">${appIcon.replace('<svg ', '<svg style="width:100%;height:100%;display:block" ')}</span>
      <h3 class="mt-4 text-[22px] font-bold">Ubuntu Update</h3>
      <p class="mx-auto mt-2 max-w-sm text-[14px] leading-relaxed text-slate-400">${t('about_desc')}</p>
      <div class="mt-4 flex justify-center gap-2">
        <span class="rounded-full border border-pink-500/50 px-3.5 py-1.5 font-mono text-[13px] font-bold" style="color:var(--accent)">v1.0.0</span>
        <span class="rounded-full border border-emerald-500/50 px-3.5 py-1.5 font-mono text-[13px] font-bold text-emerald-400">Host Mode</span>
      </div>
      <p class="mt-4 font-mono text-[12px] leading-relaxed text-slate-500">ghcr.io/boystyle2010/ubuntu-update:latest<br>Go + Tailwind CSS 4 • PWA • amd64 + arm64</p>
    </div>

    <div class="set-card mt-4">
      ${aboutLink('code', 'purple', t('source_code'), 'github.com/boystyle2010/ubuntu-update', GH_REPO)}
      ${aboutLink('doc', 'amber', t('releases_changelog'), 'Releases • CHANGELOG.md', GH_REPO + '/releases')}
      ${aboutLink('cube', 'pink', t('ghcr_image') + ' (recommended)', 'ghcr.io/boystyle2010/ubuntu-update', 'https://ghcr.io/boystyle2010/ubuntu-update')}
      ${aboutLink('bug', 'pink', t('report_bug'), 'github.com/boystyle2010/ubuntu-update/issues', GH_REPO + '/issues')}
    </div>

    <div class="set-card mt-4 p-5">
      <b style="font-size:16px">${t('license_title')}</b>
      <p class="mt-2 text-[14px] leading-relaxed text-slate-400">Copyright © 2026 Ubuntu Update GUI.</p>
      <p class="mt-2 text-[14px] leading-relaxed text-slate-400">${t('license_text')}</p>
      <a href="${GH_REPO}/blob/main/LICENSE" target="_blank" rel="noopener" class="mt-3 inline-block font-bold" style="color:var(--accent);text-decoration:none">${t('read_license')}</a>
    </div>
  </div>`;
}

function generalPage() {
  const ex = draft.exclude || [];
  const held = current.held || [];
  return subHeader(t('general_row')) + `
    <div class="set-card mt-5 p-4 space-y-3">
      <p class="text-sm font-bold">${t('check_interval')}</p>
      <div class="grid grid-cols-6 gap-1 rounded-full bg-white/5 p-1">
        ${[0, 1, 2, 6, 12, 24].map(v => `<button onclick="draft.check_interval_hours=${v};renderSettings()" class="rounded-full py-2 text-[13px] font-bold ${draft.check_interval_hours === v ? 'text-white' : 'text-slate-400'}" style="${draft.check_interval_hours === v ? 'background:var(--accent)' : ''}">${v === 0 ? 'Off' : v + 'h'}</button>`).join('')}
      </div>
      ${[[t('auto_sec'), !!draft.auto_security, "draft.auto_security=!draft.auto_security;renderSettings()"],
          [t('confirm_before'), draft.confirm_before_upgrade !== false, "draft.confirm_before_upgrade=!draft.confirm_before_upgrade;renderSettings()"],
          [t('notify_reboot'), draft.notify_reboot !== false, "draft.notify_reboot=!draft.notify_reboot;renderSettings()"]].map(([label, on, fn]) => `
        <label class="flex items-center justify-between gap-3 rounded-2xl bg-white/5 px-4 py-3">
          <span class="text-sm font-bold">${label}</span>
          <button class="set-toggle pink ${on ? 'on' : ''}" onclick="${fn}"></button>
        </label>`).join('')}
    </div>
    <div class="set-card mt-4 p-4">
      <p class="text-sm font-bold">${t('excluded_title')}</p>
      <div class="mt-3 flex gap-2">
        <input id="excludeInput" type="text" placeholder="docker-ce" class="w-full rounded-full border border-slate-600 bg-white/5 px-4 py-2.5 text-sm outline-none">
        <button onclick="addExclude()" class="btn-ios shrink-0 rounded-full px-4 py-2.5 text-sm font-bold text-white" style="background:var(--accent)">${t('add')}</button>
      </div>
      <div class="mt-3 flex flex-wrap gap-2">${ex.length ? ex.map(n => `<span class="inline-flex items-center gap-1.5 rounded-full bg-white/10 px-3 py-1.5 text-[13px] font-bold">${esc(n)} <button onclick="removeExclude('${esc(n)}')">×</button></span>`).join('') : '<span class="text-[13px] text-slate-400">' + esc(t('none_excluded')) + '</span>'}</div>
      <p class="mt-4 text-sm font-bold">${t('held_title')}</p>
      <div class="mt-2 text-sm text-slate-300">${held.length ? held.map(n => `<div class="flex justify-between py-1"><span class="font-mono">${esc(n)}</span><button onclick="unholdPkg('${esc(n)}')" style="color:var(--accent)" class="font-bold">${t('unhold')}</button></div>`).join('') : esc(t('none_held'))}</div>
    </div>
    <div class="mt-4 flex flex-wrap gap-2">
      <button onclick="cleanUp()" class="btn-ios rounded-full bg-white/10 px-4 py-2.5 text-sm font-bold">${t('cleanup')}</button>
      <button onclick="simulate(); closeSettings();" class="btn-ios rounded-full bg-white/10 px-4 py-2.5 text-sm font-bold">${t('preview')} (dry-run)</button>
    </div>
    <div class="mt-6"><button onclick="saveSettings()" class="btn-ios w-full rounded-full py-3 text-sm font-bold text-white" style="background:var(--accent)">${t('save')}</button></div>
  </div>`;
}

function setThemeVal(t) { draft.theme = t; applyTheme(t); renderSettings(); }
function setCornerVal(c) { draft.corner_style = c; applyCorner(c); renderSettings(); }
function setIntervalVal(v) { draft.check_interval_hours = v; renderSettings(); }
function addExclude() {
  const inp = document.getElementById('excludeInput');
  if (!inp) return;
  const v = inp.value.trim();
  if (!v) return;
  if (!draft.exclude) draft.exclude = [];
  if (!draft.exclude.includes(v)) draft.exclude.push(v);
  renderSettings();
}
function removeExclude(n) { draft.exclude = (draft.exclude || []).filter(x => x !== n); renderSettings(); }
async function saveSettings() {
  const r = await fetch('/api/settings', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(draft) });
  if (r.ok) { current.settings = draft; applyTheme(draft.theme); applyAppearance(); closeSettings(); refresh(); }
  else alert(t('save_failed'));
}
