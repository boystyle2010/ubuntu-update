/* progress.js — update progress panel (plan v0.6.0 item 1).
   Real progress from apt (APT::Status-Fd) arrives in /api/status as `progress`
   {active, kind, stage, percent, pkg, done, total, size, count, started_at,
   finished_at, result}. Closing the panel keeps the update running; reopening
   the page shows the current step again. */
const PROG_STEPS = ['prepare', 'download', 'install', 'configure', 'cleanup', 'done'];
let progOpen = false;
let progShowLog = false;
let progDismissed = 0;   // started_at of a run whose panel the user closed
let progWasActive = false;
let progTimer = null;
let clockSkew = 0;       // server unix - local unix

function lpOutcomeTitle(p) {
  const o = p && p.result && p.result.outcome;
  const k = 'lp_out_' + (o || '');
  return o && t(k) !== k ? t(k) : t('prog_lp_done');
}

function progNow() { return Date.now() / 1000 + clockSkew; }

function fmtElapsed(sec) {
  sec = Math.max(0, Math.round(sec));
  const m = Math.floor(sec / 60), s = sec % 60;
  return m ? `${m}:${String(s).padStart(2, '0')}` : `${s}s`;
}

function openProgress() {
  if (!current.progress) return;
  progOpen = true;
  renderProgress();
}

function progKey(e) {
  const el = document.getElementById('progOverlay');
  if (e.key === 'Escape' && el && isTopOverlay(el)) { e.stopPropagation(); closeProgress(); }
}

function closeProgress() {
  progOpen = false;
  if (current.progress) progDismissed = current.progress.started_at;
  const el = document.getElementById('progOverlay');
  if (el) { closeOverlay(el); document.removeEventListener('keydown', progKey, true); }
  clearInterval(progTimer);
  progTimer = null;
}

// Called after every /api/status refresh.
function onProgressStatus(s) {
  if (typeof s.now === 'number') clockSkew = s.now - Date.now() / 1000;
  const p = s.progress;
  const active = !!(p && p.active);
  if (active && !progOpen && progDismissed !== p.started_at) progOpen = true;
  if (!active && progWasActive && !progOpen && p && p.result) {
    const text = p.result.ok
      ? (p.kind === 'snaps' ? t('prog_snaps_done') : p.kind === 'services' ? t('prog_services_done') : p.kind === 'repair' ? t('prog_toast_repair') : p.kind === 'livepatch' ? lpOutcomeTitle(p) : tf('prog_toast_ok', { n: p.result.upgraded }))
      : (p.kind === 'repair' ? t('prog_toast_repair_failed') : t('prog_toast_failed'));
    showToast(text, p.result.ok ? null : () => openProgress());
  }
  progWasActive = active;
  if (progOpen) renderProgress();
}

function stepState(step, p) {
  const failed = p.stage === 'failed';
  const curIdx = failed ? Math.max(0, PROG_STEPS.indexOf(p.failed_at || 'prepare')) : PROG_STEPS.indexOf(p.stage);
  const i = PROG_STEPS.indexOf(step);
  if (p.stage === 'done') return 'done';
  if (i < curIdx) return 'done';
  if (i === curIdx) return failed ? 'failed' : 'current';
  return 'todo';
}

function progStepLi(st, label, det) {
  const icon = st === 'done' ? `<span class="prog-dot ok" data-k="ok">${uiIcon('check', 'h-3.5 w-3.5')}</span>`
    : st === 'current' ? `<span class="prog-dot cur" data-k="cur">${spinner().replace('h-4 w-4', 'h-3.5 w-3.5')}</span>`
    : st === 'failed' ? `<span class="prog-dot bad" data-k="bad">${uiIcon('close', 'h-3.5 w-3.5')}</span>`
    : `<span class="prog-dot" data-k="todo"></span>`;
  return `<li class="prog-step ${st}">${icon}<span class="min-w-0 flex-1 truncate">${esc(label)}</span>${det ? `<span class="muted max-w-[48%] truncate text-[.72rem]">${esc(det)}</span>` : ''}</li>`;
}

function svcName(u) { return String(u || '').replace(/\.service$/, ''); }

// Restart does not download or install. It restarts the services needrestart
// listed, then they come back. The machine is not rebooted.
function serviceStepsHtml(p) {
  const units = p.units || [];
  const done = p.stage === 'done';
  const failed = p.stage === 'failed';
  const n = units.length || p.count || 0;
  const rows = [progStepLi('done', t('prog_svc_found'), n ? String(n) : '')];
  const st = done ? 'done' : failed ? 'failed' : 'current';
  if (units.length && units.length <= 6) {
    units.forEach(u => rows.push(progStepLi(st, svcName(u), '')));
  } else {
    const names = units.map(svcName);
    const shown = names.slice(0, 3).join(', ');
    const det = names.length > 3 ? shown + ' +' + (names.length - 3) : shown;
    rows.push(progStepLi(st, t('prog_svc_restart'), det));
  }
  rows.push(progStepLi(done ? 'done' : 'todo', t('prog_svc_online'), done ? t('prog_svc_noreboot') : ''));
  return rows.join('');
}

// Repair is dpkg --configure -a, then apt-get -f install. It does not download
// an update set, so it does not use the update steps.
function repairPhase(p) {
  const at = p.stage === 'failed' ? (p.failed_at || 'prepare') : p.stage;
  if (at === 'done') return 'ready';
  if (at === 'download' || at === 'install' || at === 'cleanup') return 'deps';
  if (at === 'configure') return 'finish';
  return 'check';
}

function repairStepsHtml(p) {
  const order = ['check', 'finish', 'deps', 'ready'];
  const cur = order.indexOf(repairPhase(p));
  const failed = p.stage === 'failed';
  return order.map((step, i) => {
    const st = p.stage === 'done' || i < cur ? 'done' : i === cur ? (failed ? 'failed' : 'current') : 'todo';
    let det = '';
    if (step === 'finish' && st === 'current' && p.pkg) det = p.pkg;
    if (step === 'deps' && st === 'current') {
      const parts = [];
      if (p.total) parts.push(`${Math.min(p.done, p.total)}/${p.total}`);
      if (p.size) parts.push(p.size);
      det = parts.join(' · ');
    }
    return progStepLi(st, t('prog_repair_' + step), det);
  }).join('');
}

function stepDetail(step, p) {
  if (step === 'download') {
    const parts = [];
    if (p.total) parts.push(`${Math.min(p.done, p.total)}/${p.total}`);
    if (p.size) parts.push(p.size);
    return parts.join(' · ');
  }
  if ((step === 'install' || step === 'configure') && p.pkg && stepState(step, p) === 'current') return p.pkg;
  return '';
}

const PROG_HINTS = ['dpkg_locked', 'dpkg_interrupted', 'network', 'disk_full', 'interrupted', 'timeout', 'generic'];

function progResultHtml(p) {
  const r = p.result || { ok: p.stage === 'done' }; // saved by a version that left it out
  if (r.ok) {
    const lp = p.kind === 'livepatch';
    const tone = lp && r.outcome === 'none' ? 't-gray' : lp && (r.outcome === 'available' || r.outcome === 'pending' || r.outcome === 'unsupported') ? 't-amber' : 't-green';
    const icon = tone === 't-amber' ? 'warn' : tone === 't-gray' ? 'info' : 'check';
    const subKey = lp && r.outcome ? 'lp_out_' + r.outcome + '_sub' : '';
    const sub = p.kind === 'services'
      ? ((p.units && p.units.length) || p.count ? tf('prog_svc_back', { n: (p.units && p.units.length) || p.count }) : t('prog_svc_noreboot'))
      : p.kind === 'repair'
        ? (r.installed ? tf('prog_repair_deps_n', { n: r.installed }) : t('prog_repair_sub'))
        : (subKey && t(subKey) !== subKey ? t(subKey) : (r.installed ? tf('prog_new_deps', { n: r.installed }) : t('prog_no_errors')));
    return `<div class="tile prog-result mt-4 p-3.5" data-k="result">
      <div class="flex items-center gap-3"><span class="app-tile ${tone}">${tone === 't-amber' ? DLG_ICONS.warn : uiIcon(icon, '')}</span>
        <div class="min-w-0 flex-1"><b class="block text-[.92rem]">${esc(p.kind === 'repair' ? t('prog_repair_done') : p.kind === 'snaps' ? t('prog_snaps_done') : p.kind === 'services' ? t('prog_services_done') : lp ? lpOutcomeTitle(p) : tf('prog_done_n', { n: r.upgraded || 0 }))}</b>
        <small class="muted block text-[.76rem]">${esc(sub)}</small></div></div>
      ${r.reboot ? `<div class="mt-3 flex items-center gap-2.5 r-tile p-2.5" style="background:rgba(251,191,36,.14)">
        <span class="text-amber-500">${DLG_ICONS.warn.replace('<svg ', '<svg class="h-5 w-5 shrink-0" ')}</span>
        <span class="min-w-0 flex-1 text-[.8rem] font-semibold">${esc(t('prog_reboot_needed'))}</span>
        <button onclick="closeProgress();rebootHost()" class="btn btn-warn shrink-0 px-3 py-1.5 text-[.76rem]">${esc(t('reboot_btn'))}</button></div>` : ''}
    </div>`;
  }
  if (p.kind === 'services') {
    return `<div class="tile prog-result mt-4 p-3.5" data-k="result">
      <div class="flex items-center gap-3"><span class="app-tile t-red">${DLG_ICONS.warn}</span>
        <div class="min-w-0 flex-1"><b class="block text-[.92rem]">${esc(t('prog_title_svc_failed'))}</b>
        <small class="muted block text-[.76rem] leading-snug">${esc(t('prog_hint_svc'))}</small></div></div>
      ${r.error_line ? `<pre class="mt-2.5 max-h-40 overflow-auto whitespace-pre-wrap break-words r-box p-2 font-mono text-[.7rem]" style="background:var(--subtle-2)">${esc(r.error_line)}</pre>` : ''}
    </div>`;
  }
  const code = PROG_HINTS.includes(r.error_code) ? r.error_code : 'generic';
  return `<div class="tile prog-result mt-4 p-3.5" data-k="result">
    <div class="flex items-center gap-3"><span class="app-tile t-red">${DLG_ICONS.warn}</span>
      <div class="min-w-0 flex-1"><b class="block text-[.92rem]">${esc(t('prog_err_' + code))}</b>
      <small class="muted block text-[.76rem] leading-snug">${esc(t('prog_hint_' + code))}</small></div></div>
    ${r.error_line ? `<pre class="mt-2.5 max-h-40 overflow-auto whitespace-pre-wrap break-words r-box p-2 font-mono text-[.7rem]" style="background:var(--subtle-2)">${esc(r.error_line)}</pre>` : ''}
    ${r.failed && r.failed.length ? `<p class="muted mt-2 text-[.74rem]">${esc(t('prog_failed_pkgs'))} <span class="font-mono">${esc(r.failed.join(', '))}</span></p>` : ''}
    ${r.reboot ? `<p class="mt-2 text-[.76rem] font-semibold text-amber-500">${esc(t('prog_reboot_needed'))}</p>` : ''}
    <div class="mt-3 grid ${(code === 'dpkg_interrupted' || code === 'interrupted') ? 'grid-cols-2' : 'grid-cols-1'} gap-2">
      ${(code === 'dpkg_interrupted' || code === 'interrupted') ? `<button onclick="closeProgress();repairDpkg()" class="btn btn-danger py-2.5 text-[.8rem]" data-prog-repair>${esc(t('dpkg_repair_btn'))}</button>` : ''}
      <button onclick="openFixHelp((current.log || []).slice(-200).join('\\n'), 'update')" class="btn btn-soft gap-1.5 py-2.5 text-[.8rem]" data-prog-fix>${uiIcon('diagnose', 'h-4 w-4')}${esc(t('fix_btn'))}</button>
    </div>
  </div>`;
}

function renderProgress() {
  const p = current.progress;
  if (!progOpen || !p) return;
  let wrap = document.getElementById('progOverlay');
  if (!wrap) {
    wrap = document.createElement('div');
    wrap.id = 'progOverlay';
    wrap.className = 'dlg-overlay';
    wrap.addEventListener('click', e => { if (e.target === wrap) closeProgress(); });
    document.addEventListener('keydown', progKey, true);
    document.body.appendChild(wrap);
  }
  const active = !!p.active;
  const failed = p.stage === 'failed';
  const pct = failed ? p.percent : (p.stage === 'done' ? 100 : p.percent || 0);
  const svc = p.kind === 'services';
  const rep = p.kind === 'repair';
  const title = active
    ? (rep ? t('prog_title_repair')
      : p.kind === 'one' ? tf('prog_title_one', { pkg: p.target })
      : p.kind === 'security' ? t('prog_title_sec')
      : p.kind === 'auto' ? t('prog_title_auto')
      : p.kind === 'snaps' ? (p.target && p.target !== 'all snaps' ? tf('prog_title_snap', { name: p.target }) : t('prog_title_snaps'))
      : svc ? t('prog_title_services')
      : p.kind === 'livepatch' ? (p.target === 'enable' ? t('prog_title_lp_enable') : t('prog_title_lp_refresh'))
      : tf('prog_title_all', { n: p.count || 0 }))
    : (svc ? (failed ? t('prog_title_svc_failed') : t('prog_services_done'))
      : rep ? (failed ? t('prog_title_repair_failed') : t('prog_title_repair_done'))
      : failed ? t('prog_title_failed') : p.kind === 'livepatch' ? lpOutcomeTitle(p) : t('prog_title_done'));
  const elapsed = (p.finished_at || progNow()) - p.started_at;
  const steps = svc ? serviceStepsHtml(p) : rep ? repairStepsHtml(p) : PROG_STEPS.map(step => {
    const st = stepState(step, p);
    const det = stepDetail(step, p);
    return progStepLi(st, t('prog_step_' + step), det);
  }).join('');
  const log = (current.log || []).slice(-60).join('\n');
  // Build the dialog once and change only what differs (setHtml): replacing its
  // content on every poll restarted the spinner of the running step each second.
  let dlg = wrap.querySelector('[data-progress]');
  if (!dlg) {
    wrap.innerHTML = '<div class="dlg glass prog-panel !max-w-[440px]" role="dialog" aria-modal="true" aria-labelledby="progT" data-progress></div>';
    dlg = wrap.firstElementChild;
  }
  dlg.classList.toggle('active', active);
  dlg.classList.toggle('done', !active && !failed);
  const o = !active && p.result ? p.result.outcome : '';
  const headTone = failed ? 't-red' : active ? ((svc || rep) ? 't-amber' : 't-accent') : (o === 'none' ? 't-gray' : (o === 'available' || o === 'pending' || o === 'unsupported') ? 't-amber' : 't-green');
  const headIcon = rep ? uiIcon('wrench', '') : svc ? uiIcon('power', '') : (failed || headTone === 't-amber' ? DLG_ICONS.warn : headTone === 't-gray' ? uiIcon('info', '') : DLG_ICONS.update);
  const html = `
    <div class="flex items-center gap-3">
      <span class="app-tile ${headTone}">${headIcon}</span>
      <div class="min-w-0 flex-1"><h3 id="progT" class="text-[1.02rem] font-bold leading-snug">${esc(title)}</h3>
        <p class="muted text-[.74rem]"><span id="progElapsed" data-live></span>${!svc && !rep && p.size ? ' · ' + esc(tf('prog_download_size', { size: p.size })) : ''}</p></div>
      <button onclick="closeProgress()" class="round-btn sm" aria-label="${esc(t('close'))}">${uiIcon('close', 'rb-ic')}</button>
    </div>
    <div class="mt-4 flex items-center gap-3">
      <div class="bar flex-1 ${active && pct < 3 ? 'indet' : ''}"><i style="width:${pct}%;${failed ? 'background:var(--bad)' : ''}"></i></div>
      <b class="w-11 text-right font-mono text-[.84rem]" data-prog-pct>${pct}%</b>
    </div>
    <ol class="prog-steps mt-3.5">${steps}</ol>
    ${active && p.waiting ? `<p class="mt-2.5 text-[.76rem] font-semibold leading-snug text-amber-500" data-prog-wait>${esc(tf('prog_waiting_lock', { name: p.waiting }))}</p>` : ''}
    ${active ? '' : progResultHtml(p)}
    ${progShowLog ? `<pre class="term mt-3 max-h-52 overflow-auto whitespace-pre-wrap p-3 font-mono text-[11px] leading-relaxed text-slate-200" id="progLog">${esc(log || '—')}</pre>` : ''}
    <div class="mt-4 grid grid-cols-2 gap-2.5">
      <button onclick="progShowLog=!progShowLog;renderProgress()" class="btn btn-soft gap-1.5 py-2.5 text-[.84rem]">${uiIcon('terminal', 'h-4 w-4')}${esc(progShowLog ? t('prog_hide_log') : t('prog_show_log'))}</button>
      <button onclick="closeProgress()" class="btn ${active ? 'glass-ctl' : 'btn-accent'} py-2.5 text-[.84rem]">${esc(active ? t('prog_background') : t('close'))}</button>
    </div>
    ${active ? `<p class="faint mt-2.5 text-center text-[.7rem]">${esc(svc ? t('prog_bg_note_svc') : rep ? t('prog_bg_note_repair') : t('prog_bg_note'))}</p>` : ''}`;
  if (dlg._html !== html) {
    const oldLog = document.getElementById('progLog');
    const stick = !oldLog || oldLog.scrollTop + oldLog.clientHeight >= oldLog.scrollHeight - 24;
    const keep = oldLog ? oldLog.scrollTop : 0;
    setHtml(dlg, html);
    const lg = document.getElementById('progLog');
    if (lg) lg.scrollTop = stick ? lg.scrollHeight : keep;
  }
  const pe = document.getElementById('progElapsed');
  if (pe) pe.textContent = tf('prog_elapsed', { t: fmtElapsed(elapsed) });
  clearInterval(progTimer);
  progTimer = active ? setInterval(() => {
    const el = document.getElementById('progElapsed');
    if (el && current.progress) el.textContent = tf('prog_elapsed', { t: fmtElapsed(progNow() - current.progress.started_at) });
  }, 1000) : null;
}
