/* terminal.js — shell on the host in the browser (xterm.js, loaded on first
   open). The session starts as the machine's normal user. Root is a separate
   session and asks for the password again. Output: Server-Sent Events; keys /
   size: POST. Quick commands are only inserted (never run). */

let termState = { info: null, id: '', root: false, login: '', term: null, fit: null, es: null, seq: 0, ended: false, queue: '', sending: false, size: '' };

const TERM_QUICK = [
  { c: 'apt list --upgradable', k: 'tq_upgradable' },
  { c: 'dpkg --configure -a', k: 'tq_dpkg', root: true },
  { c: 'apt-get -f install -y', k: 'tq_fix', root: true },
  { c: 'df -h', k: 'tq_df' },
  { c: 'free -h', k: 'tq_free' },
  { c: 'uptime', k: 'tq_uptime' },
  { c: 'systemctl --failed --no-pager', k: 'tq_failed' },
  { c: 'journalctl -p err -b --no-pager | tail -40', k: 'tq_errors' },
  { c: 'docker ps --format "table {{.Names}}\\t{{.Status}}"', k: 'tq_docker' },
  { c: 'pro status', k: 'tq_pro' },
  { c: 'ip -br a', k: 'tq_ip' },
  { c: 'top -bn1 | head -20', k: 'tq_top' },
];

const TERM_KEYS = [
  { l: 'Esc', s: '\x1b' }, { l: 'Tab', s: '\t' }, { l: 'Ctrl+C', s: '\x03' }, { l: 'Ctrl+D', s: '\x04' }, { l: 'Ctrl+L', s: '\x0c' },
  { l: '↑', s: '\x1b[A', a: 'Up' }, { l: '↓', s: '\x1b[B', a: 'Down' }, { l: '←', s: '\x1b[D', a: 'Left' }, { l: '→', s: '\x1b[C', a: 'Right' },
  { l: '|', s: '|' }, { l: '~', s: '~' }, { l: '/', s: '/' }, { l: '-', s: '-' },
];

window.termEnabled = () => !!(termState.info && termState.info.enabled);

function loadScriptOnce(src) {
  return new Promise((res, rej) => {
    if (document.querySelector(`script[data-src="${src}"]`)) return res();
    const s = document.createElement('script');
    s.src = src; s.dataset.src = src; s.onload = res; s.onerror = rej;
    document.head.appendChild(s);
  });
}
async function loadXterm() {
  if (window.Terminal && window.FitAddon) return;
  const v = window.UU_VERSION || '';
  if (!document.querySelector('link[data-xterm]')) {
    const l = document.createElement('link');
    l.rel = 'stylesheet'; l.href = '/static/js/vendor/xterm/xterm.css?v=' + v; l.dataset.xterm = '1';
    document.head.appendChild(l);
  }
  await loadScriptOnce('/static/js/vendor/xterm/xterm.js?v=' + v);
  await loadScriptOnce('/static/js/vendor/xterm/addon-fit.js?v=' + v);
}

async function termLoadInfo() {
  try {
    const r = await apiFetch('/api/terminal');
    termState.info = r.ok ? await r.json() : { enabled: false, login: !!current.auth_enabled, error: 'forbidden' };
  } catch (e) { termState.info = termState.info || { enabled: false }; }
  return termState.info;
}

async function openTerminal(insert) {
  let scr = document.getElementById('termScreen');
  if (!scr) {
    scr = document.createElement('div');
    scr.id = 'termScreen';
    scr.className = 'term-screen';
    scr.setAttribute('role', 'dialog');
    scr.setAttribute('aria-modal', 'true');
    document.body.appendChild(scr);
  }
  scr.classList.add('open');
  termFitViewport();
  scr.innerHTML = `<div class="term-head">${termHead()}</div><div class="flex flex-1 items-center justify-center">${spinner()}</div>`;
  await termLoadInfo();
  renderTerminal();
  if (termState.info.enabled) await termStart(insert);
}

function termHead() {
  const host = termState.info ? termState.info.host : current.mode_code === 'host';
  const root = !!termState.root;
  const who = root ? 'ROOT' : (termState.login || (termState.info && termState.info.login_user) || t('term_user'));
  const hostName = host ? (current.host || '').split(/\s+[—–-]\s+/)[0] : t('term_container');
  const rootBtn = termState.id && termState.info && termState.info.enabled
    ? `<button onclick="termToggleRoot()" class="btn ${root ? 'btn-soft' : 'btn-warn'} shrink-0 px-2.5 py-2 text-[.74rem]" data-term-root>${esc(root ? t('term_drop_root') : t('term_as_root'))}</button>`
    : '';
  return `<button onclick="closeTerminal()" class="round-btn sm shrink-0" aria-label="${esc(t('close'))}">${uiIcon('back', 'rb-ic')}</button>
    <div class="min-w-0 flex-1"><h3 class="truncate text-[1rem] font-bold">${esc(t('term_title'))}</h3>
      <p class="muted flex items-center gap-1.5 text-[.7rem]"><span class="badge ${root ? 'b-bad' : 'b-ok'} !px-1.5 !py-0 !text-[.6rem]">${esc(who)}</span><span class="truncate">${esc(hostName)}</span></p></div>
    ${rootBtn}
    ${termState.info && termState.info.enabled ? `<button onclick="termAnalyze()" class="btn btn-soft shrink-0 gap-1.5 px-2.5 py-2 text-[.78rem]" data-term-fix>${uiIcon('diagnose', 'h-4 w-4')}<span>${esc(t('fix_btn'))}</span></button>` : ''}`;
}

function renderTerminal() {
  const scr = document.getElementById('termScreen');
  if (!scr) return;
  const i = termState.info || {};
  if (!i.enabled) { scr.innerHTML = `<div class="term-head">${termHead()}</div>${termOffHtml(i)}`; return; }
  scr.innerHTML = `
    <div class="term-head">${termHead()}</div>
    <div class="term-chips" data-term-chips>${TERM_QUICK.map((q, n) => `<button class="term-chip" onclick="termQuick(${n})" title="${esc(q.c)}"><b>${esc(t(q.k))}</b><code>${esc(q.c)}</code></button>`).join('')}</div>
    <div class="term-wrap"><div id="termView" class="term-view"></div>
      <div id="termEnded" class="term-ended hidden"><p>${esc(t('term_ended'))}</p><button class="btn btn-accent px-4 py-2 text-[.84rem]" onclick="termRestart()">${esc(t('term_new'))}</button></div></div>
    <div id="termSuggest" class="term-suggest hidden" data-term-suggest></div>
    <div class="term-keys" data-term-keys><button class="term-key" onpointerdown="event.preventDefault()" onclick="termPaste()" aria-label="${esc(t('term_paste'))}">${esc(t('term_paste'))}</button>${TERM_KEYS.map((k, n) => `<button class="term-key" onpointerdown="event.preventDefault()" onclick="termKey(${n})" aria-label="${esc(k.a || k.l)}">${esc(k.l)}</button>`).join('')}</div>`;
}

function termOffHtml(i) {
  if (!i.login) {
    return `<div class="mx-auto w-full max-w-md p-4"><div class="glass p-4">
      <div class="flex items-center gap-3"><span class="app-tile t-red">${DLG_ICONS.lock}</span><b class="text-[.95rem]">${esc(t('term_need_login'))}</b></div>
      <p class="muted mt-2.5 text-[.82rem] leading-relaxed">${esc(t('term_need_login_sub'))}</p>
      <button class="btn btn-accent mt-3 w-full py-2.5 text-[.86rem]" onclick="closeTerminal();openSettingsPage('security')">${esc(t('pw_change_now'))}</button></div></div>`;
  }
  return `<div class="mx-auto w-full max-w-md overflow-y-auto p-4"><div class="glass p-4">
    <div class="flex items-center gap-3"><span class="app-tile t-amber">${uiIcon('terminal', '')}</span>
      <div class="min-w-0 flex-1"><b class="block text-[.95rem]">${esc(t('term_off_title'))}</b><small class="muted text-[.74rem]">${esc(t('term_off_sub'))}</small></div></div>
    <ul class="mt-3 space-y-1.5 text-[.8rem] leading-relaxed">
      <li class="flex gap-2"><span class="text-amber-500">${DLG_ICONS.warn.replace('<svg ', '<svg class="mt-0.5 h-4 w-4 shrink-0" ')}</span><span>${esc(t('term_warn_1'))}</span></li>
      <li class="flex gap-2"><span class="text-amber-500">${DLG_ICONS.warn.replace('<svg ', '<svg class="mt-0.5 h-4 w-4 shrink-0" ')}</span><span>${esc(t('term_warn_4'))}</span></li>
      <li class="flex gap-2"><span class="text-amber-500">${DLG_ICONS.warn.replace('<svg ', '<svg class="mt-0.5 h-4 w-4 shrink-0" ')}</span><span>${esc(t('term_warn_2'))}</span></li>
      <li class="flex gap-2"><span class="text-emerald-500">${uiIcon('check', 'mt-0.5 h-4 w-4 shrink-0')}</span><span>${esc(t('term_warn_3'))}</span></li>
    </ul>
    <label class="mt-3.5 block text-[.76rem] font-semibold muted" for="termPw">${esc(t('term_pw'))}</label>
    <input id="termPw" type="password" autocomplete="current-password" class="field mt-1.5 w-full" onkeydown="if(event.key==='Enter')termEnable(true)">
    <button class="btn btn-warn mt-3 w-full py-2.5 text-[.86rem]" onclick="termEnable(true)" data-term-enable>${esc(t('term_enable'))}</button>
  </div></div>`;
}

async function termEnable(on) {
  const pw = document.getElementById('termPw');
  const r = await apiFetch('/api/terminal/enable', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ enabled: on, password: pw ? pw.value : '' }) });
  const j = await r.json().catch(() => ({}));
  if (!j.ok) { toastAuth(j); return; }
  showToast(t(on ? 'term_enabled_toast' : 'term_disabled_toast'));
  await termLoadInfo();
  if (document.getElementById('termScreen') && document.getElementById('termScreen').classList.contains('open')) {
    renderTerminal();
    if (on) await termStart();
  }
  if (typeof renderSettings === 'function' && isSettingsOpen()) renderSettings();
}

async function termStart(insert, opts) {
  opts = opts || {};
  try { await loadXterm(); } catch (e) { showToast(t('term_load_failed')); return; }
  const view = document.getElementById('termView');
  if (!view) return;
  const light = document.documentElement.classList.contains('light');
  const term = new window.Terminal({
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace', fontSize: window.innerWidth < 500 ? 12 : 13,
    cursorBlink: true, scrollback: 5000, convertEol: false, allowProposedApi: false,
    theme: { background: '#0b1020', foreground: '#e2e8f0', cursor: '#38bdf8', selectionBackground: 'rgba(56,189,248,.35)' },
  });
  void light;
  const fit = new window.FitAddon.FitAddon();
  term.loadAddon(fit);
  term.open(view);
  try { fit.fit(); } catch (e) { /* hidden */ }
  requestAnimationFrame(() => { try { fit.fit(); } catch (e) { /* layout */ } });
  termEnableTouch(view, term);
  termState.term = term; termState.fit = fit; termState.ended = false;
  term.onData(d => termSend(d));
  tsReset();
  term.onWriteParsed(() => tsScreen());
  term.onResize(() => termSendSize());
  termState._ro = new ResizeObserver(() => { try { fit.fit(); } catch (e) { /* ignore */ } });
  termState._ro.observe(view);
  // Reuse this tab's shell after a reload / reopen. A new session is the user,
  // unless this call already asked for root and sent the password.
  let id = opts.forceNew ? '' : (sessionStorage.getItem('uu_term_id') || '');
  if (id && !(termState.info.sessions || []).some(s => s.id === id)) id = '';
  if (!id) {
    let root = !!opts.root, password = opts.password || '';
    let j = {};
    for (;;) {
      const r = await apiFetch('/api/terminal/open', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ cols: term.cols, rows: term.rows, root, password }) });
      j = await r.json().catch(() => ({}));
      if (j.ok) break;
      if (j.error === 'no_user' && !root) {
        const pw = await uiPassword({ title: t('term_root_q'), message: t('err_no_user'), confirm: t('term_as_root') });
        if (!pw) { term.writeln('\r\n' + t('err_no_user')); return; }
        root = true; password = pw;
        continue;
      }
      // Signed in from Home OS: any shell needs the password.
      if (!root && (j.error === 'password_required' || j.error === 'wrong_password')) {
        if (password) toastAuth(j);
        password = await uiPassword({ title: t('ask_password'), message: t('term_homeos_msg'), confirm: t('continue_btn') });
        if (termState.term !== term) return; // closed meanwhile
        if (password) continue;
        termEnded();
        return;
      }
      toastAuth(j);
      term.writeln('\r\n' + t(j.error === 'too_many' ? 'term_too_many' : 'term_start_failed') + (j.detail && j.error === 'start_failed' ? ' (' + j.detail + ')' : ''));
      return;
    }
    id = j.id;
    sessionStorage.setItem('uu_term_id', id);
    termState.seq = 0;
    termState.root = !!j.root;
    termState.login = j.login || '';
  } else {
    const s = (termState.info.sessions || []).find(x => x.id === id) || {};
    termState.root = !!s.root;
    termState.login = s.login || '';
  }
  termState.id = id;
  const head = document.querySelector('#termScreen .term-head');
  if (head) head.innerHTML = termHead();
  termConnect(0);
  termSendSize();
  term.focus();
  if (insert) termInsertText(insert);
}

function termConnect(from) {
  if (termState.es) termState.es.close();
  const es = new EventSource('/api/terminal/stream?id=' + encodeURIComponent(termState.id) + '&from=' + (from || 0));
  termState.es = es;
  es.addEventListener('o', e => {
    const bin = atob(e.data);
    const u = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) u[i] = bin.charCodeAt(i);
    if (termState.term) termState.term.write(u);
    termState.seq = +e.lastEventId || termState.seq;
  });
  es.addEventListener('x', () => { es.close(); termEnded(); });
  es.onerror = () => {
    if (es.readyState === EventSource.CLOSED && !termState.ended) {
      // Shell gone (server restarted) or not allowed any more.
      termEnded();
    }
  };
}

function termEnded() {
  termState.ended = true;
  sessionStorage.removeItem('uu_term_id');
  const el = document.getElementById('termEnded');
  if (el) el.classList.remove('hidden');
}

async function termRestart() {
  termTeardown(false);
  sessionStorage.removeItem('uu_term_id');
  termState.root = false;
  termState.login = '';
  await termLoadInfo();
  renderTerminal();
  if (termState.info.enabled) await termStart(null, { forceNew: true });
}

async function termToggleRoot() {
  const want = !termState.root;
  let password = '';
  if (want) {
    password = await uiPassword({ title: t('term_root_q'), message: t('term_root_msg'), confirm: t('term_as_root') });
    if (!password) return;
  }
  termTeardown(true);
  sessionStorage.removeItem('uu_term_id');
  await termLoadInfo();
  renderTerminal();
  if (termState.info && termState.info.enabled) await termStart(null, { root: want, password, forceNew: true });
}

function termSend(d) {
  if (!termState.id || termState.ended) return;
  termState.queue += d;
  if (typeof tsTrack === 'function') tsTrack(d);
  termFlush();
}
async function termFlush() {
  if (termState.sending || !termState.queue) return;
  termState.sending = true;
  const data = termState.queue; termState.queue = '';
  try {
    const r = await apiFetch('/api/terminal/input', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ id: termState.id, data }) });
    if (r.status === 404 || r.status === 410) termEnded();
  } catch (e) { /* network: the key is lost, like a dropped SSH packet */ }
  termState.sending = false;
  if (termState.queue) termFlush();
}
function termSendSize() {
  const term = termState.term;
  if (!term || !termState.id) return;
  const sz = term.cols + 'x' + term.rows;
  if (sz === termState.size) return;
  termState.size = sz;
  apiFetch('/api/terminal/input', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ id: termState.id, cols: term.cols, rows: term.rows }) }).catch(() => {});
}

function termKey(n) { const k = TERM_KEYS[n]; if (k) termSend(k.s); if (termState.term) termState.term.focus(); }

// iOS delivers touches to the xterm canvas, which sits on top of the scroller,
// so a finger never moves the buffer. Scroll that scroller ourselves, and
// focus on a tap so the keyboard can open.
function termEnableTouch(view, term) {
  let y = 0, moved = false;
  view.addEventListener('touchstart', (e) => {
    if (!e.touches || e.touches.length !== 1) return;
    y = e.touches[0].clientY;
    moved = false;
  }, { passive: true });
  view.addEventListener('touchmove', (e) => {
    if (!e.touches || e.touches.length !== 1) return;
    const ny = e.touches[0].clientY;
    const dy = y - ny;
    y = ny;
    if (Math.abs(dy) < 1) return;
    moved = true;
    const vp = view.querySelector('.xterm-viewport');
    if (vp) vp.scrollTop += dy;
    e.preventDefault();
  }, { passive: false });
  view.addEventListener('touchend', () => { if (!moved) term.focus(); });
}

function termApplyPaste(text) {
  text = String(text || '').replace(/\r\n/g, '\n').replace(/\n+$/, '');
  if (!text || !termState.term || termState.ended) return;
  if (typeof termState.term.paste === 'function') termState.term.paste(text);
  else termSend(text);
  termState.term.focus();
}

function termIsIOS() {
  return /iP(hone|ad|od)/.test(navigator.userAgent || '') || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
}

// iOS shows its own Paste button for clipboard.readText() and only then lets
// the page continue. Open the box immediately so that button is not a first step.
function termPaste() {
  if (!termState.term || termState.ended) return;
  if (!termIsIOS()) {
    const read = navigator.clipboard && navigator.clipboard.readText;
    if (read) {
      Promise.resolve().then(() => read.call(navigator.clipboard)).then(text => {
        if (text && String(text).trim()) termApplyPaste(text);
        else termPasteBox();
      }, termPasteBox);
      return;
    }
  }
  termPasteBox();
}

function termPasteBox() {
  if (document.getElementById('termPasteBox')) return;
  const sheet = uiSheet(`<div class="flex items-center gap-3"><span class="app-tile t-gray">${uiIcon('terminal', '')}</span>
      <h3 class="min-w-0 flex-1 truncate text-[1.02rem] font-bold">${esc(t('term_paste_title'))}</h3>
      <button data-close class="round-btn sm" aria-label="${esc(t('close'))}">${uiIcon('close', 'rb-ic')}</button></div>
    <p class="muted mt-3 text-[.78rem] leading-relaxed">${esc(t('term_paste_hint'))}</p>
    <textarea id="termPasteBox" class="field term-paste mt-3 w-full font-mono text-[.8rem]" rows="3" placeholder="${esc(t('term_paste_ph'))}" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" enterkeyhint="done"></textarea>
    <button id="termPasteGo" class="btn btn-accent mt-3 h-12 w-full text-[.86rem]">${esc(t('term_paste_go'))}</button>`, 'hostcard');
  const box = sheet.el.querySelector('#termPasteBox');
  const go = sheet.el.querySelector('#termPasteGo');
  const unbind = bindSheetKeyboard(sheet.el);
  const mo = new MutationObserver(() => {
    if (!sheet.el.isConnected) { unbind(); mo.disconnect(); }
  });
  mo.observe(document.body, { childList: true });
  if (go) go.onclick = () => {
    const v = box ? box.value : '';
    if (!v.trim()) { showToast(t('term_paste_empty')); return; }
    sheet.close();
    termApplyPaste(v);
  };
  if (box) setTimeout(() => box.focus(), 60);
}

// Keep a dialog in the visible area. iOS leaves position:fixed centred on the
// full screen, so the card sits in the gap above the keyboard.
function bindSheetKeyboard(wrap) {
  const vv = window.visualViewport;
  if (!vv) return () => {};
  const apply = () => {
    const covered = Math.max(0, window.innerHeight - vv.offsetTop - vv.height);
    if (covered > 40) {
      wrap.classList.add('kb');
      wrap.style.paddingBottom = (covered + 10) + 'px';
    } else {
      wrap.classList.remove('kb');
      wrap.style.paddingBottom = '';
    }
  };
  apply();
  vv.addEventListener('resize', apply);
  vv.addEventListener('scroll', apply);
  return () => {
    vv.removeEventListener('resize', apply);
    vv.removeEventListener('scroll', apply);
    wrap.classList.remove('kb');
    wrap.style.paddingBottom = '';
  };
}

function termQuick(n) {
  const q = TERM_QUICK[n];
  if (!q) return;
  termInsertText(q.root && !termState.root ? 'sudo ' + q.c : q.c);
}
// Insert text at the prompt without Enter: the user checks it and runs it.
function termInsertText(cmd) {
  if (!termState.term) return;
  termSend('\x15' + cmd);   // Ctrl+U clears what was typed on the line first
  termState.term.focus();
}
window.termInsert = async function (cmd) {
  const scr = document.getElementById('termScreen');
  if (scr && scr.classList.contains('open') && termState.term && !termState.ended) { termInsertText(cmd); return; }
  await openTerminal(cmd);
};

// Last lines of the terminal for the fix assistant.
function termText(maxLines) {
  const term = termState.term;
  if (!term) return '';
  const b = term.buffer.active;
  const out = [];
  const end = b.baseY + b.cursorY;
  for (let i = Math.max(0, end - (maxLines || 200)); i <= end; i++) {
    const line = b.getLine(i);
    if (line) out.push(line.translateToString(true));
  }
  return out.join('\n');
}
function termAnalyze() { openFixHelp(termText(250), 'terminal'); }

function termTeardown(kill) {
  if (termState.es) { termState.es.close(); termState.es = null; }
  if (termState._ro) { termState._ro.disconnect(); termState._ro = null; }
  if (termState.term) { termState.term.dispose(); termState.term = null; }
  if (kill && termState.id) {
    apiFetch('/api/terminal/close', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ id: termState.id }) }).catch(() => {});
    sessionStorage.removeItem('uu_term_id');
  }
  termState.id = ''; termState.size = ''; termState.queue = ''; termState.root = false; termState.login = '';
}

// Closing keeps the shell running (reopen = same session) — like a tab.
function closeTerminal() {
  termTeardown(false);
  const scr = document.getElementById('termScreen');
  if (scr) { scr.classList.remove('open'); scr.innerHTML = ''; }
  termFitViewport();
}

/* iPhone: the on-screen keyboard does not shrink a position:fixed screen, it
   covers its bottom (suggestions + key bar). Size the screen to the visual
   viewport instead, so both bars sit right above the keyboard; while the
   keyboard is up the quick-command row is hidden to leave room for the shell. */
function termFitViewport() {
  const scr = document.getElementById('termScreen');
  const vv = window.visualViewport;
  if (!scr) return;
  if (!vv || !scr.classList.contains('open')) { scr.style.top = scr.style.height = ''; scr.classList.remove('kb'); return; }
  const kb = window.innerHeight - vv.height > 120;
  scr.classList.toggle('kb', kb);
  scr.style.top = Math.round(vv.offsetTop) + 'px';
  scr.style.height = Math.round(vv.height) + 'px';
  if (kb && termState.term) requestAnimationFrame(() => { try { termState.fit && termState.fit.fit(); termState.term.scrollToBottom(); } catch (e) { /* hidden */ } });
}
if (window.visualViewport) {
  window.visualViewport.addEventListener('resize', termFitViewport);
  window.visualViewport.addEventListener('scroll', termFitViewport);
}

/* ---------- Settings → Terminal ---------- */
EXTRA_TITLES.terminal = 'term_title';
EXTRA_ENTER.terminal = async function () { await termLoadInfo(); renderSettings(); };
EXTRA_PAGES.terminal = function () {
  const i = termState.info || {};
  const sessions = i.sessions || [];
  return `
    <div class="glass mt-2">
      ${i.enabled ? `<button class="row" onclick="closeSettings().then(()=>openTerminal())"><span class="app-tile t-gray">${uiIcon('terminal', '')}</span>
        <span class="min-w-0 flex-1"><b>${esc(t('term_open'))}</b><small>${esc(tf('term_sessions_n', { n: sessions.length }))}</small></span>${uiIcon('chevron', 'h-4 w-4 faint')}</button>` : ''}
      <div class="row"><span class="min-w-0 flex-1"><b>${esc(t('term_toggle'))}</b><small>${esc(i.enabled ? tf('term_on_by', { by: i.by || '—', at: i.at || '' }) : t('term_off_sub'))}</small></span>
        <button class="switch red ${i.enabled ? 'on' : ''}" role="switch" aria-checked="${!!i.enabled}" onclick="${i.enabled ? 'termDisableConfirm()' : 'closeSettings().then(()=>openTerminal())'}" data-term-switch></button></div>
    </div>
    <p class="faint mt-2 px-2 text-[.72rem] leading-relaxed">${esc(t('term_settings_note'))}</p>`;
};
async function termDisableConfirm() {
  const ok = await uiConfirm({ title: t('term_disable_q'), will: [t('term_disable_will_1')], confirm: t('term_disable'), tone: 'warn', icon: 'power' });
  if (ok) await termEnable(false);
}
