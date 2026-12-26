/* ui.js — shared helpers: escaping, CSRF fetch, toast, glass dialogs (replace
   window.confirm everywhere) and the 6-cell OTP input. Used by the dashboard
   and the login page. */

function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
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
  const r = await fetch(url, Object.assign({}, options, { headers, credentials: 'same-origin' }));
  if (r.status === 401 && !url.startsWith('/api/login')) {
    window.location.replace('/login');
    throw new Error('Unauthorized');
  }
  return r;
}

/* setHtml(el, html): change only what differs. Replacing the whole content on
   every status poll restarted the spinners and bars inside, and dropped the
   keyboard focus. data-live = the element's content and style belong to a
   script; data-k = a new value means a new element (its animation plays). */
function setHtml(el, html) {
  if (el._html === html) return;
  const tpl = document.createElement('template');
  tpl.innerHTML = html;
  morphChildren(el, tpl.content);
  el._html = html;
}
function morphChildren(from, to) {
  const old = [...from.childNodes], next = [...to.childNodes];
  next.forEach((n, i) => {
    const o = old[i];
    if (!o) { from.appendChild(n); return; }
    const element = n.nodeType === 1;
    if (o.nodeType !== n.nodeType || o.nodeName !== n.nodeName || (element && o.getAttribute('data-k') !== n.getAttribute('data-k'))) { o.replaceWith(n); return; }
    if (!element) { if (o.nodeValue !== n.nodeValue) o.nodeValue = n.nodeValue; return; }
    if (n.hasAttribute('data-live')) return;
    for (const a of [...o.attributes]) if (!n.hasAttribute(a.name)) o.removeAttribute(a.name);
    for (const a of n.attributes) if (o.getAttribute(a.name) !== a.value) o.setAttribute(a.name, a.value);
    morphChildren(o, n);
  });
  old.slice(next.length).forEach(n => n.remove());
}

/* fadeOut(el, done): play el's .closing animation, then call done. The end of the
   animation decides, not a fixed time: a busy phone would cut it short. */
function fadeOut(el, done) {
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) { done(); return; }
  let timer = 0;
  const end = e => {
    if (e && e.target !== el) return; // something inside ended
    clearTimeout(timer);
    el.removeEventListener('animationend', end);
    done();
  };
  el.addEventListener('animationend', end);
  timer = setTimeout(end, 600); // hidden page: no animation events
  el.classList.add('closing');
}

/* closeOverlay(wrap): let a dialog fade out, then remove it. It gives up its ids
   at once, so the same dialog can be opened again right away. */
function closeOverlay(wrap) {
  if (!wrap || wrap.classList.contains('closing')) return;
  fadeOut(wrap, () => wrap.remove());
  [wrap, ...wrap.querySelectorAll('[id]')].forEach(el => { if (!el.closest('svg')) el.removeAttribute('id'); });
}
// Keys go to the dialog on top only: Escape used to close every open one.
function isTopOverlay(wrap) {
  const all = document.querySelectorAll('.dlg-overlay:not(.closing)');
  return all[all.length - 1] === wrap;
}

let _toastTimer = null;
function showToast(msg, onClick) {
  const el = document.getElementById('toast');
  if (!el) return;
  el.textContent = msg;
  el.classList.add('show');
  el.classList.toggle('click', !!onClick);
  el.onclick = onClick ? () => { el.classList.remove('show'); onClick(); } : null;
  clearTimeout(_toastTimer);
  _toastTimer = setTimeout(() => el.classList.remove('show'), 2800);
}

const DLG_ICONS = {
  warn: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/><path d="M12 9v4M12 17h.01"/></svg>',
  update: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="m7 10 5 5 5-5"/><path d="M5 21h14"/></svg>',
  lock: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>',
  trash: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>',
  power: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v10"/><path d="M18.4 6.6a9 9 0 1 1-12.8 0"/></svg>',
  pause: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M9 5v14M15 5v14"/></svg>',
  logout: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5M21 12H9"/></svg>',
  info: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/></svg>'
};

/* uiConfirm({title, message, will: [...], confirm, cancel, tone: accent|danger|warn|ok, icon})
   → Promise<boolean>. "will" = the "This will…" list shown before any risky action. */
function uiConfirm(o) {
  return new Promise(resolve => {
    const tone = o.tone || 'accent';
    const toneBg = { accent: 'var(--accent-soft)', danger: 'rgba(251,113,133,.16)', warn: 'rgba(251,191,36,.18)', ok: 'rgba(52,211,153,.16)' }[tone];
    const toneFg = { accent: 'var(--accent-ink)', danger: '#f43f5e', warn: '#f59e0b', ok: '#10b981' }[tone];
    const btnCls = { accent: 'btn-accent', danger: 'btn-danger', warn: 'btn-warn', ok: 'btn-ok' }[tone];
    const wrap = document.createElement('div');
    wrap.className = 'dlg-overlay';
    wrap.innerHTML = `<div class="dlg glass ${tone === 'danger' ? 'danger' : ''}" role="alertdialog" aria-modal="true" aria-labelledby="dlgT">
      <div class="dlg-icon" style="background:${toneBg};color:${toneFg}">${DLG_ICONS[o.icon || 'info'] || DLG_ICONS.info}</div>
      <h3 id="dlgT" class="text-center text-[1.06rem] font-bold leading-snug">${esc(o.title)}</h3>
      ${o.message ? `<p class="muted mt-1.5 text-center text-[.84rem] leading-relaxed">${esc(o.message)}</p>` : ''}
      ${o.will && o.will.length ? `<div class="dlg-will"><p class="muted mb-1 text-[.68rem] font-bold uppercase tracking-wider">${esc(typeof t === 'function' ? t('will_do') : 'This will')}</p><ul>${o.will.map(w => `<li><span>${esc(w)}</span></li>`).join('')}</ul></div>` : ''}
      ${o.html || ''}
      <div class="mt-5 grid grid-cols-2 gap-2.5">
        <button data-act="no" class="btn btn-soft py-3 text-[.9rem]">${esc(o.cancel || (typeof t === 'function' ? t('cancel') : 'Cancel'))}</button>
        <button data-act="yes" class="btn ${btnCls} py-3 text-[.9rem]">${esc(o.confirm || 'OK')}</button>
      </div>
    </div>`;
    const done = v => { closeOverlay(wrap); document.removeEventListener('keydown', onKey, true); resolve(v); };
    const onKey = e => {
      if (!isTopOverlay(wrap)) return;
      if (e.key === 'Escape') { e.stopPropagation(); done(false); }
      // On a focused control Enter means that control (Cancel, a changelog row).
      if (e.key === 'Enter' && !(e.target && e.target.closest && e.target.closest('summary, button, a[href]'))) { e.preventDefault(); done(true); }
    };
    wrap.addEventListener('click', e => {
      if (e.target.closest('a[href]')) return;
      const a = e.target.closest('[data-act]');
      if (a) done(a.dataset.act === 'yes');
      else if (e.target === wrap) done(false);
    });
    document.addEventListener('keydown', onKey, true);
    document.body.appendChild(wrap);
    if (o.onOpen) o.onOpen(wrap);
    setTimeout(() => { const b = wrap.querySelector('[data-act="yes"]'); if (b) b.focus(); }, 30);
  });
}

/* uiPassword({title, message, confirm, cancel}) → Promise<string|null>.
   The field is read before the dialog is removed (uiConfirm drops the DOM
   before resolve, so a password inside it would already be gone). */
function uiPassword(o) {
  return new Promise(resolve => {
    const wrap = document.createElement('div');
    wrap.className = 'dlg-overlay';
    wrap.innerHTML = `<div class="dlg glass" role="dialog" aria-modal="true" aria-labelledby="pwDlgT">
      <div class="dlg-icon" style="background:var(--accent-soft);color:var(--accent-ink)">${DLG_ICONS.lock}</div>
      <h3 id="pwDlgT" class="text-center text-[1.06rem] font-bold leading-snug">${esc(o.title || (typeof t === 'function' ? t('cur_pass') : 'Password'))}</h3>
      ${o.message ? `<p class="muted mt-1.5 text-center text-[.84rem] leading-relaxed">${esc(o.message)}</p>` : ''}
      <input data-pw type="password" autocomplete="current-password" class="field mt-4" placeholder="${esc(o.placeholder || (typeof t === 'function' ? t('cur_pass') : ''))}">
      <div class="mt-5 grid grid-cols-2 gap-2.5">
        <button data-act="no" class="btn btn-soft py-3 text-[.9rem]">${esc(o.cancel || (typeof t === 'function' ? t('cancel') : 'Cancel'))}</button>
        <button data-act="yes" class="btn btn-accent py-3 text-[.9rem]">${esc(o.confirm || 'OK')}</button>
      </div>
    </div>`;
    const done = v => { closeOverlay(wrap); document.removeEventListener('keydown', onKey, true); resolve(v); };
    const yes = () => {
      const inp = wrap.querySelector('[data-pw]');
      const v = (inp && inp.value) || '';
      if (!v) {
        showToast(typeof t === 'function' ? t('err_need_cur_pass') : 'Password required');
        if (inp) inp.focus();
        return;
      }
      done(v);
    };
    const onKey = e => {
      if (!isTopOverlay(wrap)) return;
      if (e.key === 'Escape') { e.stopPropagation(); done(null); }
      if (e.key === 'Enter' && !(e.target && e.target.closest && e.target.closest('button'))) { e.preventDefault(); e.stopPropagation(); yes(); }
    };
    wrap.addEventListener('click', e => {
      const a = e.target.closest('[data-act]');
      if (a) { if (a.dataset.act === 'yes') yes(); else done(null); }
      else if (e.target === wrap) done(null);
    });
    document.addEventListener('keydown', onKey, true);
    document.body.appendChild(wrap);
    setTimeout(() => { const i = wrap.querySelector('[data-pw]'); if (i) i.focus(); }, 30);
  });
}

/* postConfirmed(url, body, {message, confirm, keep}) → the reply, or null when
   the person closes the password dialog. The server says when it wants the
   password (password_required); a wrong one is asked again. keep = an object
   that remembers it while one form stays open (test, then save). */
async function postConfirmed(url, body, o) {
  o = o || {};
  let pw = (o.keep && o.keep.pw) || '';
  for (;;) {
    const r = await apiFetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(pw ? Object.assign({}, body, { current_password: pw }) : body) });
    const d = await r.json().catch(() => ({}));
    if (d.error !== 'password_required' && d.error !== 'wrong_password') {
      if (o.keep) o.keep.pw = pw;
      return Object.assign({}, d, { ok: r.ok && !!d.ok });
    }
    if (d.error === 'wrong_password') toastAuth(d);
    if (o.keep) o.keep.pw = '';
    pw = await uiPassword({ title: t('ask_password'), message: o.message || t('pw_msg_change'), confirm: o.confirm || t('continue_btn') });
    if (!pw) return null;
  }
}

function toastAuth(d) {
  const err = d && d.error;
  if (err === 'wrong_password') showToast(t('err_wrong_pass'));
  else if (err === 'locked') showToast(tf('err_locked', { s: d.retry_after || 300 }));
  else if (err === 'default_password') showToast(t('err_default_pw'));
  else if (err === 'blocked_host' || err === 'bad_endpoint') showToast(t('err_blocked_host'));
  else if (err === 'busy') showToast(t('busy_updating'));
  else if (err && t('err_' + err) !== 'err_' + err) showToast(t('err_' + err));
  else showToast(t('action_failed'));
}

/* otpInput(el, {onComplete}) renders 6 cells in el. Typing moves to the next
   cell, Backspace goes back, pasting "123 456" fills all cells, iOS "one-time
   code" autofill lands in the first cell and is spread out. Returns
   {value(), clear(), error(), focus()}. */
function otpInput(el, opts = {}) {
  el.classList.add('otp', 'mid');
  el.innerHTML = '';
  const cells = [];
  for (let i = 0; i < 6; i++) {
    if (i === 3) { const d = document.createElement('span'); d.className = 'otp-dash'; el.appendChild(d); }
    const c = document.createElement('input');
    c.type = 'text'; c.inputMode = 'numeric'; c.maxLength = i === 0 ? 6 : 1;
    c.autocomplete = i === 0 ? 'one-time-code' : 'off';
    c.setAttribute('aria-label', 'Digit ' + (i + 1));
    c.pattern = '[0-9]*';
    cells.push(c); el.appendChild(c);
  }
  const value = () => cells.map(c => c.value).join('');
  const sync = () => {
    cells.forEach(c => c.classList.toggle('filled', !!c.value));
    el.classList.remove('error');
    if (value().length === 6 && opts.onComplete) opts.onComplete(value());
  };
  const fill = (from, digits) => {
    let i = from;
    for (const d of digits) { if (i > 5) break; cells[i].value = d; i++; }
    cells[Math.min(i, 5)].focus();
    sync();
  };
  cells.forEach((c, i) => {
    c.addEventListener('input', () => {
      const digits = c.value.replace(/\D/g, '');
      if (digits.length > 1) { c.value = ''; fill(i, digits); return; }
      c.value = digits;
      if (digits && i < 5) cells[i + 1].focus();
      sync();
    });
    c.addEventListener('keydown', e => {
      if (e.key === 'Backspace' && !c.value && i > 0) { cells[i - 1].value = ''; cells[i - 1].focus(); sync(); e.preventDefault(); }
      if (e.key === 'ArrowLeft' && i > 0) cells[i - 1].focus();
      if (e.key === 'ArrowRight' && i < 5) cells[i + 1].focus();
    });
    c.addEventListener('paste', e => {
      const digits = (e.clipboardData || window.clipboardData).getData('text').replace(/\D/g, '');
      if (digits) { e.preventDefault(); fill(0, digits); }
    });
    c.addEventListener('focus', () => c.select());
  });
  return {
    value,
    clear() { cells.forEach(c => { c.value = ''; c.classList.remove('filled'); }); cells[0].focus(); },
    error() { el.classList.remove('error'); void el.offsetWidth; el.classList.add('error'); },
    focus() { (cells.find(c => !c.value) || cells[5]).focus(); }
  };
}

/* uiSheet(html) → a centred glass panel with free content; returns {el, close}. */
function uiSheet(html, cls) {
  const wrap = document.createElement('div');
  wrap.className = 'dlg-overlay';
  const card = cls === 'hostcard';
  if (card) wrap.classList.add('soft');
  wrap.innerHTML = card
    ? `<div class="dlg hostcard glass-card" role="dialog" aria-modal="true">${html}</div>`
    : `<div class="dlg glass ${cls || ''}" role="dialog" aria-modal="true">${html}</div>`;
  const close = () => { closeOverlay(wrap); document.removeEventListener('keydown', onKey, true); };
  const onKey = e => { if (e.key === 'Escape' && isTopOverlay(wrap)) { e.stopPropagation(); close(); } };
  wrap.addEventListener('click', e => { if (e.target === wrap || e.target.closest('[data-close]')) close(); });
  document.addEventListener('keydown', onKey, true);
  document.body.appendChild(wrap);
  return { el: wrap, close };
}

/* Background scroll lock while any dialog / sheet / Settings is open.
   iOS Safari ignores overflow:hidden on body for touch scrolling, so the page
   is pinned with position:fixed and the scroll position restored on unlock.
   Driven by a MutationObserver, so every overlay (uiSheet, uiConfirm, the
   progress panel, Settings) is covered without each one opting in. */
let _scrollLockY = null;
function syncScrollLock() {
  const s = document.getElementById('settingsOverlay');
  const want = !!document.querySelector('.dlg-overlay:not(.closing)') || !!(s && s.classList.contains('open'));
  const b = document.body;
  if (want && _scrollLockY === null) {
    _scrollLockY = window.scrollY || 0;
    document.documentElement.classList.add('scroll-locked');
    b.style.top = -_scrollLockY + 'px';
  } else if (!want && _scrollLockY !== null) {
    const y = _scrollLockY;
    _scrollLockY = null;
    document.documentElement.classList.remove('scroll-locked');
    b.style.top = '';
    window.scrollTo(0, y);
  }
}
(function watchOverlays() {
  const start = () => {
    const mo = new MutationObserver(syncScrollLock);
    mo.observe(document.body, { childList: true });
    const s = document.getElementById('settingsOverlay');
    if (s) mo.observe(s, { attributes: true, attributeFilter: ['class'] });
    syncScrollLock();
  };
  if (document.body) start(); else document.addEventListener('DOMContentLoaded', start);
})();
