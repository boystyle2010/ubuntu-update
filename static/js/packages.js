/* packages.js — "All packages" (every installed package, not only the ones
   with updates) and per-package changelogs shown before an update
   (plan v0.6.0 item 5). */
let installed = { list: null, loading: false, error: false, shown: 150, total_kib: 0 };

async function loadInstalled(force) {
  if (installed.loading) return;
  installed.loading = true;
  installed.error = false;
  if (filter === 'installed') renderList();
  try {
    const r = await apiFetch('/api/packages/installed' + (force ? '?refresh=1' : ''));
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error();
    installed.list = d.packages || [];
    installed.total_kib = d.total_kib || 0;
  } catch { installed.error = true; }
  installed.loading = false;
  if (filter === 'installed') renderList();
}

function fmtKiB(k) {
  if (!k) return '';
  if (k >= 1048576) return (k / 1048576).toFixed(1) + ' GB';
  if (k >= 1024) return (k / 1024).toFixed(1) + ' MB';
  return k + ' KB';
}

function pkgIconHtml(name, size) {
  const sz = size || 'h-11 w-11';
  const svg = appIconSvg(name);
  return svg
    ? `<span class="r-icon block ${sz} shrink-0 overflow-hidden shadow-sm">${svg.replace('<svg ', '<svg style="width:100%;height:100%;display:block" ')}</span>`
    : `<div class="r-icon flex ${sz} shrink-0 items-center justify-center text-[1.05rem] font-bold text-white shadow-sm" style="background:${gradFor(name)}">${esc(name[0].toUpperCase())}</div>`;
}

function renderInstalledList(q) {
  const list = document.getElementById('list');
  if (!installed.list) {
    list.innerHTML = `<div class="px-5 py-11 text-center">${installed.error
      ? `<div class="text-[.95rem] font-bold">${esc(t('inst_load_failed'))}</div><button onclick="loadInstalled(true)" class="btn btn-soft mt-3 px-4 py-2 text-[.8rem]">${esc(t('retry'))}</button>`
      : `<div class="accent-text mx-auto w-fit">${spinner()}</div><div class="muted mt-2 text-[.8rem]">${esc(t('inst_loading'))}</div>`}</div>`;
    return;
  }
  const upd = {};
  (current.packages || []).forEach(p => { upd[p.name] = p; });
  const held = new Set(current.held || []);
  const terms = q.split(/\s+/).filter(Boolean);
  const all = installed.list.filter(p => terms.every(w => p.name.includes(w) || (p.summary || '').toLowerCase().includes(w)));
  // Packages with an update first, then held, then by name.
  all.sort((a, b) => (!!upd[b.name] - !!upd[a.name]) || (held.has(b.name) - held.has(a.name)) || (a.name < b.name ? -1 : 1));
  const shown = all.slice(0, installed.shown);
  if (!shown.length) {
    list.innerHTML = `<div class="px-5 py-11 text-center"><div class="text-[.95rem] font-bold">${esc(t('no_match_installed'))}</div></div>`;
    return;
  }
  list.innerHTML = `<div class="divide">` + shown.map(p => {
    const u = upd[p.name];
    const h = held.has(p.name);
    return `<button class="flex w-full items-center gap-3 px-4 py-3 text-left" onclick="openPkgInfo('${esc(p.name)}')" data-inst-pkg="${esc(p.name)}">
      ${pkgIconHtml(p.name, 'h-10 w-10')}
      <span class="min-w-0 flex-1">
        <span class="flex items-center gap-1.5"><b class="truncate text-[.9rem]">${esc(p.name)}</b>
          ${u ? `<span class="badge b-accent">${esc(t('has_update_badge'))}</span>` : ''}${u && u.security ? `<span class="badge b-bad">${esc(t('security_badge'))}</span>` : ''}
          ${h ? `<span class="badge b-warn">${esc(t('held_badge'))}</span>` : ''}</span>
        <span class="muted mt-0.5 block truncate text-[.74rem]">${esc(p.summary || '')}</span>
        <span class="faint mt-0.5 block truncate font-mono text-[.68rem]">${esc(p.version)}${u ? ` → ${esc(u.new)}` : ''}${p.size ? ' · ' + esc(fmtKiB(p.size)) : ''}</span>
      </span>
      <span class="chev">${uiIcon('chevron', 'h-5 w-5')}</span>
    </button>`;
  }).join('') + `</div>` + (all.length > shown.length
    ? `<div class="p-3"><button onclick="installed.shown+=300;renderList()" class="btn btn-soft w-full py-2.5 text-[.8rem]">${esc(tf('show_more_n', { n: all.length - shown.length }))}</button></div>` : '');
}

function openPkgInfo(name) {
  const p = (installed.list || []).find(x => x.name === name) || { name };
  const u = (current.packages || []).find(x => x.name === name);
  const h = (current.held || []).includes(name);
  const busy = current.updating;
  const rows = [
    [t('pkg_version'), p.version || (u && u.current)], u ? [t('pkg_new_version'), u.new] : null,
    [t('pkg_size'), fmtKiB(p.size)], [t('pkg_section'), p.section], [t('pkg_arch'), p.arch],
    [t('pkg_reason'), p.auto ? t('pkg_auto') : t('pkg_manual'), 1],
  ].filter(r => r && r[1]);
  const sh = uiSheet(`
    <div class="flex items-center gap-3">${pkgIconHtml(name, 'h-12 w-12')}
      <div class="min-w-0 flex-1"><h3 class="truncate text-[1.05rem] font-bold">${esc(name)}</h3>
        <p class="muted text-[.78rem] leading-snug">${esc(p.summary || '')}</p></div>
      <button data-close class="btn glass-ctl icon-btn !h-9 !w-9" aria-label="${esc(t('close'))}">${uiIcon('close', 'h-4 w-4')}</button></div>
    <div class="tile mt-4">${rows.map(r => `<div class="row !py-2"><span class="muted w-28 shrink-0 text-[.78rem]">${esc(r[0])}</span><span class="min-w-0 flex-1 truncate text-right ${r[2] ? '' : 'font-mono'} text-[.78rem] font-semibold">${esc(r[1])}</span></div>`).join('')}</div>
    <div class="mt-4 grid grid-cols-2 gap-2.5">
      ${h ? `<button data-act="unhold" ${busy ? 'disabled' : ''} class="btn btn-soft py-2.5 text-[.84rem]">${esc(t('unhold'))}</button>`
          : `<button data-act="hold" ${busy ? 'disabled' : ''} class="btn btn-soft py-2.5 text-[.84rem]">${esc(t('hold'))}</button>`}
      ${u ? `<button data-act="update" ${busy || h ? 'disabled' : ''} class="btn btn-accent py-2.5 text-[.84rem]">${esc(t('update'))}</button>`
          : `<button data-close class="btn glass-ctl py-2.5 text-[.84rem]">${esc(t('close'))}</button>`}
    </div>
    ${h && u ? `<p class="faint mt-2 text-center text-[.72rem]">${esc(t('held_no_update'))}</p>` : ''}
    <p class="muted mt-4 text-left text-[.68rem] font-bold uppercase tracking-wider">${esc(t(u ? 'cl_title' : 'cl_title_recent'))}</p>
    <div class="cl-box !mt-1" data-cl-info="${esc(name)}"></div>`);
  fillChangelog(sh.el.querySelector('[data-cl-info]'), name);
  sh.el.addEventListener('click', e => {
    const a = e.target.closest('[data-act]');
    if (!a) return;
    sh.close();
    if (a.dataset.act === 'hold') holdPkg(name);
    if (a.dataset.act === 'unhold') unholdPkg(name);
    if (a.dataset.act === 'update') upgradeOne(name);
  });
}

/* ---------- changelog ---------- */
const clCache = {};
async function fetchChangelog(pkg) {
  if (clCache[pkg]) return clCache[pkg];
  const r = await apiFetch('/api/changelog/' + encodeURIComponent(pkg));
  const d = await r.json().catch(() => ({}));
  if (!r.ok || !d.ok) throw new Error(d.error || 'failed');
  clCache[pkg] = d;
  return d;
}

function changelogHtml(d) {
  const cves = (d.cves || []).slice(0, 12).map(c => {
    const href = c.startsWith('USN') ? 'https://ubuntu.com/security/notices/' + c : 'https://ubuntu.com/security/' + c;
    return `<a class="badge b-bad cve" href="${href}" target="_blank" rel="noopener noreferrer">${esc(c)}</a>`;
  }).join('');
  if (!d.entries || !d.entries.length) return `<p class="muted text-[.76rem]">${esc(t('cl_empty'))}</p>`;
  return (cves ? `<div class="mb-1">${cves}</div>` : '') + d.entries.map(e => `<div class="cl-entry">
    <div class="flex items-center justify-between gap-2"><b class="truncate font-mono text-[.76rem]">${esc(e.version)}</b><span class="faint shrink-0 text-[.66rem]">${esc((e.date || '').replace(/\s[+-]\d{4}$/, ''))}</span></div>
    <ul>${e.lines.map(l => `<li>${esc(l)}</li>`).join('')}</ul></div>`).join('');
}

async function fillChangelog(el, pkg) {
  if (!el || el.dataset.loaded) return;
  el.dataset.loaded = '1';
  el.innerHTML = `<p class="muted flex items-center gap-2 text-[.76rem]">${spinner().replace('h-4 w-4', 'h-3.5 w-3.5')} ${esc(t('cl_loading'))}</p>`;
  try { el.innerHTML = changelogHtml(await fetchChangelog(pkg)); }
  catch { el.innerHTML = `<p class="muted text-[.76rem]">${esc(t('cl_unavailable'))}</p>`; }
}

// Confirm content for one package: its changelog, loaded when the dialog opens.
function changelogOne(pkg) {
  return {
    html: `<p class="muted mt-3 text-left text-[.68rem] font-bold uppercase tracking-wider">${esc(t('cl_title'))}</p><div class="cl-box !mt-1" data-cl-one="${esc(pkg)}"></div>`,
    onOpen: w => fillChangelog(w.querySelector('[data-cl-one]'), pkg),
  };
}

// Confirm content for several packages: one row each, changelog on tap.
function changelogMany(pkgs) {
  const list = pkgs.slice(0, 80);
  return {
    html: `<p class="muted mt-3 text-left text-[.68rem] font-bold uppercase tracking-wider">${esc(t('cl_title_many'))}</p>
      <div class="cl-box !mt-1 !p-1.5">${list.map(p => `<details class="cl-pkg" data-cl-pkg="${esc(p.name)}">
        <summary><span class="min-w-0 flex-1 truncate font-semibold">${esc(p.name)}</span>
          ${p.security ? `<span class="badge b-bad">${esc(t('security_badge'))}</span>` : ''}
          <span class="faint shrink-0 font-mono text-[.66rem]">${esc(p.new)}</span><span class="chev">${uiIcon('chevron', 'h-4 w-4')}</span></summary>
        <div class="px-1.5 pb-2" data-cl-body></div></details>`).join('')}
        ${pkgs.length > list.length ? `<p class="faint px-2 py-1.5 text-[.72rem]">${esc(tf('cl_more', { n: pkgs.length - list.length }))}</p>` : ''}</div>`,
    onOpen: w => w.querySelectorAll('[data-cl-pkg]').forEach(d => d.addEventListener('toggle', () => {
      if (d.open) fillChangelog(d.querySelector('[data-cl-body]'), d.dataset.clPkg);
    })),
  };
}
