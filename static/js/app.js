/* app.js — dashboard: status polling, package list, actions (all risky actions
   go through uiConfirm with a "This will…" list). */
let current = {
  packages: [], security_count: 0, checking: false, updating: false,
  message: '', last_check: null, host: '', mode: '', mode_code: 'host',
  auth_enabled: true, kernel: '', uptime: '', disk_free: '',
  reboot_required: false, held: [], history: [],
  settings: {
    check_interval_hours: 6, auto_security: false, confirm_before_upgrade: true, include_phased: false,
    theme: 'system', exclude: [], notify_reboot: true,
    corner_style: 'rounded', language: 'vi', theme_color: '#38bdf8',
    text_size: 'default', glass_blur: 40, surface_opacity: 10, wallpaper: 'aurora'
  }
};
let filter = 'updates';

// Packages "Update all" installs: not held, and not held back by Ubuntu's
// phased rollout unless Settings → Behaviour → "Include phased updates" is on
// (the same list the server builds in upgradeNames).
function bulkPkgs() {
  const heldSet = new Set(current.held || []);
  const withPhased = !!(current.settings && current.settings.include_phased);
  return (current.packages || []).filter(p => !heldSet.has(p.name) && (withPhased || !p.phased));
}
function restartsDocker(name) {
  return /^(docker(-ce|-ce-cli|-ce-rootless-extras|-buildx-plugin|-compose-plugin|-model-plugin)?|docker\.io|containerd(\.io)?)$/.test(name || '');
}
function dockerWill(pkgs) {
  const names = (pkgs || []).map(p => p.name || p).filter(restartsDocker);
  return names.length ? [tf('will_docker_restart', { pkgs: names.join(', ') })] : [];
}
function hostSkipBadge(p) {
  if (!p.host_skip) return '';
  return `<button type="button" class="warn-mark" aria-label="${esc(t('host_skip'))}" onclick="event.stopPropagation(); hostSkipInfo('${esc(p.name)}')">${WARN_TRI}</button>`;
}
function hostSkipInfo(name) {
  const a = current.host_auto || {};
  const lines = [].concat(a.origins || [], a.patterns || []);
  const origins = lines.map(o => `<span class="wb-o">${esc(o)}</span>`).join('');
  uiSheet(`<div class="flex items-center gap-3">
      <span class="warn-mark lg">${WARN_TRI}</span>
      <div class="min-w-0 flex-1">
        <p class="text-[.95rem] font-bold leading-snug">${esc(t('host_skip'))}</p>
        <p class="muted mt-0.5 truncate font-mono text-[.75rem]">${esc(name)}</p>
      </div>
    </div>
    <div class="warn-box">
      <div class="wb-p">${esc(tf('host_skip_body', { pkg: name }))}</div>
      ${origins ? `<div class="wb-p"><span class="wb-k">${esc(t('host_skip_allows'))}</span>${origins}</div>` : ''}
      ${restartsDocker(name) ? `<div class="wb-p" style="color:#d97706;font-weight:600">${esc(t('host_skip_docker'))}</div>` : ''}
    </div>
    <button data-close class="btn glass-ctl mt-3 h-12 w-full gap-2 text-[.86rem]">${LP_CLOSE}<span>${esc(t('close'))}</span></button>`, 'hostcard');
}
function rebootWait(since, now) {
  if (!since) return '';
  const sec = Math.max(0, (now || Math.floor(Date.now() / 1000)) - since);
  const h = Math.floor(sec / 3600);
  if (h < 1) return t('reboot_wait_soon');
  if (h < 48) return tf('reboot_wait_h', { n: h });
  return tf('reboot_wait_d', { n: Math.floor(h / 24) });
}
function phasedBadge(p) {
  return p.phased ? `<span class="badge b-warn" title="${esc(t('phased_hint'))}">${esc(t('phased_badge'))}</span>` : '';
}
let draft = JSON.parse(JSON.stringify(current.settings));
let loadedOnce = false;

const gradients = ['#0284c7', '#7c3aed', '#059669', '#d97706', '#e11d48', '#4f46e5'];
function gradFor(name) {
  let h = 0;
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return gradients[h % gradients.length];
}

function isSettingsOpen() {
  const o = document.getElementById('settingsOverlay');
  return !!(o && o.classList.contains('open'));
}

function applyLook(s) { if (window.UU_LOOK) window.UU_LOOK(s || {}); }
window.UU_CURRENT_LOOK = () => (isSettingsOpen() ? draft : current.settings);

async function refresh() {
  try {
    const r = await apiFetch('/api/status');
    if (!r.ok) return;
    const s = await r.json();
    current = s;
    if (!current.settings) current.settings = {};
    // Never overwrite the draft while Settings is open.
    if (!isSettingsOpen()) {
      draft = JSON.parse(JSON.stringify(current.settings));
      applyLook(current.settings);
      applyLanguage(current.settings.language || 'vi');
    } else if (typeof settingsPage !== 'undefined' && settingsPage === 'about') {
      renderSettings();
    }
    loadedOnce = true;
    render();
    onProgressStatus(current);
    if (current.progress && current.progress.active) installed.list && (installed.stale = true);
  } catch (e) { /* 401 redirects */ }
}

async function manualRefresh() {
  const icon = document.getElementById('refreshIcon');
  if (icon) { icon.style.transform = 'rotate(360deg)'; setTimeout(() => { icon.style.transform = ''; }, 520); }
  await refresh();
}

function formatHistoryAction(e) {
  if (e.action_code === 'upgrade_all') return t('hist_upgrade_all');
  if (e.action_code === 'upgrade_one') return tf('hist_upgrade_one', { pkg: e.target || '' });
  if (e.action_code === 'auto_security') return t('hist_auto_security');
  if (e.action_code === 'auto_update') return t('hist_auto_update');
  if (e.action_code === 'auto_reboot') return t('hist_auto_reboot');
  if (e.action_code === 'reboot') return t('hist_reboot');
  if (e.action_code === 'dpkg_repair') return t('hist_dpkg_repair');
  if (e.action_code === 'cleanup') return tf('hist_cleanup', { size: e.target || '' });
  if (e.action_code === 'snap_refresh') return e.target && e.target !== 'all snaps' ? tf('hist_snap_one', { name: e.target }) : t('hist_snap_refresh');
  if (e.action_code === 'restart_services') return tf('hist_restart_services', { n: e.target || '' });
  if (e.action_code === 'livepatch_refresh') return t('hist_lp_refresh');
  if (e.action_code === 'livepatch_enable') return t('hist_lp_enable');
  return e.action || '';
}
function formatHistoryResult(e) {
  if (e.result_code === 'ok') return t('hist_ok');
  if (e.result_code === 'failed') return t('hist_failed');
  return e.result || '';
}
function historyIcon(e) {
  const map = { upgrade_all: ['update', 't-green'], upgrade_one: ['update', 't-blue'], auto_security: ['shield', 't-indigo'], auto_update: ['update', 't-indigo'], cleanup: ['trash', 't-amber'], reboot: ['power', 't-red'], auto_reboot: ['power', 't-red'], dpkg_repair: ['warn', 't-amber'], snap_refresh: ['update', 't-purple'], restart_services: ['power', 't-amber'], livepatch_refresh: ['shield', 't-indigo'], livepatch_enable: ['shield', 't-indigo'] };
  const [ic, cls] = map[e.action_code] || ['info', 't-gray'];
  const svg = ic === 'shield' ? uiIcon('shield', '') : (DLG_ICONS[ic] || DLG_ICONS.info);
  return `<span class="app-tile ${cls}">${svg}</span>`;
}

function render() {
  const s = current;
  const pkgs = s.packages || [];
  document.getElementById('count').textContent = pkgs.length;
  document.getElementById('secCount').textContent = s.security_count ?? pkgs.filter(p => p.security).length;

  const hostParts = (s.host || '—').split(/\s+[—–-]\s+/);
  document.getElementById('hostName').textContent = hostParts[0] || '—';
  document.getElementById('hostOS').textContent = hostParts.slice(1).join(' — ') || 'Ubuntu Server';

  const host = s.mode_code === 'host';
  document.getElementById('modeInfo').textContent = host ? t('mode_host') : t('mode_container');
  document.getElementById('modeBadgeText').textContent = host ? 'HOST' : 'CONTAINER';
  document.getElementById('modeBadge').className = 'badge ' + (host ? 'b-ok' : 'b-warn');

  // Host tiles: a short value on one line + a small second line, never wrapped
  const setTile = (id, main, sub, title) => {
    const el = document.getElementById(id);
    el.textContent = main || '—';
    el.title = title || '';
    document.getElementById(id + 'Sub').textContent = sub || '\u00a0';
  };
  const km = (s.kernel || '').match(/^(\d+\.\d+(?:\.\d+)?(?:-\d+)?)[-.+_]?(.*)$/);
  setTile('kernel', km ? km[1] : s.kernel, km ? km[2] : '', s.kernel);
  const up = shortUptime(s.uptime).split(' · ');
  setTile('uptime', up[0], up.slice(1).join(' '), s.uptime);
  setTile('disk', s.disk_free, s.disk_free ? t('disk_free_suffix') : '', '');
  document.getElementById('lastCheck').textContent = (s.last_check_unix || s.last_check) ? (formatWhen(s.last_check_unix, s.last_check) || t('never')) : t('never');

  let stateText = t('ready');
  if (s.updating) {
    const pkgLabel = s.updating_pkg === 'all' ? t('updating_all') : (s.updating_pkg === 'security' ? t('updating_sec') : s.updating_pkg);
    stateText = t('updating_pkg') + pkgLabel;
  } else if (s.checking) stateText = t('checking');
  document.getElementById('state').textContent = (s.checking || s.updating) ? '· ' + stateText : '';
  document.getElementById('heldCount').textContent = (s.held || []).length;
  const si = document.getElementById('stateIcon');
  const busyNow = s.checking || s.updating;
  const failed = /failed/.test(s.message_code || '');
  si.style.background = busyNow ? 'var(--accent-soft)' : failed ? 'rgba(251,113,133,.16)' : pkgs.length ? 'rgba(251,191,36,.18)' : 'rgba(52,211,153,.16)';
  si.style.color = busyNow ? 'var(--accent-ink)' : failed ? '#f43f5e' : pkgs.length ? '#f59e0b' : '#10b981';
  setHtml(si, busyNow ? spinner().replace('h-4 w-4', 'h-3.5 w-3.5') : uiIcon(failed ? 'close' : pkgs.length ? 'info' : 'check', 'h-3.5 w-3.5'));

  document.getElementById('appUpdateDot').classList.toggle('hidden', !s.app_update_avail);
  document.getElementById('navSubtitle').textContent = loadedOnce
    ? (pkgs.length ? `${pkgs.length} ${t('updates_n')}` : s.message_code === 'check_failed' ? t('check_pop_failed') : t('uptodate'))
    : t('loading');
  document.getElementById('dot').className = 'h-1.5 w-1.5 shrink-0 rounded-full ' + (s.checking || s.updating ? 'bg-sky-400 animate-pulse' : pkgs.length ? 'bg-amber-400' : failed ? 'bg-rose-400' : 'bg-emerald-400');

  document.getElementById('message').textContent = s.message_code
    ? tf('msg_' + s.message_code, { n: s.message_n, sec: s.message_sec })
    : (s.message || t('msg_initial'));

  const showReboot = !!(s.reboot_required && s.settings && s.settings.notify_reboot !== false);
  document.getElementById('rebootBanner').classList.toggle('hidden', !showReboot);
  const rd = document.getElementById('rebootDesc');
  if (rd) {
    let text = (s.reboot_pkgs && s.reboot_pkgs.length) ? tf('reboot_desc_pkgs', { pkgs: s.reboot_pkgs.slice(0, 3).join(', ') + (s.reboot_pkgs.length > 3 ? '…' : '') }) : t('reboot_desc');
    const wait = rebootWait(s.reboot_since, s.now);
    if (wait) text += ' ' + wait;
    rd.textContent = text;
  }

  const svcB = document.getElementById('servicesBanner');
  if (svcB) {
    const units = s.services || [];
    svcB.classList.toggle('hidden', !units.length);
    const sd = document.getElementById('servicesDesc');
    if (sd && units.length) sd.textContent = tf('svc_banner_desc', { n: units.length, list: units.slice(0, 3).join(', ') + (units.length > 3 ? '…' : '') });
  }
  const snapB = document.getElementById('snapsBanner');
  if (snapB) {
    const snaps = s.snaps || [];
    snapB.classList.toggle('hidden', !snaps.length);
    const sd = document.getElementById('snapsDesc');
    if (sd && snaps.length) sd.textContent = tf('snaps_banner_desc', { n: snaps.length, list: snaps.slice(0, 3).map(x => x.name).join(', ') + (snaps.length > 3 ? '…' : '') });
  }

  const pw = document.getElementById('pwBanner');
  const noAuth = loadedOnce && s.auth_enabled === false;
  const weak = !!s.default_password;
  pw.classList.toggle('hidden', !(noAuth || weak));
  if (noAuth || weak) {
    document.getElementById('pwBannerTitle').textContent = noAuth ? t('pw_none_title') : t('pw_default_title');
    document.getElementById('pwBannerText').textContent = noAuth ? t('pw_none_text') : t('pw_default_text');
    pw.querySelector('button').classList.toggle('hidden', noAuth); // nothing to change in the app
  }

  const bc = document.getElementById('btnCheck');
  const ba = document.getElementById('btnAll');
  bc.disabled = s.checking || s.updating;
  // While an update runs the button opens the progress panel (no second run).
  ba.disabled = !s.updating && (s.checking || !bulkPkgs().length);
  setHtml(bc, s.checking ? `${spinner()}<span>${esc(t('checking'))}</span>` : `<span>${esc(t('check_updates'))}</span>`);
  setHtml(ba, s.updating ? `${spinner()}<span class="truncate">${esc(t('updating_see_progress'))}</span>` : `<span>${esc(t('update_all'))}</span>`);

  // New Ubuntu release (only a notice + guide, never run from here) and /boot space.
  const rel = document.getElementById('releaseBanner');
  if (rel) {
    rel.classList.toggle('hidden', !s.release_upgrade);
    const rt = document.getElementById('releaseTitle');
    if (rt && s.release_upgrade) rt.textContent = tf('release_title', { name: s.release_upgrade });
  }
  const dpkgB = document.getElementById('dpkgBanner');
  if (dpkgB) dpkgB.classList.toggle('hidden', !(s.dpkg_broken && !s.updating));
  const boot = s.boot || {};
  const bootBanner = document.getElementById('bootBanner');
  if (bootBanner) {
    const full = boot.boot_own && boot.boot_percent >= 85;
    bootBanner.classList.toggle('hidden', !full);
    if (full) document.getElementById('bootText').textContent = tf('boot_full_text', { pct: Math.round(boot.boot_percent), n: (boot.kernels || []).length });
  }

  document.getElementById('log').textContent = (s.log || []).slice(-80).join('\n') || '—';

  const h = document.getElementById('history');
  if (!s.history || !s.history.length) {
    setHtml(h, `<p class="muted py-6 text-center text-[.84rem]">${esc(t('no_history'))}</p>`);
  } else {
    setHtml(h, s.history.slice(0, 12).map(e => {
      const ok = e.result_code ? e.result_code === 'ok' : (e.result === 'Xong');
      const pkgsStr = (e.packages || []).slice(0, 4).join(', ') + ((e.packages || []).length > 4 ? '…' : '');
      return `<div class="tile flex items-center gap-3 px-3 py-2.5">
        ${historyIcon(e)}
        <div class="min-w-0 flex-1">
          <div class="flex items-center gap-2"><b class="truncate text-[.88rem]">${esc(formatHistoryAction(e))}</b>
            <span class="badge ${ok ? 'b-ok' : 'b-bad'}">${esc(formatHistoryResult(e))}</span></div>
          ${pkgsStr ? `<p class="muted mt-0.5 truncate font-mono text-[.7rem]">${esc(pkgsStr)}</p>` : ''}
        </div>
        <span class="faint shrink-0 font-mono text-[.68rem]">${esc(formatStamp(e.time))}</span>
      </div>`;
    }).join(''));
  }
  renderList();
}

function shortUptime(u) {
  if (!u) return '—';
  const vi = currentLang() === 'vi';
  const units = { year: 'năm', month: 'tháng', week: 'tuần', day: 'ngày', hour: 'giờ', minute: 'phút' };
  const parts = [];
  for (const m of u.matchAll(/(\d+)\s+(year|month|week|day|hour|minute)s?/g)) parts.push(m[1] + ' ' + (vi ? units[m[2]] : m[2] + (m[1] === '1' ? '' : 's')));
  return parts.slice(0, 2).join(' · ') || u.replace(/^up\s+/, '');
}

function spinner() {
  return '<svg class="spin h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round"><path d="M21 12a9 9 0 1 1-6.2-8.56"/></svg>';
}

function setFilter(f) {
  filter = f;
  installed.shown = 150;
  if (f === 'installed' && (!installed.list || installed.stale)) { installed.stale = false; loadInstalled(!!installed.list); }
  document.querySelectorAll('.filter-btn').forEach(b => b.classList.toggle('active', b.dataset.filter === f));
  renderList();
}

function setBottomTab(tab) {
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

  const secN = allPkgs.filter(p => p.security).length;
  const setCount = (id, n) => { const el = document.getElementById(id); if (el) el.textContent = n ? n : ''; };
  setCount('countAll', allPkgs.length);
  setCount('countSec', secN);
  setCount('countInstalled', installed.list ? installed.list.length : '');
  document.querySelectorAll('.filter-btn').forEach(b => b.classList.toggle('active', b.dataset.filter === filter));

  if (filter === 'installed') {
    document.getElementById('listTitle').innerHTML = `<span>${esc(t('list_installed'))}</span><span class="val">${installed.list ? `${installed.list.length} ${esc(t('packages'))} · ${esc(fmtKiB(installed.total_kib))}` : ''}</span>`;
    renderInstalledList(q);
    return;
  }
  document.getElementById('listTitle').innerHTML =
    `<span>${esc(t('list_updates'))}</span><span class="val">${allPkgs.length} ${esc(t('packages'))}${current.excluded_count ? ` · ${current.excluded_count} ${esc(t('excluded'))}` : ''}</span>`;

  const list = document.getElementById('list');
  if (!pkgs.length) {
    const none = !allPkgs.length;
    setHtml(list, `<div class="px-5 py-11 text-center">
      <div class="dlg-icon !mb-0 ${none ? 'bg-emerald-500/15 text-emerald-500' : 'bg-slate-500/15 muted'}">${uiIcon(none ? 'check' : 'info', 'h-6 w-6')}</div>
      <div class="mt-3 text-[.95rem] font-bold">${esc(none ? t('all_uptodate') : t('no_match'))}</div>
      <div class="muted mt-1 text-[.8rem]">${esc(none ? t('all_uptodate_hint') : t('no_match_hint'))}</div>
    </div>`);
    return;
  }

  setHtml(list, `<div class="divide">` + pkgs.map(p => {
    const svg = appIconSvg(p.name);
    const iconHtml = svg
      ? `<span class="r-icon block h-11 w-11 shrink-0 overflow-hidden shadow-sm">${svg.replace('<svg ', '<svg style="width:100%;height:100%;display:block" ')}</span>`
      : `<div class="r-icon flex h-11 w-11 shrink-0 items-center justify-center text-[1.05rem] font-bold text-white shadow-sm" style="background:${gradFor(p.name)}">${esc(p.name[0].toUpperCase())}</div>`;
    const busy = current.updating;
    return `<div class="px-4 py-3.5">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex min-w-0 flex-1 cursor-pointer items-center gap-3" onclick="if (!event.target.closest('.warn-mark')) openPkgInfo('${esc(p.name)}')" data-upd-pkg="${esc(p.name)}">
          ${iconHtml}
          <span class="block min-w-0 flex-1">
            <span class="flex min-w-0 items-center gap-1.5"><span class="truncate text-[.94rem] font-bold">${esc(p.name)}</span>
              ${p.security ? `<span class="badge b-bad">${esc(t('security_badge'))}</span>` : ''}${phasedBadge(p)}${hostSkipBadge(p)}</span>
            <span class="mt-1.5 flex items-center gap-1.5 overflow-hidden whitespace-nowrap font-mono text-[.7rem]">
              <span class="muted truncate">${esc(p.current)}</span><span class="faint">→</span><span class="ver-new truncate">${esc(p.new)}</span>
            </span>
          </span>
          <span class="chev shrink-0">${uiIcon('chevron', 'h-5 w-5')}</span>
        </div>
        <div class="grid grid-cols-2 gap-2 sm:flex sm:shrink-0">
          <button ${busy ? 'disabled' : ''} onclick="holdPkg('${esc(p.name)}')" class="btn btn-soft h-9 px-4 text-[.76rem] sm:min-w-[84px]">${esc(t('hold'))}</button>
          <button ${busy ? 'disabled' : ''} onclick="upgradeOne('${esc(p.name)}')" class="btn btn-accent h-9 px-4 text-[.76rem] sm:min-w-[92px]">${esc(t('update'))}</button>
        </div>
      </div>
    </div>`;
  }).join('') + `</div>`);
}

/* ---------- Actions ---------- */
async function check() {
  if (current.updating) { openProgress(); return; }
  if (checkPopup) return;
  const before = current.last_check_unix || 0;
  checkPopup = uiSheet(checkPopupBody(true), 'hostcard');
  const sheet = checkPopup;
  const obs = new MutationObserver(() => {
    if (!sheet.el.isConnected) { if (checkPopup === sheet) checkPopup = null; obs.disconnect(); }
  });
  obs.observe(document.body, { childList: true });
  let r;
  try { r = await apiFetch('/api/check', { method: 'POST' }); }
  catch (e) { sheet.close(); return; }
  if (!r.ok) { sheet.close(); return; }
  const deadline = Date.now() + 11 * 60 * 1000;
  let saw = false;
  while (checkPopup === sheet && Date.now() < deadline) {
    await refresh();
    if (current.updating) { sheet.close(); openProgress(); return; }
    if (current.checking || current.message_code === 'checking_host') saw = true;
    const done = (saw && !current.checking) || (!current.checking && (current.last_check_unix || 0) > before);
    paintCheck(sheet, !done);
    if (done) break;
    await new Promise(res => setTimeout(res, 700));
  }
  if (checkPopup === sheet) paintCheck(sheet, false);
}

function paintCheck(sheet, loading) {
  const dlg = sheet.el && sheet.el.querySelector('.dlg');
  if (!dlg) return;
  const html = checkPopupBody(loading);
  setHtml(dlg, html);
}

function checkPopupBody(loading) {
  const s = current || {};
  const n = (s.packages || []).length;
  const sec = s.security_count || 0;
  const failed = !loading && s.message_code === 'check_failed';
  const found = !loading && !failed && n > 0;
  const title = loading ? t('check_pop_title') : failed ? t('check_pop_failed') : found ? tf('check_pop_found', { n }) : t('check_pop_ok');
  const tile = loading ? 't-accent' : failed ? 't-red' : found ? 't-amber' : 't-green';
  const head = loading ? spinner().replace('h-4 w-4', 'h-6 w-6')
    : failed ? DLG_ICONS.warn.replace('<svg ', '<svg class="h-6 w-6" ')
    : found ? (DLG_ICONS.update || uiIcon('update', 'h-6 w-6')).replace('<svg ', '<svg class="h-6 w-6" ')
    : uiIcon('check', 'h-6 w-6');
  const sentence = loading ? t('check_pop_working') : failed ? t('msg_check_failed') : found ? tf(s.message_code === 'check_partial' ? 'msg_check_partial' : 'msg_found_n', { n, sec }) : t('msg_uptodate');
  const when = loading ? ['—', '\u00a0'] : whenParts(s.last_check_unix, s.last_check);
  const mark = loading
    ? `<span class="grid h-6 w-6 shrink-0 place-items-center">${spinner()}</span>`
    : `<span class="grid h-6 w-6 shrink-0 place-items-center rounded-full" style="background:${failed ? 'rgba(251,113,133,.16)' : found ? 'rgba(251,191,36,.18)' : 'rgba(52,211,153,.16)'};color:${failed ? '#f43f5e' : found ? '#d97706' : '#10b981'}">${failed ? DLG_ICONS.warn.replace('<svg ', '<svg class="h-3.5 w-3.5" ') : found ? uiIcon('update', 'h-3.5 w-3.5') : uiIcon('check', 'h-3.5 w-3.5')}</span>`;
  return `<div class="flex items-center gap-3.5">
      <div class="r-icon flex h-12 w-12 shrink-0 items-center justify-center text-white ${tile}" style="box-shadow:inset 0 1px 0 rgba(255,255,255,.35),0 10px 22px -10px var(--accent-glow)">${head}</div>
      <div class="min-w-0 flex-1">
        <h3 class="truncate text-[1.22rem] font-bold leading-tight tracking-tight">${esc(title)}</h3>
        <p class="mt-0.5 truncate text-[.84rem] font-semibold opacity-85">${esc(loading ? t('check_pop_sub') : ((s.host || '').split(/\s+[—–-]\s+/)[0] || 'HOST'))}</p>
        <p class="faint mt-0.5 truncate text-[.72rem]">${esc(t('mode_host'))}</p>
      </div>
    </div>
    <div class="mt-4 grid grid-cols-3 gap-2">
      ${lpTile(t('check_pop_updates'), loading ? '—' : String(n), '\u00a0')}
      ${lpTile(t('check_pop_security'), loading ? '—' : String(sec), '\u00a0')}
      <div class="tile min-w-0 px-2.5 py-2.5"><p class="muted text-[.64rem] font-semibold uppercase tracking-wider">${esc(t('check_pop_when'))}</p><p class="mt-1 text-[.78rem] font-bold leading-tight">${esc(when[0])}</p><p class="muted mt-0.5 text-[.7rem] leading-tight">${esc(when[1])}</p></div>
    </div>
    <div class="mt-3 flex items-center gap-2.5 border-t pt-3" style="border-color:var(--divider)">
      ${mark}
      <p class="min-w-0 flex-1 text-[.82rem] font-medium leading-snug">${esc(sentence)}</p>
    </div>
    <button data-close class="btn glass-ctl mt-3 h-12 w-full gap-2 text-[.86rem]">${LP_CLOSE}<span>${esc(t('close'))}</span></button>`;
}

let checkPopup = null;

async function simulate() {
  const box = document.getElementById('simulateBox');
  box.classList.remove('hidden');
  document.getElementById('simulateOut').textContent = t('simulating');
  const r = await apiFetch('/api/simulate', { method: 'POST' });
  const d = await r.json();
  document.getElementById('simulateOut').textContent = d.error && t('err_' + d.error) !== 'err_' + d.error ? t('err_' + d.error) : (d.output || t('no_preview'));
}

async function upgradeAll() {
  if (current.updating) { openProgress(); return; }
  const pk = bulkPkgs();
  if (!pk.length) { showToast(t('nothing_to_update')); return; }
  const heldSet = new Set(current.held || []);
  const phasedSkipped = (current.settings.include_phased ? 0 : (current.packages || []).filter(p => p.phased && !heldSet.has(p.name)).length);
  if (current.settings.confirm_before_upgrade !== false) {
    const sec = pk.filter(p => p.security).length;
    const ok = await uiConfirm(Object.assign(changelogMany(pk), {
      icon: dockerWill(pk).length ? 'warn' : 'update', tone: dockerWill(pk).length ? 'warn' : 'ok',
      title: tf('confirm_all', { n: pk.length }),
      will: [
        tf('will_install_n', { n: pk.length, sec }),
        t('will_only_upgrade'),
        current.settings.exclude && current.settings.exclude.length ? tf('will_skip_excluded', { n: current.settings.exclude.length }) : t('will_may_restart_services'),
        ...(phasedSkipped ? [tf('will_skip_phased', { n: phasedSkipped })] : []),
        ...dockerWill(pk),
      ],
      confirm: t('update_all')
    }));
    if (!ok) return;
  }
  await startUpgradeUI('/api/upgrade-all');
}

async function startUpgradeUI(url, body) {
  const r = await apiFetch(url, {
    method: 'POST',
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body || undefined
  });
  if (!r.ok) {
    const d = await r.json().catch(() => ({}));
    if (r.status === 409 || d.error === 'busy') showToast(t('busy_updating'));
    else toastAuth(d);
    return false;
  }
  progDismissed = 0;
  progOpen = true;
  await refresh();
  if (current.progress) renderProgress();
  return true;
}

async function repairDpkg() {
  if (current.updating) { openProgress(); return; }
  const ok = await uiConfirm({
    icon: 'warn', tone: 'warn', title: t('dpkg_repair_q'),
    will: [t('dpkg_repair_will_1'), t('dpkg_repair_will_2'), t('will_may_restart_services')],
    confirm: t('dpkg_repair_btn')
  });
  if (ok) await startUpgradeUI('/api/dpkg-repair');
}

async function upgradeOne(pkg) {
  const p = (current.packages || []).find(x => x.name === pkg) || {};
  if (current.updating) { openProgress(); return; }
  if (current.settings.confirm_before_upgrade !== false) {
    const ok = await uiConfirm(Object.assign(changelogOne(pkg), {
      icon: restartsDocker(pkg) ? 'warn' : 'update', tone: restartsDocker(pkg) ? 'warn' : 'accent',
      title: tf('confirm_one', { pkg }),
      will: [tf('will_install_one', { pkg, from: p.current || '?', to: p.new || '?' }), t('will_only_upgrade'), ...dockerWill([pkg])],
      confirm: t('update')
    }));
    if (!ok) return;
  }
  await startUpgradeUI('/api/upgrade/' + encodeURIComponent(pkg));
}

async function holdPkg(pkg) {
  const ok = await uiConfirm({
    icon: 'pause', tone: 'warn',
    title: tf('confirm_hold', { pkg }),
    will: [tf('will_hold', { pkg }), t('will_hold_undo')],
    confirm: t('hold')
  });
  if (!ok) return;
  const r = await apiFetch('/api/hold/' + encodeURIComponent(pkg), { method: 'POST' });
  if (!r.ok) { toastAuth(await r.json().catch(() => ({}))); return; }
  showToast(tf('toast_held', { pkg }));
  setTimeout(refresh, 800);
}

async function unholdPkg(pkg) {
  const ok = await uiConfirm({
    icon: 'update', tone: 'accent',
    title: tf('confirm_unhold', { pkg }),
    will: [tf('will_unhold', { pkg })],
    confirm: t('unhold')
  });
  if (!ok) return;
  const r = await apiFetch('/api/unhold/' + encodeURIComponent(pkg), { method: 'POST' });
  if (!r.ok) { toastAuth(await r.json().catch(() => ({}))); return; }
  showToast(tf('toast_unheld', { pkg }));
  await refresh();
  if (isSettingsOpen()) renderSettings();
}

function openCleaner() { openSettingsPage('cleaner'); }

function uptimeSeconds(s) {
  if (typeof s === 'number') return s >= 0 ? s : null;
  const text = String(s || '').toLowerCase();
  const n = unit => { const m = text.match(new RegExp('(\\d+)\\s*(?:' + unit + ')')); return m ? +m[1] : 0; };
  if (!/(?:minute|hour|day|week|year|phút|giờ|ngày|tuần|năm)/.test(text)) return null;
  return n('year|năm') * 31536000 + n('week|tuần') * 604800 + n('day|ngày') * 86400 + n('hour|giờ') * 3600 + n('minute|phút') * 60;
}

function uptimeOf(s) {
  if (!s) return null;
  if (typeof s.uptime_secs === 'number' && s.uptime_secs >= 0) return s.uptime_secs;
  return uptimeSeconds(s.uptime);
}

let rbState = null;

function rbPaint(ts) {
  const st = rbState;
  const dlg = document.querySelector('#rbOverlay [data-rb]');
  if (!st || !dlg) return;
  if (!ts) {
    if (st) { cancelAnimationFrame(st.ease); st.ease = requestAnimationFrame(rbPaint); }
    return;
  }
  const reduce = window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches;
  const now = ts;
  const dt = Math.min(0.05, ((st.paintAt ? now - st.paintAt : 16)) / 1000);
  st.paintAt = now;
  const goal = st.phase === 'done' ? 100 : st.pct;
  const shown = st.shown == null ? 0 : st.shown;
  const step = 1 - Math.exp(-dt * 6);
  st.shown = reduce || Math.abs(goal - shown) < 0.12 ? goal : shown + (goal - shown) * step;
  const bar = dlg.querySelector('[data-rb-bar]');
  const num = dlg.querySelector('[data-rb-pct]');
  if (bar) bar.style.transform = 'scaleX(' + (st.shown / 100).toFixed(4) + ')';
  const n = Math.round(st.shown);
  if (num && num._n !== n) { num._n = n; num.textContent = n + '%'; }
  const sec = Math.floor((Date.now() - st.started) / 1000);
  if (st.sec !== sec) {
    st.sec = sec;
    const elapsed = dlg.querySelector('[data-rb-elapsed]');
    if (elapsed) elapsed.textContent = tf('prog_elapsed', { t: fmtElapsed(sec) });
  }
  if (!st.closed && (st.phase !== 'done' || st.shown < 99.9)) st.ease = requestAnimationFrame(rbPaint);
}

function rbKey(e) {
  const el = document.getElementById('rbOverlay');
  if (e.key === 'Escape' && el && isTopOverlay(el)) { e.stopPropagation(); closeRebootWatch(); }
}

function closeRebootWatch() {
  if (!rbState) return;
  rbState.closed = true;
  clearTimeout(rbState.timer);
  cancelAnimationFrame(rbState.ease);
  const el = document.getElementById('rbOverlay');
  if (el) { closeOverlay(el); document.removeEventListener('keydown', rbKey, true); }
  rbState = null;
}

function renderRebootWatch() {
  const st = rbState;
  const wrap = document.getElementById('rbOverlay');
  if (!st || !wrap) return;
  const dlg = wrap.querySelector('[data-rb]');
  dlg.classList.toggle('rb-done', st.phase === 'done');
  const done = st.phase === 'done';
  const order = ['sent', 'down', 'wait', 'ready'];
  const cur = { down: 1, wait: 2, done: 4 }[st.phase] ?? 1;
  const rows = order.map((step, i) => {
    const state = done || i < cur ? 'done' : i === cur ? 'current' : 'todo';
    return progStepLi(state, t('rb_step_' + step), '');
  }).join('');
  const html = `
    <div class="flex items-center gap-3">
      <span class="app-tile ${done ? 't-green' : 't-amber'}">${done ? uiIcon('check', '') : uiIcon('power', '')}</span>
      <div class="min-w-0 flex-1"><h3 id="rbT" class="truncate text-[1.02rem] font-bold">${esc(done ? t('rb_title_ok') : t('rb_title'))}</h3>
        <p class="muted text-[.74rem]"><span data-rb-elapsed data-live></span></p></div>
      ${done ? '' : `<button data-rb-close class="round-btn sm" aria-label="${esc(t('close'))}">${uiIcon('close', 'rb-ic')}</button>`}
    </div>
    <div class="mt-4 flex items-center gap-3">
      <div class="bar flex-1"><i data-rb-bar data-live></i></div>
      <b class="w-11 text-right font-mono text-[.84rem]" data-rb-pct data-live></b>
    </div>
    <ol class="prog-steps mt-3.5">${rows}</ol>
    <p data-k="${st.phase}" class="rb-status mt-3 text-[.82rem] font-medium leading-snug ${done ? '' : 'text-amber-500'}">${esc(done ? t('rb_back_ok') : st.phase === 'wait' ? t('rb_reconnecting') : t('rb_shutting'))}</p>
    ${st.quiet && !done ? `<p class="faint mt-1.5 text-[.74rem] leading-snug">${esc(t('rb_quiet'))}</p>` : ''}
    ${st.stalled && !done ? `<p class="faint mt-1.5 text-[.74rem] leading-snug">${esc(t('rb_still'))}</p>` : ''}
    ${done ? '' : `<p class="faint mt-2.5 text-center text-[.7rem]">${esc(t('rb_note'))}</p>`}`;
  setHtml(dlg, html);
  rbPaint();
  const el = dlg.querySelector('[data-rb-elapsed]');
  if (el) el.textContent = tf('prog_elapsed', { t: fmtElapsed((Date.now() - st.started) / 1000) });
}

async function rbProbe() {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), 4000);
  try {
    const r = await fetch('/api/status', { credentials: 'same-origin', cache: 'no-store', signal: ctrl.signal });
    clearTimeout(timer);
    if (r.status === 401) return { up: true, status: 401 };
    if (!r.ok) return { up: false };
    return { up: true, status: r.status, body: await r.json() };
  } catch (e) {
    clearTimeout(timer);
    return { up: false };
  }
}

async function rbTick() {
  const st = rbState;
  if (!st || st.closed || st.phase === 'done') return;
  const p = await rbProbe();
  if (!rbState || rbState.closed || rbState !== st) return;
  const age = (Date.now() - st.started) / 1000;
  const up = p.body ? uptimeOf(p.body) : null;
  const reset = up != null && st.before != null && up + 20 < st.before;
  if (p.up && (reset || st.sawDown)) {
    st.phase = 'done';
    st.pct = 100;
    renderRebootWatch();
    st.timer = setTimeout(() => {
      const status = p.status;
      closeRebootWatch();
      if (status === 401) window.location.replace('/login');
      else refresh();
    }, 2000);
    return;
  }
  if (!p.up) {
    st.sawDown = true;
    if (!st.lostAt) st.lostAt = Date.now();
    st.phase = 'wait';
    st.pct = Math.min(92, 58 + Math.floor(age / 3));
    st.quiet = (Date.now() - st.lostAt) / 1000 >= 600;
    st.stalled = false;
  } else {
    st.phase = 'down';
    st.pct = Math.min(46, 18 + Math.floor(age));
    st.stalled = age > 150;
    st.quiet = false;
  }
  renderRebootWatch();
  st.timer = setTimeout(rbTick, st.sawDown ? 2000 : 1500);
}

function openRebootWatch(beforeUptime) {
  closeRebootWatch();
  rbState = { phase: 'down', pct: 18, lostAt: 0, sawDown: false, stalled: false, quiet: false, started: Date.now(), before: uptimeOf({ uptime: beforeUptime, uptime_secs: current.uptime_secs }), timer: 0, closed: false };
  const wrap = document.createElement('div');
  wrap.id = 'rbOverlay';
  wrap.className = 'dlg-overlay';
  wrap.innerHTML = '<div class="dlg glass rb-panel !max-w-[440px]" role="dialog" aria-modal="true" aria-labelledby="rbT" data-rb></div>';
  wrap.addEventListener('click', e => { if (e.target.closest('[data-rb-close]')) closeRebootWatch(); });
  document.addEventListener('keydown', rbKey, true);
  document.body.appendChild(wrap);
  renderRebootWatch();
  rbState.timer = setTimeout(rbTick, 1200);
}

async function rebootHost() {
  const ok = await uiConfirm({
    icon: 'power', tone: 'danger',
    title: t('confirm_reboot'),
    will: [t('will_reboot_1'), t('will_reboot_2'), t('will_reboot_3')],
    confirm: t('reboot_btn')
  });
  if (!ok) return;
  const r = await apiFetch('/api/reboot', { method: 'POST' });
  if (!r.ok) {
    const d = await r.json().catch(() => ({}));
    toastAuth(d);
    return;
  }
  openRebootWatch(current.uptime);
}

async function logout() {
  const ok = await uiConfirm({ icon: 'logout', tone: 'danger', title: t('confirm_logout'), confirm: t('logout') });
  if (!ok) return;
  await apiFetch('/api/logout', { method: 'POST' });
  window.location.replace('/login');
}

async function restartServicesUI() {
  if (current.updating) { openProgress(); return; }
  const units = current.services || [];
  if (!units.length) { showToast(t('svc_none')); return; }
  const ok = await uiConfirm({
    icon: 'power', tone: 'warn',
    title: tf('svc_restart_q', { n: units.length }),
    will: [tf('svc_restart_will', { n: units.length, list: units.slice(0, 4).join(', ') }), t('svc_restart_will_2')],
    confirm: t('svc_restart_btn')
  });
  if (!ok) return;
  await startUpgradeUI('/api/services/restart');
}

async function refreshSnapsUI(name) {
  if (current.updating) { openProgress(); return; }
  const one = typeof name === 'string' && name;
  const ok = await uiConfirm({
    icon: 'update', tone: 'accent',
    title: one ? tf('snaps_one_q', { name }) : t('snaps_all_q'),
    will: [one ? tf('snaps_one_will', { name }) : t('snaps_all_will'), t('will_may_restart_services')],
    confirm: t('snaps_refresh_btn')
  });
  if (!ok) return;
  await startUpgradeUI('/api/snap/refresh', one ? JSON.stringify({ name }) : '{}');
}

function lpTone(st) {
  if (st === 'available' || st === 'pending' || st === 'unsupported') return 'warn';
  if (st === 'applied') return 'ok';
  return 'info';
}

const WARN_TRI = '<svg viewBox="0 0 24 24" aria-hidden="true"><path fill="#f59e0b" stroke="#b45309" stroke-width="1.6" stroke-linejoin="miter" d="M12 3.4 2.6 20.2h18.8L12 3.4z"/><path fill="#fff" stroke="#b45309" stroke-width=".6" d="M11.05 9.1h1.9v5.8h-1.9z"/><circle cx="12" cy="17.35" r="1.05" fill="#fff" stroke="#b45309" stroke-width=".6"/></svg>';
const LP_EYE = '<svg class="h-4 w-4 opacity-70" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>';
const LP_CLOSE = '<svg class="h-4 w-4 opacity-70" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18M6 6l12 12"/></svg>';

function lpKernelBits(k) {
  const m = String(k || '').match(/^(\d+\.\d+(?:\.\d+)?(?:-\d+)?)[-.+_]?(.*)$/);
  return m ? [m[1] || '—', m[2] || '\u00a0'] : [k || '—', '\u00a0'];
}

function lpTile(label, main, sub) {
  return `<div class="tile min-w-0 px-3 py-2.5"><p class="muted text-[.64rem] font-semibold uppercase tracking-wider">${esc(label)}</p><p class="mt-1 truncate text-[.86rem] font-bold">${esc(main || '—')}</p><p class="muted truncate text-[.7rem]">${esc(sub || '\u00a0')}</p></div>`;
}

function lpPopupBody(d) {
  d = d || {};
  const loading = !!d.loading;
  const boot = current.boot || {};
  const st = d.patch_state || '';
  const pro = ((boot.pro && boot.pro.services) || []).find(s => s.name === 'livepatch');
  const proNote = pro && pro.status === 'warning' ? (pro.detail || t('pro_warn_generic')) : '';
  const named = st && t('lp_out_' + st) !== 'lp_out_' + st;
  const title = loading ? 'Livepatch' : (named ? t('lp_out_' + st) : t('lp_check_title'));
  const tone = loading ? 'info' : (st ? lpTone(st) : (proNote ? 'warn' : 'info'));
  const tile = tone === 'warn' ? 't-amber' : tone === 'ok' ? 't-green' : 't-accent';
  const badge = loading ? 'b-gray' : tone === 'warn' ? 'b-warn' : tone === 'ok' ? 'b-ok' : 'b-gray';
  const badgeText = loading ? t('checking') : (named ? t('lp_out_' + st) : '');
  const note = d.kernel_note || d.detail || '';
  const subKey = st ? 'lp_out_' + st + '_sub' : '';
  const sentence = loading ? t('lp_checking') : (note || proNote || (subKey && t(subKey) !== subKey ? t(subKey) : t('lp_out_unknown')));
  const kern = lpKernelBits(loading ? '' : (d.kernel || boot.running || ''));
  const ver = loading ? ['—', '\u00a0'] : [d.version || (st ? t('lp_out_' + st) : '—'), d.version ? t('lp_field_version') : '\u00a0'];
  const whenSub = !loading && d.checked ? (d.check && t('lp_check_' + d.check) !== 'lp_check_' + d.check ? t('lp_check_' + d.check) : '\u00a0') : '\u00a0';
  const when = loading ? ['—', '\u00a0'] : [d.checked || '—', whenSub];
  const mark = loading
    ? `<span class="grid h-6 w-6 shrink-0 place-items-center">${spinner().replace('h-4 w-4', 'h-4 w-4')}</span>`
    : `<span class="grid h-6 w-6 shrink-0 place-items-center rounded-full" style="background:${tone === 'warn' ? 'rgba(251,191,36,.18)' : tone === 'ok' ? 'rgba(52,211,153,.16)' : 'var(--accent-soft)'};color:${tone === 'warn' ? '#f59e0b' : tone === 'ok' ? '#10b981' : 'var(--accent-ink)'}">${tone === 'warn' ? DLG_ICONS.warn.replace('<svg ', '<svg class="h-3.5 w-3.5" ') : uiIcon(tone === 'ok' ? 'check' : 'info', 'h-3.5 w-3.5')}</span>`;
  const head = loading ? spinner().replace('h-4 w-4', 'h-6 w-6')
    : tone === 'warn' ? DLG_ICONS.warn.replace('<svg ', '<svg class="h-6 w-6" ')
    : tone === 'ok' ? uiIcon('check', 'h-6 w-6')
    : DLG_ICONS.info.replace('<svg ', '<svg class="h-6 w-6" ');
  return `<div class="flex items-center gap-3.5">
      <div class="r-icon flex h-12 w-12 shrink-0 items-center justify-center text-white ${tile}" style="box-shadow:inset 0 1px 0 rgba(255,255,255,.35),0 10px 22px -10px var(--accent-glow)">${head}</div>
      <div class="min-w-0 flex-1">
        <div class="flex items-center justify-between gap-2">
          <h3 class="truncate text-[1.22rem] font-bold leading-tight tracking-tight">${esc(title)}</h3>
          ${badgeText ? `<span class="badge ${badge}">${esc(badgeText)}</span>` : ''}
        </div>
        <p class="mt-0.5 truncate text-[.84rem] font-semibold opacity-85">${esc(loading ? t('lp_checking_sub') : (d.kernel || boot.running || 'Livepatch'))}</p>
        <p class="faint mt-0.5 truncate text-[.72rem]">${esc(t('lp_card_sub'))}</p>
      </div>
    </div>
    <div class="mt-4 grid grid-cols-3 gap-2">
      ${lpTile(t('lp_field_kernel'), kern[0], kern[1])}
      ${lpTile(t('lp_field_patch'), ver[0], ver[1])}
      ${lpTile(t('lp_field_when'), when[0], d.check && !loading ? (t('lp_check_' + d.check) !== 'lp_check_' + d.check ? t('lp_check_' + d.check) : when[1]) : when[1])}
    </div>
    <div class="mt-3 flex items-center gap-2.5 border-t pt-3" style="border-color:var(--divider)">
      ${mark}
      <p class="min-w-0 flex-1 text-[.82rem] font-medium leading-snug">${esc(sentence)}</p>
    </div>
    <button data-close class="btn glass-ctl mt-3 h-12 w-full gap-2 text-[.86rem]">${LP_CLOSE}<span>${esc(t('close'))}</span></button>`;
}

async function livepatchCheckUI() {
  if (current.updating) { openProgress(); return; }
  const sheet = uiSheet(lpPopupBody({ loading: true }), 'hostcard');
  let r, d = {};
  try {
    r = await apiFetch('/api/livepatch', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action: 'check' }) });
    d = await r.json().catch(() => ({}));
  } catch (e) {
    sheet.close();
    return;
  }
  if (!r.ok || !d.ok) {
    sheet.close();
    toastAuth(d);
    return;
  }
  if (!current.boot) current.boot = {};
  current.boot.livepatch_info = {
    patch_state: d.patch_state || '', version: d.version || '', check: d.check || '', kernel: d.kernel || '',
    detail: d.detail || '', kernel_note: d.kernel_note || '', checked: d.checked || ''
  };
  const dlg = sheet.el.querySelector('.dlg');
  if (dlg) setHtml(dlg, lpPopupBody(d));
  if (typeof isSettingsOpen === 'function' && isSettingsOpen() && settingsPage === 'system') renderSettings();
}

async function livepatchRefreshUI() {
  if (current.updating) { openProgress(); return; }
  const ok = await uiConfirm({
    icon: 'shield', tone: 'accent',
    title: t('lp_refresh_q'),
    message: t('lp_refresh_note'),
    will: [t('lp_refresh_will_1'), t('lp_refresh_will_2')],
    confirm: t('lp_refresh_btn')
  });
  if (!ok) return;
  const started = await startUpgradeUI('/api/livepatch', JSON.stringify({ action: 'refresh' }));
  if (started === false) return;
}

async function livepatchEnableUI() {
  if (current.updating) { openProgress(); return; }
  const ok = await uiConfirm({
    icon: 'shield', tone: 'warn',
    title: t('lp_enable_q'),
    message: t('lp_enable_note'),
    will: [t('lp_enable_will_1'), t('lp_enable_will_2')],
    confirm: t('lp_enable_btn')
  });
  if (!ok) return;
  const started = await startUpgradeUI('/api/livepatch', JSON.stringify({ action: 'enable' }));
  if (started === false) return;
}

async function loadJunkHint() {
  try {
    const r = await apiFetch('/api/cleaner/status');
    const d = await r.json();
    const rep = d.report;
    const el = document.getElementById('junkHint');
    if (el && rep && rep.total_junk_bytes > 50 * 1024 * 1024) { el.textContent = rep.total_junk; el.classList.remove('hidden'); }
    else if (el) el.classList.add('hidden');
  } catch {}
}

window.addEventListener('scroll', () => {
  document.getElementById('appHeader').classList.toggle('scrolled', window.scrollY > 4);
}, { passive: true });

document.addEventListener('keydown', e => {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); document.getElementById('q').focus(); }
  if (e.key === 'Escape' && isSettingsOpen() && !document.querySelector('.dlg-overlay:not(.closing)')) closeSettings();
});

applyLanguage(document.documentElement.lang || 'vi');
refresh().finally(() => { if (window.UU_BOOT_DONE) window.UU_BOOT_DONE(); });
loadJunkHint();
// Faster polling while an update runs (live progress).
(function poll() {
  const fast = current.progress && current.progress.active;
  setTimeout(() => { (document.hidden || rbState ? Promise.resolve() : refresh()).finally(poll); }, fast ? 1000 : 3000);
})();
