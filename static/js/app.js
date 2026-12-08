/* app.js — Logic chính, đồng bộ CSRF, i18n và iOS Toast */
let current = {
  packages: [], security_count: 0, checking: false, updating: false,
  message: '', last_check: null, host: '', mode: '', mode_code: 'host',
  auth_enabled: false, kernel: '', uptime: '', disk_free: '',
  reboot_required: false, held: [], history: [],
  settings: {
    check_interval_hours: 6, auto_security: false, confirm_before_upgrade: true,
    theme: 'system', exclude: [], notify_reboot: true, soft_mode: false,
    corner_style: 'rounded', language: 'vi', theme_color: 'blue',
    text_size: 'default', glass_blur: 24, surface_opacity: 72
  }
};
let filter = 'all';
let bottomTab = 'history';
let draft = JSON.parse(JSON.stringify(current.settings));
let toastTimer = null;

const gradients = ['#0284c7', '#7c3aed', '#059669', '#d97706', '#e11d48', '#4f46e5'];
function gradFor(name) {
  let h = 0;
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return gradients[h % gradients.length];
}
function esc(s) {
  return String(s ?? '').replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
}

function getCookie(name) {
  const m = document.cookie.match(new RegExp('(?:^|; )' + name + '=([^;]*)'));
  return m ? decodeURIComponent(m[1]) : '';
}

async function apiFetch(url, options = {}) {
  const method = (options.method || 'GET').toUpperCase();
  const headers = Object.assign({}, options.headers || {});
  if (method !== 'GET' && method !== 'HEAD') {
    const csrf = getCookie('uu_csrf');
    if (csrf) headers['X-CSRF-Token'] = csrf;
  }
  const r = await fetch(url, Object.assign({}, options, { headers }));
  if (r.status === 401) {
    window.location.replace('/login');
    throw new Error('Unauthorized');
  }
  return r;
}

function showToast(msg) {
  const el = document.getElementById('iosToast');
  if (!el) return;
  el.textContent = msg;
  el.classList.add('show');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.remove('show'), 2600);
}

function isSettingsOpen() {
  const o = document.getElementById('settingsOverlay');
  return o && !o.classList.contains('hidden');
}

function applyTheme(theme) {
  const tVal = theme || 'system';
  localStorage.setItem('uu_theme', tVal);
  const dark = tVal === 'dark' || (tVal === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.classList.toggle('dark', dark);
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) meta.setAttribute('content', dark ? '#090e1a' : '#eef2f7');
}

function applySoft(on) {
  document.body.classList.toggle('soft', !!on);
}

function applyCorner(style) {
  const valid = ['rounded', 'sharp', 'squircle', 'pill'];
  const s = valid.includes(style) ? style : 'rounded';
  document.body.classList.remove('radius-rounded', 'radius-sharp', 'radius-squircle', 'radius-pill');
  document.body.classList.add('radius-' + s);
}

async function refresh() {
  try {
    const r = await apiFetch('/api/status');
    const s = await r.json();
    current = s;
    if (!current.settings) current.settings = {};
    // QUAN TRỌNG: Không ghi đè draft khi người dùng đang mở bảng Cài đặt!
    if (!isSettingsOpen()) {
      draft = JSON.parse(JSON.stringify(current.settings));
      applyTheme(current.settings.theme || 'system');
      applySoft(!!current.settings.soft_mode);
      applyLanguage(current.settings.language || 'vi');
      applyAppearance(current.settings);
    }
    render();
  } catch (e) {
    // 401 đã tự redirect
  }
}

async function manualRefresh() {
  const icon = document.getElementById('refreshIcon');
  if (icon) {
    icon.style.transform = 'rotate(360deg)';
    setTimeout(() => { icon.style.transform = ''; }, 520);
  }
  await refresh();
}

function formatHistoryAction(e) {
  if (e.action_code === 'upgrade_all') return t('hist_upgrade_all');
  if (e.action_code === 'upgrade_one') return tf('hist_upgrade_one', { pkg: e.target || '' });
  if (e.action_code === 'auto_security') return t('hist_auto_security');
  return e.action || '';
}

function formatHistoryResult(e) {
  if (e.result_code === 'ok') return t('hist_ok');
  if (e.result_code === 'failed') return t('hist_failed');
  return e.result || '';
}

function render() {
  const s = current;
  document.getElementById('count').textContent = (s.packages || []).length;
  document.getElementById('secCount').textContent = s.security_count ?? (s.packages || []).filter(p => p.security).length;

  const hostParts = (s.host || '—').split(/\s+[—–-]\s+/); // <-- SỬA (bắt mọi loại dấu gạch ngang)
  const hnEl = document.getElementById('hostName');
  const hoEl = document.getElementById('hostOS');
  if (hnEl) hnEl.textContent = hostParts[0] || '—';
  if (hoEl) hoEl.textContent = hostParts.slice(1).join(' — ') || 'Ubuntu Server';

  const modeText = s.mode_code === 'host' ? t('mode_host') : (s.mode_code === 'container' ? t('mode_container') : (s.mode || ''));
  document.getElementById('modeInfo').textContent = modeText;
  document.getElementById('navSubtitle').textContent = s.mode_code === 'host' ? 'Host Mode' : 'Container Mode';
  document.getElementById('modeBadge').textContent = s.mode_code === 'host' ? 'HOST' : 'CONTAINER';

  document.getElementById('kernel').textContent = s.kernel || '—';
  document.getElementById('uptime').textContent = s.uptime || '—';
  document.getElementById('disk').textContent = s.disk_free ? `${s.disk_free} ${t('disk_free_suffix')}` : '—';
  document.getElementById('lastCheck').textContent = s.last_check || t('never');

  let stateText = t('ready');
  if (s.updating) {
    const pkgLabel = s.updating_pkg === 'all' ? t('updating_all') : (s.updating_pkg === 'security' ? t('updating_sec') : s.updating_pkg);
    stateText = t('updating_pkg') + pkgLabel;
  } else if (s.checking) {
    stateText = t('checking');
  }
  document.getElementById('state').textContent = stateText;

  const uDot = document.getElementById('appUpdateDot');
  if (uDot) uDot.classList.toggle('hidden', !s.app_update_avail);
  
  const pkgCount = (s.packages || []).length;
  document.getElementById('statusPill').textContent = pkgCount ? `${pkgCount} ${t('updates_n')}` : t('uptodate');
  document.getElementById('dot').className = 'h-2 w-2 rounded-full ' + (pkgCount ? 'bg-amber-500' : 'bg-emerald-500');

  document.getElementById('message').textContent = s.message_code
    ? tf('msg_' + s.message_code, { n: s.message_n, sec: s.message_sec })
    : (s.message || t('msg_initial'));

  const showReboot = !!(s.reboot_required && s.settings && s.settings.notify_reboot !== false);
  document.getElementById('rebootBanner').classList.toggle('hidden', !showReboot);

  const bc = document.getElementById('btnCheck');
  const ba = document.getElementById('btnAll');
  bc.disabled = s.checking || s.updating;
  ba.disabled = s.updating || s.checking || !pkgCount;
  bc.textContent = s.checking ? t('checking') : t('check_updates');
  ba.textContent = s.updating ? t('updating') : t('update_all');

  document.getElementById('log').textContent = (s.log || []).slice(-60).join('\n') || '—';

  const h = document.getElementById('history');
  if (!s.history || !s.history.length) {
    h.innerHTML = `<p class="py-4 text-center opacity-55">${esc(t('no_history'))}</p>`;
  } else {
    h.innerHTML = s.history.slice(0, 10).map(e => {
      const ok = e.result_code ? e.result_code === 'ok' : (e.result === 'Xong');
      const badgeCls = ok ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400' : 'bg-rose-500/15 text-rose-600 dark:text-rose-400';
      const pkgsStr = (e.packages || []).slice(0, 4).join(', ') + ((e.packages || []).length > 4 ? '…' : '');
      return `<div class="flex items-center justify-between gap-3 rounded-2xl px-3.5 py-2.5" style="background:var(--surface-subtle)">
        <div class="min-w-0">
          <div class="flex items-center gap-2">
            <b class="truncate">${esc(formatHistoryAction(e))}</b>
            <span class="rounded-full px-2 py-0.5 text-[11px] font-bold ${badgeCls}">${esc(formatHistoryResult(e))}</span>
          </div>
          ${pkgsStr ? `<p class="mt-0.5 truncate font-mono text-[11.5px] opacity-60">${esc(pkgsStr)}</p>` : ''}
        </div>
        <span class="shrink-0 font-mono text-[11.5px] opacity-55">${esc(e.time)}</span>
      </div>`;
    }).join('');
  }

  renderList();
}

function setFilter(f) {
  filter = f;
  document.querySelectorAll('.filter-btn').forEach(b => {
    b.classList.toggle('active', b.dataset.filter === f);
  });
  renderList();
}

function setBottomTab(tab) {
  bottomTab = tab;
  document.getElementById('tabHistory').classList.toggle('active', tab === 'history');
  document.getElementById('tabLog').classList.toggle('active', tab === 'log');
  document.getElementById('panelHistory').classList.toggle('hidden', tab !== 'history');
  document.getElementById('panelLog').classList.toggle('hidden', tab !== 'log');
}

function renderList() {
  const q = (document.getElementById('q').value || '').toLowerCase().trim();
  const allPkgs = current.packages || [];
  let pkgs = allPkgs.filter(p => !q || p.name.toLowerCase().includes(q));
  if (filter === 'security') pkgs = pkgs.filter(p => p.security);
  if (filter === 'other') pkgs = pkgs.filter(p => !p.security);

  const secN = allPkgs.filter(p => p.security).length;
  document.getElementById('listTitle').textContent =
    `${t('list_updates')} — ${allPkgs.length} ${t('packages')} • ${secN} ${t('security_badge')}${current.excluded_count ? ` • ${current.excluded_count} ${t('excluded')}` : ''}`;

  const setCount = (id, n) => {
    const el = document.getElementById(id);
    if (el) el.textContent = n ? `(${n})` : '';
  };
  setCount('countAll', allPkgs.length);
  setCount('countSec', secN);
  setCount('countOther', allPkgs.length - secN);

  const list = document.getElementById('list');
  if (!pkgs.length) {
    list.innerHTML = `<div class="px-5 py-12 text-center">
      <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-emerald-500/15 text-xl text-emerald-500">✓</div>
      <div class="mt-3 text-[15px] font-bold">${esc(t('no_match'))}</div>
      <div class="mt-1 text-[13px] opacity-60">${esc(t('no_match_hint'))}</div>
    </div>`;
    return;
  }

  list.innerHTML = pkgs.map((p, i) => {
    const svg = appIconSvg(p.name);
    const iconHtml = svg
      ? `<span class="block h-11 w-11 shrink-0 overflow-hidden rounded-[13px] shadow-sm">${svg.replace('<svg ', '<svg style="width:100%;height:100%;display:block" ')}</span>`
      : `<div class="flex h-11 w-11 shrink-0 items-center justify-center rounded-[13px] text-[17px] font-bold text-white shadow-sm" style="background:${gradFor(p.name)}">${esc(p.name[0].toUpperCase())}</div>`;

    return `<div class="px-4 py-3.5 ${i ? 'border-t' : ''}" style="${i ? 'border-color:var(--divider)' : ''}">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          ${iconHtml}
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <span class="truncate text-[15px] font-bold">${esc(p.name)}</span>
              ${p.security ? `<span class="shrink-0 rounded-full bg-rose-500/15 px-2 py-0.5 text-[10.5px] font-bold text-rose-500">${esc(t('security_badge'))}</span>` : ''}
            </div>
            <div class="mt-1.5 flex items-center gap-1.5 overflow-x-auto font-mono text-[11.5px] whitespace-nowrap">
              <span class="opacity-60">${esc(p.current)}</span>
              <span class="opacity-40">→</span>
              <span class="ver-new">${esc(p.new)}</span>
            </div>
          </div>
        </div>
        <div class="grid grid-cols-2 gap-2.5 sm:flex sm:shrink-0 sm:items-center">
          <button onclick="holdPkg('${esc(p.name)}')" class="btn-ios pill-radius flex h-9 items-center justify-center px-4 text-xs font-semibold opacity-85 hover:opacity-100 sm:min-w-[82px]" style="background:var(--surface-subtle);border:1px solid var(--divider)">${esc(t('hold'))}</button>
          <button onclick="upgradeOne('${esc(p.name)}')" class="btn-ios btn-accent pill-radius flex h-9 items-center justify-center px-4 text-xs font-semibold text-white sm:min-w-[88px]">${esc(t('update'))}</button>
        </div>
      </div>
    </div>`;
  }).join('');
}

async function check() {
  showToast(t('toast_checking'));
  await apiFetch('/api/check', { method: 'POST' });
  refresh();
}

async function simulate() {
  const box = document.getElementById('simulateBox');
  box.classList.remove('hidden');
  document.getElementById('simulateOut').textContent = t('simulating');
  const r = await apiFetch('/api/simulate', { method: 'POST' });
  const d = await r.json();
  document.getElementById('simulateOut').textContent = d.output || t('no_preview');
}

async function upgradeAll() {
  if (current.settings.confirm_before_upgrade && !confirm(tf('confirm_all', { n: current.packages.length }))) return;
  showToast(t('toast_updating'));
  await apiFetch('/api/upgrade-all', { method: 'POST' });
  refresh();
}

async function upgradeOne(pkg) {
  if (current.settings.confirm_before_upgrade && !confirm(tf('confirm_one', { pkg }))) return;
  showToast(t('toast_updating'));
  await apiFetch('/api/upgrade/' + encodeURIComponent(pkg), { method: 'POST' });
  refresh();
}

async function holdPkg(pkg) {
  if (!confirm(tf('confirm_hold', { pkg }))) return;
  await apiFetch('/api/hold/' + encodeURIComponent(pkg), { method: 'POST' });
  showToast(tf('toast_held', { pkg }));
  refresh();
}

async function unholdPkg(pkg) {
  await apiFetch('/api/unhold/' + encodeURIComponent(pkg), { method: 'POST' });
  showToast(tf('toast_unheld', { pkg }));
  refresh();
}

async function cleanUp() {
  if (!confirm(t('confirm_clean'))) return;
  showToast(t('toast_cleaning'));
  await apiFetch('/api/clean', { method: 'POST' });
  refresh();
}

async function rebootHost() {
  if (!confirm(t('confirm_reboot'))) return;
  await apiFetch('/api/reboot', { method: 'POST' });
  showToast(t('reboot_wait'));
}

async function logout() {
  if (!confirm(t('confirm_logout'))) return;
  await apiFetch('/api/logout', { method: 'POST' });
  window.location.replace('/login');
}

document.addEventListener('keydown', e => {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    document.getElementById('q').focus();
  }
  if (e.key === 'Escape') closeSettings();
});

refresh();
setInterval(refresh, 3000);
