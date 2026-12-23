/* settings-more.js — Settings pages added in v0.6.0: automatic updates
   (schedule), notifications (ntfy / Telegram / Gotify / Webhook / Web Push),
   sign-in from Home OS, read-only API tokens, audit log, system (kernel, /boot,
   Livepatch, new Ubuntu release) and 2FA backup codes. */
const EXTRA_PAGES = {};
const EXTRA_ENTER = {};
const EXTRA_TITLES = { autoupdate: 'sched_title', notify: 'notify_title', homeos: 'homeos_title', tokens: 'tokens_title', audit: 'audit_title', system: 'system_title' };

// Copy that also works over plain HTTP (LAN): navigator.clipboard only exists
// in a secure context, so fall back to execCommand (iOS needs a real selection
// range on a contentEditable, non-zooming field). If both fail, select `el`
// so the user can copy it by hand.
function copyText(text, msg, el) {
  const done = () => showToast(msg || t('copied'));
  const fail = () => fallbackCopy(text, done, el);
  if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(text).then(done, fail);
  else fail();
}
function fallbackCopy(text, done, el) {
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.setAttribute('readonly', '');
  ta.contentEditable = 'true';
  ta.style.cssText = 'position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;font-size:16px;';
  document.body.appendChild(ta);
  let ok = false;
  try {
    const range = document.createRange();
    range.selectNodeContents(ta);
    const sel = window.getSelection();
    sel.removeAllRanges(); sel.addRange(range);
    ta.select();
    ta.setSelectionRange(0, text.length);
    ok = document.execCommand('copy');
  } catch { ok = false; }
  ta.remove();
  if (ok) { done(); return; }
  if (el) {
    const r = document.createRange(); r.selectNodeContents(el);
    const sel = window.getSelection(); sel.removeAllRanges(); sel.addRange(r);
  }
  showToast(t('copy_manual'));
}
function secretBox(value, note) {
  return `<div class="tile mt-3 p-3" data-secret>
    <p class="text-[.76rem] font-semibold text-amber-500">${esc(note)}</p>
    <div class="mt-2 flex items-center gap-2"><code class="min-w-0 flex-1 break-all font-mono text-[.76rem] font-bold select-all">${esc(value)}</code>
      <button onclick="copyText('${esc(value)}', '', this.previousElementSibling)" class="btn btn-soft accent-text shrink-0 px-3 py-1.5 text-[.74rem]">${esc(t('otp_copy'))}</button></div></div>`;
}

/* ---------- automatic updates (schedule, draft model) ---------- */
const DAY_KEYS = ['d_mon', 'd_tue', 'd_wed', 'd_thu', 'd_fri', 'd_sat', 'd_sun'];
function sched() {
  if (!draft.schedule) draft.schedule = { enabled: false, security_only: true, days: [0, 1, 2, 3, 4, 5, 6], time: '03:00', auto_reboot: false, reboot_from: '03:30', reboot_to: '05:00' };
  return draft.schedule;
}
function schedSummary(s) {
  if (!s || !s.enabled) return t('sched_off');
  const days = (s.days || []).length === 7 ? t('sched_every_day') : (s.days || []).slice().sort().map(d => t(DAY_KEYS[d])).join(', ');
  return `${s.security_only ? t('sched_sec_short') : t('sched_all_short')} · ${days} · ${s.time}`;
}
function setSched(k, v) { sched()[k] = v; renderSettings(); }
function toggleDay(d) {
  const s = sched();
  s.days = s.days.includes(d) ? s.days.filter(x => x !== d) : s.days.concat(d).sort();
  renderSettings();
}
EXTRA_PAGES.autoupdate = function () {
  const s = sched();
  return `
    <div class="glass mt-2">
      ${toggleRow(t('sched_enable'), t('sched_enable_sub'), !!s.enabled, "setSched('enabled', !sched().enabled)")}
    </div>
    ${s.enabled && current.next_auto_run ? `<p class="faint mt-2 px-2 text-[.74rem]">${esc(tf('sched_next', { t: formatStamp(current.next_auto_run) }))}</p>` : ''}

    <p class="group-label">${esc(t('sched_what'))}</p>
    <div class="seg">
      <button class="${s.security_only ? 'active' : ''}" onclick="setSched('security_only', true)">${esc(t('sched_sec_only'))}</button>
      <button class="${s.security_only ? '' : 'active'}" onclick="setSched('security_only', false)">${esc(t('sched_all'))}</button>
    </div>
    <p class="faint mt-2 px-2 text-[.72rem] leading-relaxed">${esc(t('sched_held_note'))}</p>

    <p class="group-label">${esc(t('sched_when'))}</p>
    <div class="glass p-3.5">
      <div class="grid grid-cols-7 gap-1.5">${DAY_KEYS.map((k, d) => `<button onclick="toggleDay(${d})" class="opt !px-0 !py-2 text-[.74rem] font-bold ${s.days.includes(d) ? 'on' : ''}" aria-pressed="${s.days.includes(d)}">${esc(t(k))}</button>`).join('')}</div>
      <label class="mt-3 flex items-center justify-between gap-3"><span class="text-[.88rem] font-semibold">${esc(t('sched_time'))}</span>
        <input type="time" value="${esc(s.time)}" class="field !w-36 text-center" onchange="setSched('time', this.value || '03:00')"></label>
    </div>

    <p class="group-label">${esc(t('sched_reboot'))}</p>
    <div class="glass">
      ${toggleRow(t('sched_auto_reboot'), t('sched_auto_reboot_sub'), !!s.auto_reboot, "setSched('auto_reboot', !sched().auto_reboot)")}
      ${s.auto_reboot ? `<div class="row"><span class="min-w-0 flex-1 text-[.86rem] font-semibold">${esc(t('sched_window'))}</span>
        <input type="time" value="${esc(s.reboot_from)}" class="field !w-[6.6rem] !px-2 text-center" onchange="setSched('reboot_from', this.value || '03:30')">
        <span class="faint">–</span>
        <input type="time" value="${esc(s.reboot_to)}" class="field !w-[6.6rem] !px-2 text-center" onchange="setSched('reboot_to', this.value || '05:00')"></div>` : ''}
    </div>
    <p class="faint mt-2 px-2 text-[.72rem] leading-relaxed">${esc(t('sched_fail_note'))}</p>`;
};

/* ---------- notifications ---------- */
const NOTIFY_TYPES = ['ntfy', 'telegram', 'gotify', 'webhook', 'webpush'];
const NOTIFY_FIELDS = { ntfy: ['url', 'topic', 'token'], telegram: ['bot_token', 'chat_id'], gotify: ['url', 'token'], webhook: ['url'], webpush: [] };
const NOTIFY_SECRET = { token: true, bot_token: true };
const NF_PH = { ntfy_url: 'https://ntfy.sh', ntfy_topic: 'ubuntu-update-x7k2', ntfy_token: 'tk_…', telegram_bot_token: '123456789:AA…', telegram_chat_id: '123456789', gotify_url: 'https://gotify.example.com', gotify_token: 'AbC123…', webhook_url: 'https://example.com/hook' };
const NOTIFY_TILE = { ntfy: 't-green', telegram: 't-blue', gotify: 't-indigo', webhook: 't-gray', webpush: 't-purple' };
let notifyState = { loading: false, channels: [], events: [], devices: 0, vapid: '', pushOn: false };

EXTRA_ENTER.notify = async function () {
  notifyState.loading = true;
  renderSettings();
  try {
    const d = await (await apiFetch('/api/notify')).json();
    if (d.ok) Object.assign(notifyState, { channels: d.channels, events: d.events, devices: d.push_devices, vapid: d.vapid_public });
    notifyState.pushOn = await pushSubscribed();
  } catch {}
  notifyState.loading = false;
  if (settingsPage === 'notify') renderSettings();
};
EXTRA_PAGES.notify = function () {
  const s = notifyState;
  const secure = window.isSecureContext && 'serviceWorker' in navigator && 'PushManager' in window;
  return `
    <p class="muted mt-2 px-1 text-[.8rem] leading-relaxed">${esc(t('notify_desc'))}</p>
    <p class="group-label"><span>${esc(t('notify_channels'))}</span><span class="val">${s.channels.length || ''}</span></p>
    <div class="glass">
      ${s.loading && !s.channels.length ? `<p class="muted px-4 py-3.5 text-[.8rem]">${esc(t('loading'))}</p>` : ''}
      ${s.channels.map(c => `<button class="row" onclick="editChannel('${esc(c.id)}')">
        <span class="app-tile ${NOTIFY_TILE[c.type] || 't-gray'}">${uiIcon('bell', '')}</span>
        <span class="min-w-0 flex-1"><b class="truncate">${esc(c.name || t('nt_' + c.type))}</b><small class="truncate">${esc(t('nt_' + c.type))} · ${esc(tf('notify_n_events', { n: (c.events || []).length }))}</small></span>
        <span class="badge ${c.enabled ? 'b-ok' : 'b-gray'}">${esc(c.enabled ? t('on') : t('off'))}</span><span class="chev">${uiIcon('chevron', 'h-5 w-5')}</span></button>`).join('')}
      ${!s.loading && !s.channels.length ? `<p class="muted px-4 py-3.5 text-[.8rem]">${esc(t('notify_none'))}</p>` : ''}
    </div>
    <button onclick="addChannel()" class="btn btn-accent mt-3 w-full py-3 text-[.86rem]">${esc(t('notify_add'))}</button>

    <p class="group-label"><span>Web Push</span><span class="val">${esc(tf('push_devices', { n: s.devices || 0 }))}</span></p>
    <div class="glass p-4">
      <p class="muted text-[.8rem] leading-relaxed">${esc(t('push_desc'))}</p>
      ${secure ? `<button onclick="togglePush()" class="btn ${s.pushOn ? 'btn-soft' : 'btn-accent'} mt-3 w-full py-2.5 text-[.84rem]">${esc(s.pushOn ? t('push_off_btn') : t('push_on_btn'))}</button>`
        : `<div class="tile mt-3 p-3 text-[.76rem] leading-relaxed"><b>${esc(t('push_need_https'))}</b><ul class="muted mt-1 list-disc pl-4"><li>${esc(t('push_https_1'))}</li><li>${esc(t('push_https_2'))}</li><li>${esc(t('push_https_3'))}</li></ul></div>`}
      ${/iPhone|iPad/.test(navigator.userAgent) ? `<p class="faint mt-2 text-[.72rem]">${esc(t('push_ios_note'))}</p>` : ''}
    </div>`;
};

function channelForm(c) {
  const fields = NOTIFY_FIELDS[c.type] || [];
  const evs = notifyState.events.length ? notifyState.events : ['security_new', 'upgrade_done', 'upgrade_failed', 'reboot_required', 'disk_low', 'app_update', 'reboot_auto'];
  return `
    <div class="flex items-center gap-3"><span class="app-tile ${NOTIFY_TILE[c.type]}">${uiIcon('bell', '')}</span>
      <h3 class="min-w-0 flex-1 truncate text-[1.02rem] font-bold">${esc(t('nt_' + c.type))}</h3>
      <button data-close class="round-btn sm" aria-label="${esc(t('close'))}">${uiIcon('close', 'rb-ic')}</button></div>
    <div class="mt-4 space-y-3" data-ch-form>
      <label class="block"><span class="muted mb-1.5 ml-1 block text-[.72rem] font-semibold">${esc(t('nf_name'))}</span>
        <input data-f="name" class="field" value="${esc(c.name || '')}" placeholder="${esc(t('nt_' + c.type))}" maxlength="60"></label>
      ${fields.map(f => `<label class="block"><span class="muted mb-1.5 ml-1 block text-[.72rem] font-semibold">${esc(t('nf_' + f))}</span>
        <input data-field="${f}" class="field" ${NOTIFY_SECRET[f] ? 'type="password" autocomplete="off"' : 'type="text"'} autocapitalize="none" spellcheck="false"
          value="${NOTIFY_SECRET[f] ? '' : esc((c.fields || {})[f] || '')}" placeholder="${esc(NOTIFY_SECRET[f] && c.has && c.has[f] ? t('nf_keep_secret') : (NF_PH[c.type + '_' + f] || ''))}"></label>`).join('')}
      ${c.type === 'webpush' ? `<p class="muted text-[.76rem]">${esc(t('push_channel_note'))}</p>` : ''}
      <div class="tile">
        <div class="row"><span class="min-w-0 flex-1"><b>${esc(t('nf_enabled'))}</b></span><button type="button" data-toggle="enabled" class="switch ${c.enabled !== false ? 'on' : ''}" role="switch" aria-checked="${c.enabled !== false}"></button></div>
        ${evs.map(e => `<div class="row !py-2"><span class="min-w-0 flex-1 text-[.84rem]">${esc(t('ev_' + e))}</span><button type="button" data-event="${e}" class="switch ${(c.events || []).includes(e) ? 'on' : ''}" role="switch" aria-checked="${(c.events || []).includes(e)}"></button></div>`).join('')}
      </div>
    </div>
    <div class="mt-4 grid grid-cols-2 gap-2.5">
      <button data-act="test" class="btn btn-soft py-2.5 text-[.84rem]">${esc(t('nf_test'))}</button>
      <button data-act="save" class="btn btn-accent py-2.5 text-[.84rem]">${esc(t('save_short'))}</button>
    </div>
    ${c.id ? `<button data-act="delete" class="btn mt-2.5 w-full py-2.5 text-[.84rem] text-rose-500" style="background:rgba(251,113,133,.12)">${esc(t('nf_delete'))}</button>` : ''}`;
}

function openChannelSheet(c) {
  const sh = uiSheet(channelForm(c));
  const el = sh.el;
  el.addEventListener('click', async e => {
    const tg = e.target.closest('[data-toggle],[data-event]');
    if (tg) { tg.classList.toggle('on'); tg.setAttribute('aria-checked', tg.classList.contains('on')); return; }
    const a = e.target.closest('[data-act]');
    if (!a) return;
    const body = {
      id: c.id || '', type: c.type,
      name: el.querySelector('[data-f="name"]').value.trim(),
      enabled: el.querySelector('[data-toggle="enabled"]').classList.contains('on'),
      events: [...el.querySelectorAll('[data-event].on')].map(x => x.dataset.event),
      fields: Object.fromEntries([...el.querySelectorAll('[data-field]')].map(i => [i.dataset.field, i.value.trim()])),
    };
    if (a.dataset.act === 'delete') {
      const ok = await uiConfirm({ icon: 'trash', tone: 'danger', title: t('nf_delete_q'), will: [tf('nf_delete_will', { name: body.name || t('nt_' + c.type) })], confirm: t('nf_delete') });
      if (!ok) return;
      await apiFetch('/api/notify', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action: 'delete', channel: body }) });
      sh.close(); EXTRA_ENTER.notify(); return;
    }
    a.disabled = true;
    const r = await apiFetch('/api/notify', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action: a.dataset.act, channel: body }) });
    const d = await r.json().catch(() => ({}));
    a.disabled = false;
    if (!r.ok || !d.ok) { showToast(I18N.en['nf_err_' + d.error] ? t('nf_err_' + d.error) + (d.detail ? ' (' + d.detail + ')' : '') : t('action_failed')); return; }
    if (a.dataset.act === 'test') { showToast(t('nf_test_ok')); return; }
    showToast(t('saved_ok'));
    sh.close();
    EXTRA_ENTER.notify();
  });
}
function editChannel(id) {
  const c = notifyState.channels.find(x => x.id === id);
  if (c) openChannelSheet(JSON.parse(JSON.stringify(c)));
}
function addChannel() {
  const sh = uiSheet(`<div class="flex items-center justify-between gap-3"><h3 class="text-[1.02rem] font-bold">${esc(t('notify_pick_type'))}</h3>
      <button data-close class="round-btn sm" aria-label="${esc(t('close'))}">${uiIcon('close', 'rb-ic')}</button></div>
    <div class="tile mt-3">${NOTIFY_TYPES.map(ty => `<button class="row" data-type="${ty}"><span class="app-tile ${NOTIFY_TILE[ty]}">${uiIcon('bell', '')}</span>
      <span class="min-w-0 flex-1"><b>${esc(t('nt_' + ty))}</b><small>${esc(t('nt_' + ty + '_sub'))}</small></span><span class="chev">${uiIcon('chevron', 'h-5 w-5')}</span></button>`).join('')}</div>`);
  sh.el.addEventListener('click', e => {
    const b = e.target.closest('[data-type]');
    if (!b) return;
    sh.close();
    openChannelSheet({ type: b.dataset.type, enabled: true, events: notifyState.events.slice(), fields: {} });
  });
}

function b64urlToBytes(s) {
  const pad = '='.repeat((4 - s.length % 4) % 4);
  const raw = atob((s + pad).replace(/-/g, '+').replace(/_/g, '/'));
  return Uint8Array.from(raw, c => c.charCodeAt(0));
}
async function pushSubscribed() {
  try {
    if (!('serviceWorker' in navigator) || !window.isSecureContext) return false;
    const reg = await navigator.serviceWorker.getRegistration();
    return !!(reg && reg.pushManager && await reg.pushManager.getSubscription());
  } catch { return false; }
}
async function togglePush() {
  try {
    const reg = await navigator.serviceWorker.register('/sw.js');
    await navigator.serviceWorker.ready;
    let sub = await reg.pushManager.getSubscription();
    if (sub) {
      await apiFetch('/api/notify/webpush', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ endpoint: sub.endpoint, remove: true }) });
      await sub.unsubscribe();
      showToast(t('push_off_done'));
    } else {
      if ((await Notification.requestPermission()) !== 'granted') { showToast(t('push_denied')); return; }
      sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: b64urlToBytes(notifyState.vapid) });
      const r = await apiFetch('/api/notify/webpush', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(sub.toJSON()) });
      const d = await r.json().catch(() => ({}));
      if (r.ok) showToast(t('push_on_done'));
      else toastAuth(d);
    }
  } catch (e) { showToast(t('push_failed')); }
  EXTRA_ENTER.notify();
}

/* ---------- sign-in from Home OS ---------- */
let homeosState = { enabled: false, has_secret: false, created: '', secret: '' };
EXTRA_ENTER.homeos = async function () {
  homeosState.secret = '';
  renderSettings();
  try {
    const d = await (await apiFetch('/api/homeos-link')).json();
    if (d.ok) Object.assign(homeosState, d);
  } catch {}
  if (settingsPage === 'homeos') renderSettings();
};
async function homeosPost(body) {
  const r = await apiFetch('/api/homeos-link', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  const d = await r.json().catch(() => ({}));
  if (r.ok && d.ok) Object.assign(homeosState, d); else toastAuth(d);
  renderSettings();
}
async function homeosNewCode() {
  if (homeosState.has_secret) {
    const ok = await uiConfirm({ icon: 'key', tone: 'warn', title: t('homeos_new_q'), will: [t('homeos_new_will_1'), t('homeos_new_will_2')], confirm: t('homeos_new_btn') });
    if (!ok) return;
  }
  const pass = await uiPassword({
    title: t('ask_password'),
    message: t('homeos_pass_msg'),
    confirm: homeosState.has_secret ? t('homeos_new_btn') : t('homeos_create_btn')
  });
  if (!pass) return;
  homeosPost({ action: 'new_secret', current_password: pass });
}
EXTRA_PAGES.homeos = function () {
  const s = homeosState;
  return `
    <div class="glass mt-2 p-4">
      <div class="flex items-center gap-3"><span class="app-tile t-accent">${uiIcon('home', '')}</span>
        <p class="min-w-0 flex-1 text-[.8rem] leading-relaxed muted">${esc(t('homeos_desc'))}</p></div>
    </div>
    <div class="glass mt-3">
      ${toggleRow(t('homeos_enable'), s.has_secret ? tf('homeos_created', { t: s.created }) : t('homeos_no_code'), !!s.enabled, `homeosPost({enabled: ${!s.enabled}})`)}
    </div>
    <p class="group-label">${esc(t('homeos_code'))}</p>
    <div class="glass p-4">
      <p class="muted text-[.8rem] leading-relaxed">${esc(t('homeos_code_desc'))}</p>
      ${s.secret ? secretBox(s.secret, t('homeos_code_once')) : ''}
      <div class="mt-3 grid ${s.has_secret ? 'grid-cols-2' : 'grid-cols-1'} gap-2">
        <button onclick="homeosNewCode()" class="btn btn-accent py-2.5 text-[.84rem]">${esc(s.has_secret ? t('homeos_new_btn') : t('homeos_create_btn'))}</button>
        ${s.has_secret ? `<button onclick="homeosPost({action:'clear'})" class="btn btn-soft py-2.5 text-[.84rem]">${esc(t('homeos_clear_btn'))}</button>` : ''}
      </div>
    </div>
    <p class="group-label">${esc(t('homeos_steps'))}</p>
    <div class="glass p-4 text-[.8rem] leading-relaxed"><ol class="muted list-decimal space-y-1 pl-4">
      <li>${esc(t('homeos_step_1'))}</li><li>${esc(t('homeos_step_2'))}</li><li>${esc(t('homeos_step_3'))}</li></ol></div>`;
};

/* ---------- API tokens ---------- */
let tokenState = { list: [], fresh: '' };
EXTRA_ENTER.tokens = async function () {
  tokenState.fresh = '';
  renderSettings();
  try {
    const d = await (await apiFetch('/api/tokens')).json();
    if (d.ok) tokenState.list = d.tokens;
  } catch {}
  if (settingsPage === 'tokens') renderSettings();
};
async function tokenCreate() {
  const inp = document.getElementById('tokName');
  const name = (inp && inp.value.trim()) || '';
  if (!name) { showToast(t('tok_need_name')); return; }
  const pass = await uiPassword({ title: t('ask_password'), message: t('tok_pass_msg'), confirm: t('tok_create') });
  if (!pass) return;
  const r = await apiFetch('/api/tokens', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action: 'create', name, current_password: pass }) });
  const d = await r.json().catch(() => ({}));
  if (!r.ok || !d.ok) { toastAuth(d); return; }
  tokenState.list = d.tokens; tokenState.fresh = d.token;
  renderSettings();
}
async function tokenDelete(id, name) {
  const ok = await uiConfirm({ icon: 'trash', tone: 'danger', title: tf('tok_delete_q', { name }), will: [t('tok_delete_will')], confirm: t('nf_delete') });
  if (!ok) return;
  const r = await apiFetch('/api/tokens', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action: 'delete', id }) });
  const d = await r.json().catch(() => ({}));
  if (d.ok) tokenState.list = d.tokens;
  renderSettings();
}
EXTRA_PAGES.tokens = function () {
  const origin = location.origin;
  return `
    <p class="muted mt-2 px-1 text-[.8rem] leading-relaxed">${esc(t('tok_desc'))}</p>
    ${tokenState.fresh ? secretBox(tokenState.fresh, t('tok_once')) : ''}
    <p class="group-label">${esc(t('tok_list'))}</p>
    <div class="glass">
      ${tokenState.list.length ? tokenState.list.map(k => `<div class="row"><span class="app-tile t-amber">${uiIcon('key', '')}</span>
        <span class="min-w-0 flex-1"><b class="truncate">${esc(k.name)}</b><small class="truncate font-mono">${esc(k.prefix)}… · ${esc(k.last_used ? tf('tok_used', { t: k.last_used }) : t('tok_never'))}</small></span>
        <button onclick="tokenDelete('${esc(k.id)}','${esc(k.name)}')" class="btn btn-soft px-3 py-1.5 text-[.74rem] text-rose-500">${esc(t('nf_delete'))}</button></div>`).join('')
        : `<p class="muted px-4 py-3.5 text-[.8rem]">${esc(t('tok_none'))}</p>`}
    </div>
    <div class="glass mt-3 flex gap-2 p-3">
      <input id="tokName" class="field flex-1 !py-2.5" placeholder="${esc(t('tok_name_ph'))}" maxlength="40" onkeydown="if(event.key==='Enter')tokenCreate()">
      <button onclick="tokenCreate()" class="btn btn-accent shrink-0 px-4 text-[.84rem]">${esc(t('tok_create'))}</button>
    </div>
    <p class="group-label">${esc(t('tok_example'))}</p>
    <pre class="term overflow-auto whitespace-pre-wrap break-all p-3 font-mono text-[11px] leading-relaxed text-slate-200">curl -H "Authorization: Bearer uu_…" \\
  ${esc(origin)}/api/v1/status</pre>
    <p class="faint mt-2 px-2 text-[.72rem] leading-relaxed">${esc(t('tok_fields'))}</p>`;
};

/* ---------- audit log ---------- */
let auditState = { entries: [], loading: false };
EXTRA_ENTER.audit = async function () {
  auditState.loading = true;
  renderSettings();
  try {
    const d = await (await apiFetch('/api/audit?limit=300')).json();
    if (d.ok) auditState.entries = d.entries;
  } catch {}
  auditState.loading = false;
  if (settingsPage === 'audit') renderSettings();
};
const AUDIT_TONE = { login_failed: 't-red', homeos_sso_failed: 't-red', reboot: 't-red', auto_reboot: 't-red', otp_disable: 't-amber', password_change: 't-amber', upgrade_all: 't-green', upgrade_one: 't-green', snap_refresh: 't-purple', restart_services: 't-amber' };
function auditLabel(e) {
  const k = 'au_' + e.action;
  const s = t(k);
  return s === k ? e.action : s;
}
EXTRA_PAGES.audit = function () {
  const list = auditState.entries;
  return `
    <p class="muted mt-2 px-1 text-[.8rem] leading-relaxed">${esc(t('audit_desc'))}</p>
    <div class="glass mt-3">
      ${auditState.loading && !list.length ? `<p class="muted px-4 py-3.5 text-[.8rem]">${esc(t('loading'))}</p>` : ''}
      ${!auditState.loading && !list.length ? `<p class="muted px-4 py-3.5 text-[.8rem]">${esc(t('audit_none'))}</p>` : ''}
      ${list.map(e => `<div class="row !items-start" data-audit-row>
        <span class="app-tile ${AUDIT_TONE[e.action] || 't-gray'} mt-0.5">${uiIcon(e.action.startsWith('login') || e.action.startsWith('logout') ? 'lock' : e.action.includes('upgrade') ? 'cube' : 'info', '')}</span>
        <span class="min-w-0 flex-1"><b class="truncate">${esc(auditLabel(e))}${e.target ? ` <span class="muted font-normal">· ${esc(e.target)}</span>` : ''}</b>
          <small class="truncate">${esc(e.user || '—')}${e.ip ? ' · ' + esc(e.ip) : ''}</small></span>
        <span class="faint shrink-0 font-mono text-[.66rem]">${esc(formatStamp(e.time))}</span></div>`).join('')}
    </div>`;
};

/* ---------- system: kernel, /boot, services, snaps, Ubuntu Pro ---------- */
function proStatusLabel(st) {
  const k = 'pro_st_' + String(st || 'unknown').replace(/[^a-z0-9]+/gi, '_');
  const s = t(k);
  return s === k ? (st || '—') : s;
}
function livepatchActions(b) {
  const attached = !!(b.pro && b.pro.attached);
  if (b.livepatch === 'on') {
    const st = (b.livepatch_info && b.livepatch_info.patch_state) || '';
    const badge = st ? `<div class="mb-2 flex justify-end"><span class="badge ${st === 'available' || st === 'pending' || st === 'unsupported' ? 'b-warn' : st === 'none' ? 'b-gray' : 'b-ok'}">${esc(t('lp_out_' + st))}</span></div>` : '';
    return `<div class="px-3 pb-3">${badge}<div class="grid grid-cols-2 gap-2.5">
      <button onclick="livepatchCheckUI()" class="btn glass-ctl h-12 gap-2 px-3 text-[.86rem]">${LP_EYE}<span>${esc(t('lp_check_btn'))}</span></button>
      <button onclick="livepatchRefreshUI()" class="btn btn-accent h-12 px-3 text-[.86rem]">${esc(t('lp_refresh_btn'))}</button></div>
      <p class="faint mt-2 text-[.72rem] leading-relaxed">${esc(t('lp_check_note'))}</p></div>`;
  }
  if (b.livepatch === 'off' && attached) {
    return `<div class="px-3 pb-3"><button onclick="livepatchEnableUI()" class="btn btn-warn w-full py-2.5 text-[.84rem]">${esc(t('lp_enable_btn'))}</button>
      <p class="faint mt-2 text-[.72rem] leading-relaxed">${esc(t('lp_enable_note'))}</p></div>`;
  }
  if (b.livepatch === 'off') {
    return `<p class="faint px-4 pb-3 text-[.72rem] leading-relaxed">${esc(t('lp_need_host'))}</p>`;
  }
  return '';
}
function hostAutoCard() {
  const a = current.host_auto || {};
  if (!a.present) {
    return `<p class="group-label !mt-2">${esc(t('hostauto_title'))}</p>
      <div class="glass p-4"><p class="muted text-[.8rem] leading-relaxed">${esc(t('hostauto_unknown'))}</p></div>`;
  }
  const lines = [].concat(a.origins || [], a.patterns || []);
  const origins = lines.map(o => `<div class="row !py-2"><span class="min-w-0 flex-1 truncate font-mono text-[.78rem]">${esc(o)}</span></div>`).join('');
  const none = a.origins_known === false ? t('hostauto_origins_unknown') : t('hostauto_no_origins');
  const last = a.last_unix ? formatWhen(a.last_unix, t('hostauto_never')) : t('hostauto_never');
  const skip = (current.packages || []).filter(p => p.host_skip).length;
  const risky = a.risky || [];
  const rebootSub = a.auto_reboot ? (a.reboot_time || t('hostauto_reboot_on')) : t('hostauto_reboot_off');
  const foot = (!a.origins_known || risky.length) ? t('hostauto_readonly') : ((a.covers_updates ? t('hostauto_note_updates') : t('hostauto_note_security')) + ' ' + t('hostauto_readonly'));
  return `<p class="group-label !mt-2"><span>${esc(t('hostauto_title'))}</span><span class="val">${esc(a.enabled ? t('on') : t('off'))}</span></p>
    <div class="glass">
      <div class="row"><span class="min-w-0 flex-1"><b>${esc(t('hostauto_enabled'))}</b><small>${esc(a.lists ? t('hostauto_daily') : t('hostauto_no_lists'))}</small></span>
        <span class="badge ${a.enabled ? 'b-ok' : 'b-gray'}">${esc(a.enabled ? t('on') : t('off'))}</span></div>
      <div class="row"><span class="min-w-0 flex-1"><b>${esc(t('hostauto_reboot'))}</b><small>${esc(rebootSub)}</small></span>
        <span class="badge ${a.auto_reboot ? 'b-warn' : 'b-gray'}">${esc(a.auto_reboot ? t('on') : t('off'))}</span></div>
      <div class="row"><span class="min-w-0 flex-1"><b>${esc(t('hostauto_last'))}</b><small>${esc(last)}</small></span></div>
      ${skip ? `<div class="row"><span class="min-w-0 flex-1"><b>${esc(t('hostauto_waiting'))}</b><small>${esc(tf('hostauto_waiting_n', { n: skip }))}</small></span></div>` : ''}
      ${origins || `<p class="muted px-4 py-3 text-[.8rem]">${esc(none)}</p>`}
      ${risky.length ? `<p class="mx-3 mb-3 rounded-xl bg-amber-500/15 px-3 py-2.5 text-[.76rem] font-semibold leading-relaxed text-amber-600">${esc(tf('hostauto_risky', { list: risky.join(', ') }))}</p>` : ''}
    </div>
    <p class="faint mt-2 px-2 text-[.72rem] leading-relaxed">${esc(foot)}</p>`;
}
EXTRA_PAGES.system = function () {
  const b = current.boot || {};
  const pct = Math.min(100, b.boot_percent || 0);
  const tone = pct >= 90 ? 'var(--bad)' : pct >= 75 ? 'var(--warn)' : 'var(--accent)';
  const rel = current.release_upgrade;
  return `
    ${hostAutoCard()}

    <p class="group-label">${esc(t('sys_release'))}</p>
    <div class="glass p-4">
      ${rel ? `<p class="text-[.9rem] font-bold">${esc(tf('release_title', { name: rel }))}</p>
        <p class="muted mt-1 text-[.78rem] leading-relaxed">${esc(t('release_how'))}</p>
        <pre class="term mt-2.5 overflow-auto whitespace-pre-wrap p-3 font-mono text-[11px] leading-relaxed text-slate-200">sudo apt update &amp;&amp; sudo apt full-upgrade
sudo do-release-upgrade</pre>
        <ul class="muted mt-2.5 list-disc space-y-1 pl-4 text-[.76rem]"><li>${esc(t('release_tip_1'))}</li><li>${esc(t('release_tip_2'))}</li><li>${esc(t('release_tip_3'))}</li></ul>`
        : `<p class="text-[.86rem] font-semibold">${esc(t('release_none'))}</p><p class="muted mt-1 text-[.76rem]">${esc(t('release_none_sub'))}</p>`}
    </div>

    <p class="group-label"><span>${esc(t('sys_kernel'))}</span><span class="val font-mono">${esc(b.running || current.kernel || '')}</span></p>
    <div class="glass">
      ${(b.kernels || []).map(k => `<div class="row !py-2.5"><span class="min-w-0 flex-1 truncate font-mono text-[.8rem]">${esc(k)}</span>
        ${k === b.running ? `<span class="badge b-ok">${esc(t('sys_running'))}</span>` : `<span class="badge b-gray">${esc(t('sys_installed'))}</span>`}</div>`).join('')
        || ''}
      <div class="row"><span class="min-w-0 flex-1"><b>Livepatch</b></span>
        <span class="badge ${b.livepatch === 'on' ? 'b-ok' : b.livepatch === 'off' ? 'b-warn' : 'b-gray'}">${esc(b.livepatch === 'on' ? t('on') : b.livepatch === 'off' ? t('off') : t('sys_not_installed'))}</span></div>
      ${livepatchActions(b)}
    </div>
    ${(b.kernels || []).length > 2 ? `<p class="faint mt-2 px-2 text-[.72rem] leading-relaxed">${esc(t('sys_old_kernels'))}</p>` : ''}

    <p class="group-label">${esc(t('rb_manual_title'))}</p>
    <div class="glass p-4">
      <p class="muted text-[.78rem] leading-relaxed">${esc(t('rb_manual_sub'))}</p>
      <button onclick="rebootHost()" class="btn btn-warn mt-3 w-full py-2.5 text-[.86rem]">${esc(t('rb_manual_btn'))}</button>
    </div>

    <p class="group-label"><span>${esc(t('pro_title'))}</span><span class="val">${esc((b.pro && b.pro.installed) ? (b.pro.attached ? t('pro_attached') : t('pro_not_attached')) : t('sys_not_installed'))}</span></p>
    <div class="glass">
      ${(b.pro && b.pro.installed && (b.pro.services || []).length) ? b.pro.services.map(s => `<div class="row !items-start !py-2.5"><span class="min-w-0 flex-1"><b class="truncate font-mono text-[.8rem]">${esc(s.name)}</b>${s.status === 'warning' ? `<small class="text-amber-500">${esc(s.detail || t('pro_warn_generic'))}</small>` : ''}</span>
        <span class="badge ${s.status === 'enabled' ? 'b-ok' : s.status === 'warning' ? 'b-warn' : 'b-gray'}">${esc(proStatusLabel(s.status))}</span></div>`).join('')
        : `<p class="muted px-4 py-3.5 text-[.8rem]">${esc(b.pro && b.pro.installed ? t('pro_no_services') : t('pro_missing'))}</p>`}
    </div>
    <p class="faint mt-2 px-2 text-[.72rem] leading-relaxed">${esc(t('pro_no_attach'))}</p>

    <p class="group-label"><span>${esc(t('svc_title'))}</span><span class="val">${(current.services || []).length ? esc(String(current.services.length)) : ''}</span></p>
    <div class="glass">
      ${(current.services || []).length ? current.services.map(u => `<div class="row !py-2.5"><span class="min-w-0 flex-1 truncate font-mono text-[.8rem]">${esc(u)}</span></div>`).join('')
        + `<div class="p-3"><button onclick="restartServicesUI()" class="btn btn-warn w-full py-2.5 text-[.84rem]">${esc(t('svc_restart_btn'))}</button></div>`
        : `<p class="muted px-4 py-3.5 text-[.8rem]">${esc(current.needrestart ? t('svc_none') : t('svc_no_tool'))}</p>`}
    </div>

    <p class="group-label"><span>${esc(t('snaps_title'))}</span><span class="val">${(current.snaps || []).length ? esc(String(current.snaps.length)) : ''}</span></p>
    <div class="glass">
      ${(current.snaps || []).length ? current.snaps.map(s => `<div class="row !py-2.5"><span class="min-w-0 flex-1"><b class="truncate font-mono text-[.8rem]">${esc(s.name)}</b><small class="truncate">${esc((s.version || '') + (s.rev ? ' · r' + s.rev : ''))}</small></span>
        <button onclick="refreshSnapsUI('${esc(s.name)}')" class="btn btn-soft px-3 py-1.5 text-[.74rem]">${esc(t('snaps_one_btn'))}</button></div>`).join('')
        + `<div class="p-3"><button onclick="refreshSnapsUI()" class="btn btn-accent w-full py-2.5 text-[.84rem]">${esc(t('snaps_all_btn'))}</button></div>`
        : `<p class="muted px-4 py-3.5 text-[.8rem]">${esc(t('snaps_none'))}</p>`}
    </div>

    <p class="group-label"><span>/boot</span><span class="val">${b.boot_own && b.boot_total ? esc(fmtBytesJS(b.boot_free) + ' ' + t('disk_free_suffix')) : ''}</span></p>
    <div class="glass p-4">
      ${b.boot_own ? `<div class="flex items-center justify-between text-[.84rem]"><b>${pct.toFixed(0)} %</b><span class="muted">${esc(fmtBytesJS(b.boot_total - b.boot_free))} / ${esc(fmtBytesJS(b.boot_total))}</span></div>
        <div class="bar mt-2"><i style="width:${pct.toFixed(1)}%;background:${tone}"></i></div>
        ${pct >= 85 ? `<p class="mt-2 text-[.76rem] font-semibold text-amber-500">${esc(t('boot_full_hint'))}</p>` : ''}`
        : `<p class="muted text-[.8rem]">${esc(t('boot_not_own'))}</p>`}
    </div>`;
};

/* ---------- 2FA backup codes (security page) ---------- */
function showBackupCodes(codes) {
  const txt = codes.join('\n');
  uiSheet(`<div class="flex items-center gap-3"><span class="app-tile t-amber">${uiIcon('key', '')}</span>
      <h3 class="min-w-0 flex-1 text-[1.02rem] font-bold">${esc(t('bk_title'))}</h3></div>
    <p class="muted mt-3 text-[.8rem] leading-relaxed">${esc(t('bk_desc'))}</p>
    <div class="tile mt-3 grid grid-cols-2 gap-x-4 gap-y-1.5 p-3.5 font-mono text-[.9rem] font-bold" data-backup-codes>${codes.map(c => `<span>${esc(c)}</span>`).join('')}</div>
    <div class="mt-4 grid grid-cols-2 gap-2.5">
      <button onclick="copyText(${esc(JSON.stringify(txt))})" class="btn btn-soft py-2.5 text-[.84rem]">${esc(t('otp_copy'))}</button>
      <button data-close class="btn btn-accent py-2.5 text-[.84rem]">${esc(t('bk_saved'))}</button>
    </div>`);
}
async function regenBackupCodes() {
  const pass = (document.getElementById('bkPass') || {}).value || '';
  if (!pass) { showToast(t('err_need_cur_pass')); return; }
  const ok = await uiConfirm({ icon: 'key', tone: 'warn', title: t('bk_new_q'), will: [t('bk_new_will_1'), t('bk_new_will_2')], confirm: t('bk_new_btn') });
  if (!ok) return;
  const r = await apiFetch('/api/auth/otp/backup-codes', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ current_password: pass }) });
  const d = await r.json().catch(() => ({}));
  if (r.ok && d.ok) { secState.backup_left = 10; renderSettings(); showBackupCodes(d.backup_codes); }
  else showToast(d.error === 'wrong_password' ? t('err_wrong_pass') : d.error === 'locked' ? tf('err_locked', { s: d.retry_after || 300 }) : t('action_failed'));
}
function backupCodesSection() {
  if (!secState.totp_enabled) return '';
  const left = secState.backup_left ?? 0;
  return `<p class="group-label"><span>${esc(t('bk_section'))}</span><span class="badge ${left > 2 ? 'b-ok' : 'b-warn'}">${esc(tf('bk_left', { n: left }))}</span></p>
    <div class="glass space-y-3 p-4">
      <p class="muted text-[.8rem] leading-relaxed">${esc(t('bk_section_desc'))}</p>
      <input id="bkPass" type="password" autocomplete="current-password" placeholder="${esc(t('cur_pass'))}" class="field">
      <button onclick="regenBackupCodes()" class="btn btn-soft w-full py-2.5 text-[.84rem]">${esc(t('bk_new_btn'))}</button>
    </div>`;
}

/* ---------- About: update through Home OS → AppManager ---------- */
let hosUpd = null; // {available, hasUpdate, remoteVersion, phase, percent, label, error}
window.addEventListener('message', e => {
  if (e.origin !== location.origin || !e.data || typeof e.data !== 'object') return;
  if (e.data.type === 'homeos:update-info') hosUpd = Object.assign(hosUpd || {}, e.data);
  else if (e.data.type === 'homeos:update-progress') hosUpd = Object.assign(hosUpd || {}, e.data);
  else return;
  if (settingsPage === 'about' && isSettingsOpen()) renderSettings();
});
function askHomeosUpdateInfo() { if (window.UU_POST) window.UU_POST('homeos:update-info'); }
async function homeosUpdate() {
  const ok = await uiConfirm({ icon: 'update', tone: 'accent', title: t('hos_upd_q'), will: [t('hos_upd_will_1'), t('hos_upd_will_2')], confirm: t('hos_upd_btn') });
  if (!ok) return;
  hosUpd = Object.assign(hosUpd || {}, { phase: 'running', percent: 0, label: '' });
  renderSettings();
  window.UU_POST('homeos:update');
}
function homeosUpdateCard() {
  if (!window.UU_EMBED || !hosUpd || !hosUpd.configured) return '';
  const h = hosUpd;
  if (h.phase === 'running') {
    return `<div class="tile mt-3 p-3" data-hos-update><div class="flex justify-between text-[.8rem]"><b>${esc(h.label || t('hos_upd_running'))}</b><span class="font-mono">${h.percent || 0}%</span></div>
      <div class="bar mt-2"><i style="width:${h.percent || 0}%"></i></div>${h.note ? `<p class="faint mt-1.5 text-[.7rem]">${esc(h.note)}</p>` : ''}</div>`;
  }
  if (h.phase === 'failed') return `<div class="tile mt-3 p-3 text-[.8rem]"><b class="text-rose-500">${esc(h.label || t('hos_upd_failed'))}</b>${h.error ? `<p class="muted mt-1">${esc(h.error)}</p>` : ''}</div>`;
  if (h.phase === 'done') return `<div class="tile mt-3 p-3 text-[.8rem] font-semibold text-emerald-500">${esc(t('hos_upd_done'))}</div>`;
  if (h.available && h.hasUpdate) return `<button onclick="homeosUpdate()" class="btn btn-accent mt-3 w-full py-2.5 text-[.84rem]" data-hos-update>${esc(tf('hos_upd_now', { v: h.remoteVersion || '' }))}</button>`;
  return '';
}
