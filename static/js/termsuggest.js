/* termsuggest.js — command suggestions while typing in the Terminal.
   The line being typed is followed from the keys sent (not read back from the
   screen): letters add, Backspace removes, Enter / Ctrl+C / Ctrl+U clear.
   Tab, arrows or Esc make the line unknown (the shell may have changed it) —
   suggestions then wait for the next line. A tap replaces the line; nothing runs
   until Enter. History of this browser comes first (localStorage, 40 lines).
   Only a line the terminal shows is suggested for or kept: programs do not show
   a password while it is typed (sudo, ssh, passwd), or show * instead. */

const TERM_DICT = [
  ['apt update', 'Tải lại danh sách gói', 'Reload package lists'],
  ['apt list --upgradable', 'Gói có bản mới', 'Upgradable packages'],
  ['apt upgrade -y', 'Cập nhật mọi gói', 'Upgrade all packages'],
  ['apt full-upgrade -y', 'Cập nhật đầy đủ (có thể cài / gỡ gói)', 'Full upgrade (may add / remove packages)'],
  ['apt install -y ', 'Cài gói', 'Install a package'],
  ['apt remove ', 'Gỡ gói', 'Remove a package'],
  ['apt autoremove --purge -y', 'Gỡ gói / kernel cũ không dùng', 'Remove unused packages / kernels'],
  ['apt-get -f install -y', 'Sửa phụ thuộc còn thiếu', 'Fix missing dependencies'],
  ['apt-get clean', 'Xoá gói đã tải', 'Delete downloaded packages'],
  ['apt-cache policy ', 'Phiên bản & kho của gói', 'Versions and repository of a package'],
  ['apt search ', 'Tìm gói', 'Search packages'],
  ['apt-mark showhold', 'Gói đang bị giữ', 'Held packages'],
  ['dpkg --configure -a', 'Cài nốt gói còn dở', 'Finish half-installed packages'],
  ['dpkg --audit', 'Gói đang hỏng', 'Broken packages'],
  ['dpkg -l | grep ', 'Tìm gói đã cài', 'Find an installed package'],
  ['df -h', 'Dung lượng ổ', 'Disk space'],
  ['du -xh --max-depth=1 / 2>/dev/null | sort -rh | head -15', 'Thư mục lớn nhất', 'Largest folders'],
  ['free -h', 'RAM & swap', 'Memory & swap'],
  ['uptime', 'Thời gian chạy & tải', 'Uptime & load'],
  ['top -bn1 | head -20', 'Tiến trình nặng nhất', 'Busiest processes'],
  ['htop', 'Theo dõi tiến trình', 'Process monitor'],
  ['ps aux --sort=-%mem | head -15', 'Tiến trình dùng nhiều RAM', 'Top memory users'],
  ['lsblk', 'Ổ đĩa & phân vùng', 'Disks & partitions'],
  ['lsb_release -a', 'Phiên bản Ubuntu', 'Ubuntu release'],
  ['uname -a', 'Thông tin kernel', 'Kernel info'],
  ['hostnamectl', 'Tên máy & hệ điều hành', 'Hostname & OS'],
  ['timedatectl', 'Giờ & đồng bộ giờ', 'Time & time sync'],
  ['systemctl status ', 'Trạng thái dịch vụ', 'Service status'],
  ['systemctl restart ', 'Khởi động lại dịch vụ', 'Restart a service'],
  ['systemctl --failed --no-pager', 'Dịch vụ đang lỗi', 'Failed services'],
  ['systemctl list-units --type=service --state=running --no-pager', 'Dịch vụ đang chạy', 'Running services'],
  ['journalctl -p err -b --no-pager | tail -40', 'Lỗi hệ thống gần đây', 'Recent system errors'],
  ['journalctl -u ', 'Log của một dịch vụ', 'Log of a service'],
  ['journalctl -f', 'Xem log trực tiếp', 'Follow the system log'],
  ['dmesg -T | tail -30', 'Log kernel gần đây', 'Recent kernel log'],
  ['docker ps', 'Container đang chạy', 'Running containers'],
  ['docker ps -a', 'Mọi container', 'All containers'],
  ['docker stats --no-stream', 'CPU / RAM của container', 'Container CPU / RAM'],
  ['docker logs --tail 100 ', 'Log của container', 'Container log'],
  ['docker restart ', 'Khởi động lại container', 'Restart a container'],
  ['docker images', 'Image đã tải', 'Downloaded images'],
  ['docker system df', 'Docker chiếm bao nhiêu', 'Docker disk usage'],
  ['docker system prune', 'Dọn Docker (hỏi trước)', 'Clean Docker (asks first)'],
  ['docker compose ps', 'Container của compose', 'Compose containers'],
  ['ip -br a', 'Địa chỉ IP', 'IP addresses'],
  ['ip route', 'Bảng định tuyến', 'Routing table'],
  ['ping -c 4 ', 'Kiểm tra kết nối', 'Check connectivity'],
  ['ss -tulpn', 'Cổng đang mở', 'Listening ports'],
  ['resolvectl status', 'Máy chủ DNS', 'DNS servers'],
  ['curl -I ', 'Kiểm tra một URL', 'Check a URL'],
  ['ufw status', 'Tường lửa', 'Firewall'],
  ['pro status', 'Ubuntu Pro / Livepatch', 'Ubuntu Pro / Livepatch'],
  ['canonical-livepatch status', 'Trạng thái Livepatch', 'Livepatch status'],
  ['snap list', 'Gói snap', 'Snap packages'],
  ['snap refresh --list', 'Snap có bản mới', 'Snap updates'],
  ['cat /var/run/reboot-required.pkgs', 'Gói cần khởi động lại', 'Packages needing a restart'],
  ['reboot', 'Khởi động lại máy', 'Restart the machine'],
  ['ls -lah', 'Liệt kê file', 'List files'],
  ['cd ', 'Đổi thư mục', 'Change folder'],
  ['cat ', 'Xem file', 'Show a file'],
  ['tail -n 50 ', 'Cuối file', 'End of a file'],
  ['tail -f ', 'Theo dõi file', 'Follow a file'],
  ['nano ', 'Sửa file', 'Edit a file'],
  ['grep -rn "" ', 'Tìm chữ trong file', 'Search text in files'],
  ['find / -name "" 2>/dev/null', 'Tìm file theo tên', 'Find files by name'],
  ['history | tail -30', 'Lệnh đã chạy', 'Command history'],
  ['clear', 'Xoá màn hình', 'Clear the screen'],
  ['exit', 'Đóng phiên', 'Close the session'],
];

const TS_HIST_KEY = 'uu_term_hist2';
const TS_SECRET = /pass|secret|token|key=|apikey|sudo\s+(-\S+\s+)*-\w*S/i;
// The first history list could hold sudo passwords, and they look like any
// other line, so the whole list goes.
try { localStorage.removeItem('uu_term_hist'); } catch (e) { /* private mode */ }
let tsLine = '', tsKnown = true, _tsRaf = 0;

function tsHistory() {
  try { return JSON.parse(localStorage.getItem(TS_HIST_KEY) || '[]').filter(x => typeof x === 'string'); } catch (e) { return []; }
}
function tsRemember(cmd) {
  cmd = cmd.trim();
  if (!cmd || cmd.length > 300 || TS_SECRET.test(cmd) || /^\s/.test(cmd)) return;
  const h = tsHistory().filter(x => x !== cmd);
  h.unshift(cmd);
  try { localStorage.setItem(TS_HIST_KEY, JSON.stringify(h.slice(0, 40))); } catch (e) { /* full / private mode */ }
}

/* The line on the screen around row y (absolute), wrapped rows joined; up to
   column x of row y when x is given. */
function tsScreenLine(b, y, x) {
  let from = y, out = '';
  while (from > 0 && b.getLine(from) && b.getLine(from).isWrapped) from--;
  for (let i = from; ; i++) {
    const l = b.getLine(i);
    if (!l || (i > from && !l.isWrapped)) return out;
    if (i === y && x !== undefined) return out + l.translateToString(false, 0, x);
    out += l.translateToString(false);
  }
}
const tsTerm = () => (typeof termState !== 'undefined' && termState.term) || null;

/* Is the text before the cursor what was typed? */
function tsShown() {
  const term = tsTerm();
  if (!term) return false;
  const b = term.buffer.active;
  return tsScreenLine(b, b.baseY + b.cursorY, b.cursorX).endsWith(tsLine);
}

/* Enter was pressed: keep the line if the screen shows it. On a slow link its
   last letters may still be on the way, so look once they had time to arrive. */
function tsKeep(cmd) {
  cmd = cmd.trim();
  const term = tsTerm(), mark = cmd && term && term.registerMarker(0);
  if (!mark) return;
  setTimeout(() => {
    if (tsTerm() === term && mark.line >= 0 && tsScreenLine(term.buffer.active, mark.line).trimEnd().endsWith(cmd)) tsRemember(cmd);
    mark.dispose();
  }, 700);
}

/* New output: the typed letters may be on the screen now. */
function tsScreen() { if (tsKnown && tsLine) tsRender(); }

/* Follow what is typed. d = data sent to the shell. */
function tsTrack(d) {
  if (d.startsWith('\x15')) { tsLine = d.slice(1); tsKnown = true; tsRender(); return; }   // our own insert
  if (d.startsWith('\x1b') || d === '\t') { tsKnown = false; tsRender(); return; }
  for (const ch of d) {
    if (ch === '\r' || ch === '\n') { if (tsKnown) tsKeep(tsLine); tsLine = ''; tsKnown = true; }
    else if (ch === '\x7f' || ch === '\b') { if (tsKnown) tsLine = tsLine.slice(0, -1); }
    else if (ch === '\x03' || ch === '\x15') { tsLine = ''; tsKnown = true; }
    else if (ch === '\x17') { tsLine = tsLine.replace(/\S+\s*$/, ''); }            // Ctrl+W
    else if (ch === '\t' || ch === '\x1b' || ch < ' ') { if (ch !== '\x0c') tsKnown = false; }
    else tsLine += ch;
  }
  tsRender();
}

/* tsMatches(line) → up to 8 [cmd, desc, fromHistory] */
function tsMatches(line) {
  const q = line.toLowerCase();
  if (!q.trim()) return [];
  const vi = !(typeof currentLang === 'function' && currentLang() === 'en');
  const out = [], seen = new Set();
  const add = (c, desc, h) => { if (out.length < 8 && !seen.has(c) && c !== line) { seen.add(c); out.push([c, desc, h]); } };
  const hist = tsHistory();
  for (const c of hist) if (c.toLowerCase().startsWith(q)) add(c, '', true);
  for (const [c, dv, de] of TERM_DICT) if (c.toLowerCase().startsWith(q)) add(c, vi ? dv : de, false);
  // Then the start of words inside the command ("upg" → apt list --upgradable,
  // "sys fail" → systemctl --failed); each typed word needs 2+ letters.
  const words = q.trim().split(/\s+/);
  if (words.every(w => w.length >= 2)) {
    const parts = c => c.toLowerCase().split(/[^a-z0-9]+/).filter(Boolean);
    const hit = c => { const ps = parts(c); return words.every(w => { const k = w.replace(/^[^a-z0-9]+/, ''); return ps.some(x => x.startsWith(k)); }); };
    for (const c of hist) if (hit(c)) add(c, '', true);
    for (const [c, dv, de] of TERM_DICT) if (hit(c)) add(c, vi ? dv : de, false);
  }
  return out;
}

function tsRender() {
  if (_tsRaf) return;
  _tsRaf = requestAnimationFrame(() => {
    _tsRaf = 0;
    const box = document.getElementById('termSuggest');
    if (!box) return;
    // Not on the screen (yet): leave the row as it is, hidden for a password.
    if (tsKnown && tsLine && !tsShown()) return;
    const list = tsKnown ? tsMatches(tsLine) : [];
    box.classList.toggle('hidden', !list.length);
    if (!list.length) { box.innerHTML = ''; return; }
    const n = tsLine.length;
    box.innerHTML = list.map(([c, desc, h], i) => {
      const pre = c.toLowerCase().startsWith(tsLine.toLowerCase());
      const shown = pre ? `<b>${esc(c.slice(0, n))}</b>${esc(c.slice(n))}` : esc(c);
      return `<button class="term-sug" onpointerdown="event.preventDefault()" onclick="tsPick(${i})" data-c="${esc(c)}">
        ${h ? uiIcon('clock', 'h-3.5 w-3.5 shrink-0 opacity-60') : ''}<code>${shown}</code>${desc ? `<small>${esc(desc)}</small>` : ''}</button>`;
    }).join('');
    box.scrollLeft = 0;
  });
}

function tsPick(i) {
  const btn = document.querySelectorAll('#termSuggest .term-sug')[i];
  if (!btn) return;
  const c = btn.dataset.c;
  if (typeof termSend === 'function') termSend('\x15' + c);   // replaces the line; Enter still needed
  if (termState && termState.term) termState.term.focus();
}

function tsReset() { tsLine = ''; tsKnown = true; tsRender(); }

if (typeof module !== 'undefined') module.exports = { tsMatches, tsTrack, tsScreen, tsHistory, TERM_DICT, _set: (l) => { tsLine = l; } };
