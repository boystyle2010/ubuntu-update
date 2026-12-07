/* app.js — logic chính: load status, render danh sách gói, cập nhật, log.
   Tách khỏi index.html. Dùng icon inline từ icons.js, i18n từ i18n.js,
   Settings từ settings.js, PWA từ pwa.js. */
let current = { packages: [], security_count: 0, checking: false, updating: false, message: '', last_check: null, host: '', mode: '', kernel: '', uptime: '', disk_free: '', reboot_required: false, held: [], history: [], settings: { check_interval_hours: 6, auto_security: false, confirm_before_upgrade: true, theme: 'system', exclude: [], notify_reboot: true, soft_mode: true, corner_style: 'rounded', language: 'vi', theme_color: 'pink', text_size: 'default', glass_blur: 20, surface_opacity: 85 } };
let filter = 'all';
let draft = JSON.parse(JSON.stringify(current.settings));
const gradients = ['#6b7280', '#7a6a5e', '#5f7a68', '#8a6d4b', '#5b7a8a', '#6d5f7a'];
function gradFor(name) { let h = 0; for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0; return gradients[h % gradients.length]; }
function esc(s) { return String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c])); }

function applyTheme(t) {
  document.documentElement.classList.toggle('dark', t === 'dark' || (t === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches));
}
function applySoft(on) { document.body.classList.toggle('soft', !!on); }
const CORNER_LABEL = { rounded: 'Rounded • 24px', sharp: 'Sharp • 8px', squircle: 'Squircle • 20px', pill: 'Pill • 32px' };
function applyCorner(style) {
  const s = CORNER_LABEL[style] ? style : 'rounded';
  document.body.classList.remove('radius-rounded', 'radius-sharp', 'radius-squircle', 'radius-pill');
  document.body.classList.add('radius-' + s);
}

async function refresh() {
  const r = await fetch('/api/status'); const s = await r.json();
  current = s; if (!s.settings) s.settings = {};
  draft = JSON.parse(JSON.stringify(s.settings));
  applyTheme(s.settings.theme || 'system');
  applySoft(s.settings.soft_mode !== false);
  applyLanguage(s.settings.language || 'vi');
  applyAppearance();
  render();
}
function render() {
  const s = current;
  document.getElementById('count').textContent = s.packages.length;
  document.getElementById('secCount').textContent = s.security_count ?? s.packages.filter(p => p.security).length;
  document.getElementById('hostInfo').textContent = s.host || '—';
  document.getElementById('modeInfo').textContent = s.mode_code === 'host' ? t('mode_host') : (s.mode_code === 'container' ? t('mode_container') : (s.mode || ''));
  document.getElementById('kernel').textContent = s.kernel || '—';
  document.getElementById('uptime').textContent = s.uptime || '—';
  document.getElementById('disk').textContent = s.disk_free || '—';
  document.getElementById('lastCheck').textContent = s.last_check || t('never');
  document.getElementById('state').textContent = s.updating ? t('updating_pkg') + s.updating_pkg : (s.checking ? t('checking') : t('ready'));
  document.getElementById('statusPill').textContent = s.packages.length ? s.packages.length + ' ' + t('updates_n') : t('uptodate');
  document.getElementById('dot').className = 'mr-1.5 inline-block h-2 w-2 rounded-full ' + (s.packages.length ? 'bg-amber-600' : 'bg-green-700');
  // Status line: backend sends a language-neutral message_code — translate
  // it here so switching language translates this line too. Fall back to the
  // raw message (old saved state) or the "no check yet" line.
  document.getElementById('message').textContent = s.message_code ? tf('msg_' + s.message_code, { n: s.message_n, sec: s.message_sec }) : (s.message || t('msg_initial'));
  document.getElementById('rebootBanner').classList.toggle('hidden', !(s.reboot_required && s.settings.notify_reboot));
  const bc = document.getElementById('btnCheck'), ba = document.getElementById('btnAll');
  bc.disabled = s.checking; ba.disabled = s.updating || s.checking || !s.packages.length;
  bc.textContent = s.checking ? t('checking') : t('check_updates');
  ba.textContent = s.updating ? t('updating') : t('update_all');
  document.getElementById('log').textContent = (s.log || []).slice(-40).join('\n') || '—';
  const h = document.getElementById('history');
  if (!s.history || !s.history.length) { h.textContent = t('no_history'); }
  else h.innerHTML = s.history.slice(0, 8).map(e => `<div class="flex justify-between gap-3 rounded-xl bg-slate-900/5 px-3 py-2 dark:bg-white/5"><span><b>${esc(e.action)}</b> — ${esc(e.result)}<br><span class="font-mono text-xs text-slate-500">${esc((e.packages || []).slice(0, 4).join(', '))}${(e.packages || []).length > 4 ? '…' : ''}</span></span><span class="shrink-0 text-xs text-slate-500">${esc(e.time)}</span></div>`).join('');
  renderList();
  if (typeof renderSettings === 'function' && !document.getElementById('settingsOverlay').classList.contains('hidden')) renderSettings();
}
function setFilter(f) {
  filter = f;
  document.querySelectorAll('.filter-btn').forEach(b => {
    const on = b.dataset.filter === f;
    b.className = 'filter-btn btn-ios rounded-full px-4 py-2 text-sm font-bold ' + (on ? 'btn-primary text-white' : 'glass');
  });
  renderList();
}
function renderList() {
  const q = (document.getElementById('q').value || '').toLowerCase().trim();
  let pkgs = (current.packages || []).filter(p => !q || p.name.toLowerCase().includes(q));
  if (filter === 'security') pkgs = pkgs.filter(p => p.security);
  if (filter === 'other') pkgs = pkgs.filter(p => !p.security);
  const secN = (current.packages || []).filter(p => p.security).length;
  document.getElementById('listTitle').textContent = `${t('list_updates')} — ${current.packages.length} ${t('packages')} • ${secN} ${t('security_badge')}${current.excluded_count ? ` • ${current.excluded_count} ${t('excluded')}` : ''}`;
  const setCount = (id, n) => { const el = document.getElementById(id); if (el) el.textContent = n ? '(' + n + ')' : ''; };
  setCount('countAll', current.packages.length);
  setCount('countSec', secN);
  setCount('countOther', current.packages.length - secN);
  const list = document.getElementById('list');
  if (!pkgs.length) {
    list.innerHTML = '<div class="relative px-5 py-10 text-center"><div class="text-4xl">✓</div><div class="mt-3 font-bold">' + esc(t('no_match')) + '</div><div class="mt-1 text-sm text-slate-500 dark:text-slate-400">' + esc(t('no_match_hint')) + '</div></div>';
    return;
  }
  list.innerHTML = pkgs.map((p, i) => {
    const svg = appIconSvg(p.name);
    const iconHtml = svg
      ? `<span class="block h-12 w-12 shrink-0 overflow-hidden rounded-[14px] shadow-sm" style="border-radius:calc(var(--radius) - 10px)">${svg.replace('<svg ', '<svg style="width:100%;height:100%;display:block" ')}</span>`
      : `<div class="flex h-12 w-12 shrink-0 items-center justify-center rounded-[14px] text-[19px] font-bold text-white" style="background:${gradFor(p.name)}">${esc(p.name[0].toUpperCase())}</div>`;
    return `
    <div class="relative flex items-center gap-3.5 px-4 py-3.5 ${i ? 'border-t border-slate-200 dark:border-slate-700 ml-16 pl-0' : ''}">
      ${iconHtml}
      <div class="min-w-0 flex-1">
        <div class="truncate text-[16px] font-bold">${esc(p.name)} ${p.security ? '<span class="ml-1 rounded-full bg-red-100 px-2 py-0.5 text-[11px] font-bold text-red-700">' + esc(t('security_badge')) + '</span>' : ''}</div>
        <div class="mt-1 font-mono text-[12.5px] leading-relaxed break-all text-slate-500 dark:text-slate-400">${esc(p.current)} &nbsp;→&nbsp; <span class="ver-new">${esc(p.new)}</span></div>
      </div>
      <div class="flex shrink-0 flex-col gap-1.5">
        <button onclick="upgradeOne('${esc(p.name)}')" class="btn-ios btn-primary rounded-full px-3.5 py-2 text-sm font-bold text-white">${t('update')}</button>
        <button onclick="holdPkg('${esc(p.name)}')" class="btn-ios rounded-full bg-slate-900/5 px-3 py-1.5 text-xs font-bold text-slate-500 dark:bg-white/10 dark:text-slate-300">${t('hold')}</button>
      </div>
    </div>`;
  }).join('');
}
async function check() { await fetch('/api/check', { method: 'POST' }); refresh(); }
async function simulate() {
  document.getElementById('simulateBox').classList.remove('hidden');
  document.getElementById('simulateOut').textContent = t('simulating');
  const r = await fetch('/api/simulate', { method: 'POST' }); const d = await r.json();
  document.getElementById('simulateOut').textContent = d.output || t('no_preview');
}
async function upgradeAll() {
  if (current.settings.confirm_before_upgrade && !confirm(tf('confirm_all', { n: current.packages.length }))) return;
  await fetch('/api/upgrade-all', { method: 'POST' }); refresh();
}
async function upgradeOne(pkg) {
  if (current.settings.confirm_before_upgrade && !confirm(tf('confirm_one', { pkg }))) return;
  await fetch('/api/upgrade/' + encodeURIComponent(pkg), { method: 'POST' }); refresh();
}
async function holdPkg(pkg) {
  if (!confirm(tf('confirm_hold', { pkg }))) return;
  await fetch('/api/hold/' + encodeURIComponent(pkg), { method: 'POST' }); refresh();
}
async function unholdPkg(pkg) {
  await fetch('/api/unhold/' + encodeURIComponent(pkg), { method: 'POST' }); refresh();
}
async function cleanUp() {
  if (!confirm(t('confirm_clean'))) return;
  await fetch('/api/clean', { method: 'POST' }); refresh();
}
async function rebootHost() {
  if (!confirm(t('confirm_reboot'))) return;
  await fetch('/api/reboot', { method: 'POST' });
  alert(t('reboot_wait'));
}
document.addEventListener('keydown', e => {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); document.getElementById('q').focus(); }
  if (e.key === 'Escape') closeSettings();
});
checkPWAInstalled();
refresh(); setInterval(refresh, 3000);
