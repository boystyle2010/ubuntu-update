/* fixhelp.js — free, offline "Fix assistant". Recognises common apt / dpkg /
   system errors in a log or terminal output and explains them with commands to
   fix them. Nothing leaves the server; no AI service, no API key.
   Each rule: re (RegExp, may capture a name used as {1} in cmds), vi/en text,
   cmds [{c, vi, en, risk}] — commands are only inserted, never run. */

const FIX_RULES = [
  { id: 'dpkg_interrupted', re: /dpkg was interrupted|dpkg --configure -a' to correct|E: Sub-process .*dpkg.* was interrupted/i,
    vi: ['Lần cài trước bị ngắt giữa chừng', 'dpkg dừng khi đang cài (thường do Docker / máy khởi động lại giữa lúc cập nhật). apt sẽ từ chối mọi lệnh cho tới khi dpkg cài nốt.'],
    en: ['A previous install was interrupted', 'dpkg stopped half-way (often Docker or the machine restarted during an update). apt refuses every command until dpkg finishes.'],
    repair: true,
    cmds: [{ c: 'dpkg --configure -a', vi: 'Cài nốt các gói còn dở', en: 'Finish the half-installed packages' },
           { c: 'apt-get -f install -y', vi: 'Sửa phụ thuộc còn thiếu', en: 'Fix missing dependencies' }] },

  { id: 'lock', re: /Could not get lock|Unable to acquire the dpkg frontend lock|Unable to lock the administration directory|Waiting for cache lock/i,
    vi: ['apt đang bị chương trình khác dùng', 'Thường là unattended-upgrades (tự cập nhật của Ubuntu) hoặc một phiên apt khác. Đợi nó xong; đừng xoá file khoá bằng tay khi apt vẫn đang chạy.'],
    en: ['apt is in use by another program', 'Usually unattended-upgrades or another apt session. Let it finish; never delete the lock files while apt still runs.'],
    cmds: [{ c: "ps -eo pid,etime,cmd | grep -E 'apt|dpkg|unattended' | grep -v grep", vi: 'Xem chương trình nào đang giữ apt', en: 'See which program holds apt' },
           { c: 'systemctl status unattended-upgrades --no-pager', vi: 'Trạng thái tự cập nhật của Ubuntu', en: 'Status of Ubuntu automatic updates' }] },

  { id: 'broken_deps', re: /Unmet dependencies|you have held broken packages|Try 'apt --fix-broken install'|but it is not going to be installed|but .* is to be installed/i,
    vi: ['Phụ thuộc giữa các gói bị lệch', 'Có gói cần phiên bản khác của gói khác. apt thường tự sửa được; nếu vẫn lỗi, xem gói nào đang bị giữ (hold).'],
    en: ['Package dependencies do not match', 'A package needs another version of a different package. apt can usually fix it; if not, check held packages.'],
    cmds: [{ c: 'apt-get -f install -y', vi: 'Để apt tự sửa phụ thuộc', en: 'Let apt fix the dependencies' },
           { c: 'apt-mark showhold', vi: 'Liệt kê gói đang bị giữ', en: 'List held packages' },
           { c: 'apt-get update && apt-get full-upgrade -y', vi: 'Nâng cấp đầy đủ (có thể cài / gỡ gói phụ thuộc)', en: 'Full upgrade (may add / remove dependencies)', risk: true }] },

  { id: 'boot_full', re: /(No space left on device|not enough free space).*\/boot|\/boot.*(No space left|not enough free space)|update-initramfs: failed|gzip: stdout: No space left/i,
    vi: ['/boot đầy', 'Phân vùng /boot chứa nhiều kernel cũ nên không đủ chỗ cho kernel mới. Gỡ kernel cũ (giữ kernel đang chạy) rồi cài lại.'],
    en: ['/boot is full', 'The /boot partition holds old kernels, so the new kernel does not fit. Remove old kernels (the running one is kept), then retry.'],
    cmds: [{ c: 'df -h /boot', vi: 'Xem dung lượng /boot', en: 'Show /boot space' },
           { c: "dpkg -l 'linux-image-*' | grep ^ii; uname -r", vi: 'Kernel đã cài và kernel đang chạy', en: 'Installed kernels and the running one' },
           { c: 'apt-get autoremove --purge -y', vi: 'Gỡ kernel cũ không dùng', en: 'Remove unused old kernels', risk: true },
           { c: 'dpkg --configure -a', vi: 'Cài nốt kernel mới', en: 'Finish installing the new kernel' }] },

  { id: 'disk_full', re: /No space left on device|You don't have enough free space|Disk quota exceeded/i,
    vi: ['Ổ đĩa đầy', 'Không còn chỗ để tải hoặc giải nén gói. Dọn bộ nhớ đệm apt, log cũ và gói không dùng (hoặc dùng Dọn dẹp trong Cài đặt).'],
    en: ['Disk full', 'No room to download or unpack packages. Clear the apt cache, old logs and unused packages (or use Cleanup in Settings).'],
    cmds: [{ c: 'df -h', vi: 'Xem dung lượng các ổ', en: 'Show disk space' },
           { c: 'du -xh / --max-depth=2 2>/dev/null | sort -rh | head -20', vi: 'Thư mục chiếm nhiều chỗ nhất', en: 'Largest folders' },
           { c: 'apt-get clean', vi: 'Xoá gói đã tải (an toàn)', en: 'Delete downloaded packages (safe)' },
           { c: 'journalctl --vacuum-size=200M', vi: 'Giữ log hệ thống tối đa 200 MB', en: 'Keep at most 200 MB of system logs' },
           { c: 'docker system df', vi: 'Docker đang chiếm bao nhiêu', en: 'How much Docker uses' }] },

  { id: 'dns', re: /Temporary failure resolving|Could not resolve|Name or service not known|Temporary failure in name resolution/i,
    vi: ['Máy không phân giải được tên miền (DNS)', 'Máy có thể vẫn có mạng nhưng DNS hỏng, nên không tìm được máy chủ gói.'],
    en: ['The host cannot resolve names (DNS)', 'The network may work but DNS is broken, so the package servers cannot be found.'],
    cmds: [{ c: 'ping -c 3 1.1.1.1', vi: 'Có mạng Internet không (không cần DNS)', en: 'Is there Internet (no DNS needed)' },
           { c: 'resolvectl status | head -30', vi: 'Máy chủ DNS đang dùng', en: 'DNS servers in use' },
           { c: 'getent hosts archive.ubuntu.com', vi: 'Thử phân giải máy chủ gói', en: 'Try resolving the package server' }] },

  { id: 'network', re: /Failed to fetch|Unable to fetch some archives|Connection timed out|Network is unreachable|Could not connect to|Connection failed|Unable to connect to/i,
    vi: ['Không tải được gói', 'Mạng chậm / mất, hoặc máy chủ gói (mirror) đang lỗi. Thử lại sau, hoặc đổi mirror.'],
    en: ['Could not download packages', 'The network is down or slow, or the package mirror has problems. Retry later or switch the mirror.'],
    cmds: [{ c: 'ping -c 3 archive.ubuntu.com', vi: 'Kiểm tra kết nối tới máy chủ gói', en: 'Check the package server' },
           { c: 'apt-get update', vi: 'Tải lại danh sách gói', en: 'Reload the package lists' },
           { c: 'apt-get install -y --fix-missing', vi: 'Thử tải lại gói bị thiếu', en: 'Retry the missing packages' }] },

  { id: 'hash', re: /Hash Sum mismatch|File has unexpected size|Mirror sync in progress|Clearsigned file isn't valid/i,
    vi: ['Danh sách gói tải về bị hỏng', 'Mirror đang đồng bộ hoặc có proxy / bộ nhớ đệm trả file cũ. Xoá danh sách đã tải rồi tải lại.'],
    en: ['Downloaded package lists are broken', 'The mirror is syncing, or a proxy / cache returns old files. Clear the lists and download them again.'],
    cmds: [{ c: 'apt-get clean && rm -rf /var/lib/apt/lists/* && apt-get update', vi: 'Xoá và tải lại danh sách gói (an toàn)', en: 'Clear and reload the package lists (safe)' }] },

  { id: 'gpg', re: /NO_PUBKEY\s+([0-9A-F]{8,})|EXPKEYSIG\s+([0-9A-F]{8,})|is not signed|The following signatures couldn't be verified|KEYEXPIRED/i,
    vi: ['Kho phần mềm thiếu hoặc hết hạn khoá ký', 'Một kho bên thứ ba (Docker, NodeSource, …) đổi khoá ký. Tải lại khoá theo hướng dẫn của chính hãng đó, hoặc tắt kho nếu không còn dùng.'],
    en: ['A repository key is missing or expired', 'A third-party repository (Docker, NodeSource, …) changed its signing key. Re-add the key from the vendor’s own guide, or disable the repository if unused.'],
    cmds: [{ c: 'apt-get update 2>&1 | grep -iE "NO_PUBKEY|EXPKEYSIG|not signed" -B1', vi: 'Kho nào đang lỗi khoá', en: 'Which repository has the key error' },
           { c: 'ls -l /etc/apt/sources.list.d/ /etc/apt/keyrings/ 2>/dev/null', vi: 'Các kho và khoá đã thêm', en: 'Added repositories and keys' }] },

  { id: 'no_release', re: /does not have a Release file|404\s+Not Found|no longer has a Release file|Release file .* is not valid yet/i,
    vi: ['Kho phần mềm không còn hợp lệ', 'Kho không có bản cho phiên bản Ubuntu này (thường là kho bên thứ ba sau khi nâng cấp Ubuntu, hoặc bản Ubuntu đã hết hỗ trợ). Sửa hoặc tắt kho đó.'],
    en: ['A repository is no longer valid', 'The repository has nothing for this Ubuntu release (often a third-party repository after a release upgrade, or an end-of-life release). Fix or disable it.'],
    cmds: [{ c: 'apt-get update 2>&1 | grep -iE "Release file|404" ', vi: 'Kho nào báo lỗi', en: 'Which repository fails' },
           { c: 'grep -rn "^deb\\|^URIs\\|^Suites" /etc/apt/sources.list /etc/apt/sources.list.d/ 2>/dev/null', vi: 'Danh sách kho đang bật', en: 'Enabled repositories' },
           { c: 'lsb_release -a', vi: 'Phiên bản Ubuntu', en: 'Ubuntu release' }] },

  { id: 'clock', re: /is not valid yet \(invalid for another|Release file .* is expired|certificate is not yet valid/i,
    vi: ['Đồng hồ máy bị sai', 'Giờ trên máy lệch nhiều nên chữ ký / chứng chỉ bị coi là chưa có hiệu lực. Bật đồng bộ giờ.'],
    en: ['The clock is wrong', 'The host time is far off, so signatures / certificates look not valid yet. Turn on time sync.'],
    cmds: [{ c: 'timedatectl', vi: 'Giờ hiện tại và đồng bộ giờ', en: 'Current time and sync status' },
           { c: 'timedatectl set-ntp true', vi: 'Bật đồng bộ giờ tự động', en: 'Turn on automatic time sync' }] },

  { id: 'overwrite', re: /trying to overwrite '([^']+)', which is also in package ([a-z0-9.+\-]+)/i,
    vi: ['Hai gói cùng chứa một file', 'Gói mới muốn ghi đè file thuộc gói "{2}". Thường do trộn kho (PPA) — cách sửa an toàn nhất là gỡ / cập nhật gói "{2}" trước.'],
    en: ['Two packages contain the same file', 'The new package wants to overwrite a file of "{2}". Usually mixed repositories (PPAs) — the safest fix is to update or remove "{2}" first.'],
    cmds: [{ c: 'apt-cache policy {2}', vi: 'Gói {2} đến từ kho nào', en: 'Where {2} comes from' },
           { c: 'apt-get -o Dpkg::Options::=--force-overwrite -f install -y', vi: 'Cho phép ghi đè file (chỉ khi chắc chắn)', en: 'Allow the overwrite (only when sure)', risk: true }] },

  { id: 'kernel_cfg', re: /^\s*(linux-(?:image|modules|headers|generic|main-modules)[a-z0-9.+\-]*)\s*$|dpkg: error processing package (linux-[a-z0-9.+\-]+)|update-initramfs:|mkinitramfs:|dkms (?:build|autoinstall)/i,
    vi: ['Script cài kernel không chạy xong', 'Gói kernel hoặc module (zfs, v4l2loopback) lỗi lúc cấu hình. Lý do nằm trong log apt, thường là /boot đầy hoặc module không biên dịch được. journalctl của cả máy không phải log này.'],
    en: ['The kernel install script failed', 'A kernel or module package (zfs, v4l2loopback) failed while configuring. The reason is in the apt log, often a full /boot or a module that did not build. The system journal is not that log.'],
    cmds: [{ c: 'tail -n 120 /var/log/apt/term.log', vi: 'Log cài đặt thật của apt', en: 'The real apt install log' },
           { c: 'df -h / /boot', vi: 'Dung lượng ổ và /boot', en: 'Space on / and /boot' },
           { c: 'dpkg --configure -a', vi: 'Cài lại các gói còn dở', en: 'Configure the unfinished packages' }] },

  { id: 'dpkg_error', re: /Sub-process \/usr\/bin\/dpkg returned an error code|Errors were encountered while processing|subprocess installed (?:post-installation|pre-removal|post-removal) script returned error exit status/i,
    vi: ['Một gói cài không thành công', 'Script cài đặt của gói báo lỗi (gói thường ghi ngay phía trên dòng lỗi). Cài nốt bằng dpkg rồi xem log chi tiết nếu vẫn lỗi.'],
    en: ['A package failed to install', 'The package’s install script failed (the package is usually named just above). Finish with dpkg, then read the detailed log if it still fails.'],
    cmds: [{ c: 'dpkg --configure -a', vi: 'Cài nốt các gói còn dở', en: 'Finish half-installed packages' },
           { c: 'dpkg --audit', vi: 'Gói nào đang hỏng', en: 'Which packages are broken' },
           { c: 'tail -n 80 /var/log/apt/term.log', vi: 'Log cài đặt thật của apt', en: 'The real apt install log' }] },

  { id: 'docker_daemon', re: /Cannot connect to the Docker daemon|docker\.service: (Failed|Main process exited)|Job for docker\.service failed/i,
    vi: ['Docker không chạy', 'Docker vừa được cập nhật hoặc gặp lỗi khi khởi động. Xem lỗi rồi khởi động lại dịch vụ.'],
    en: ['Docker is not running', 'Docker was just updated or failed to start. Read the error, then restart the service.'],
    cmds: [{ c: 'systemctl status docker --no-pager | head -20', vi: 'Trạng thái Docker', en: 'Docker status' },
           { c: 'journalctl -u docker -b --no-pager | tail -40', vi: 'Log Docker', en: 'Docker log' },
           { c: 'systemctl restart docker', vi: 'Khởi động lại Docker (mọi container khởi động lại)', en: 'Restart Docker (every container restarts)', risk: true }] },

  { id: 'service_failed', re: /Job for ([\w@.\-]+)\.service failed|([\w@.\-]+)\.service: Failed with result|Failed to start ([^.\n]+)\./i,
    vi: ['Một dịch vụ không khởi động được', 'Dịch vụ "{1}" lỗi khi khởi động (thường do file cấu hình). Đọc log của nó.'],
    en: ['A service failed to start', 'The service "{1}" failed to start (often a config file). Read its log.'],
    cmds: [{ c: 'systemctl --failed --no-pager', vi: 'Các dịch vụ đang lỗi', en: 'Failed services' },
           { c: 'journalctl -u {1} -b --no-pager | tail -40', vi: 'Log của {1}', en: 'Log of {1}' }] },

  { id: 'kept_back', re: /The following packages have been kept back|have been kept back:/i,
    vi: ['Một số gói được "giữ lại"', 'Thường là cập nhật theo từng đợt (phased updates) của Ubuntu — bình thường, vài ngày sau sẽ tự cài. Hoặc gói cần thêm gói mới.'],
    en: ['Some packages were kept back', 'Usually Ubuntu phased updates — normal, they install in a few days. Or the package needs new dependencies.'],
    cmds: [{ c: 'apt list --upgradable 2>/dev/null', vi: 'Gói còn chờ cập nhật', en: 'Packages still waiting' },
           { c: 'apt-get install --only-upgrade -y <tên-gói>', vi: 'Cài riêng một gói (thay <tên-gói>)', en: 'Install one package (replace <tên-gói>)' }] },

  { id: 'not_found_pkg', re: /Unable to locate package ([a-z0-9.+\-]+)|Package '([a-z0-9.+\-]+)' has no installation candidate/i,
    vi: ['Không tìm thấy gói', 'Gói "{1}" không có trong các kho đang bật (sai tên, hoặc chưa apt update).'],
    en: ['Package not found', 'The package "{1}" is not in the enabled repositories (wrong name, or apt update not run).'],
    cmds: [{ c: 'apt-get update', vi: 'Tải lại danh sách gói', en: 'Reload the package lists' },
           { c: 'apt-cache search {1} | head -20', vi: 'Tìm gói có tên gần giống', en: 'Search similar names' }] },

  { id: 'cmd_not_found', re: /(?:bash|sh): (?:line \d+: )?([\w.\-]+): command not found|Command '([\w.\-]+)' not found/i,
    vi: ['Lệnh không tồn tại', 'Máy chưa cài chương trình "{1}", hoặc nó là snap (thử đường dẫn /snap/bin).'],
    en: ['Command not found', 'The program "{1}" is not installed, or it is a snap (try /snap/bin).'],
    cmds: [{ c: 'ls /snap/bin 2>/dev/null | grep -i {1}', vi: 'Có phải snap không', en: 'Is it a snap' },
           { c: 'apt-cache search --names-only {1} | head', vi: 'Gói nào cung cấp lệnh này', en: 'Which package provides it' }] },

  { id: 'readonly', re: /Read-only file system/i,
    vi: ['Ổ đĩa đang ở chế độ chỉ đọc', 'Hệ thống tự chuyển sang chỉ đọc khi ổ có lỗi. Xem log kernel; thường cần kiểm tra ổ (fsck) khi khởi động lại.'],
    en: ['The file system is read-only', 'Linux switches to read-only after disk errors. Read the kernel log; a disk check (fsck) at reboot is usually needed.'],
    cmds: [{ c: 'dmesg -T | grep -iE "error|ext4|xfs|I/O" | tail -20', vi: 'Lỗi ổ đĩa trong log kernel', en: 'Disk errors in the kernel log' },
           { c: "findmnt -no OPTIONS /", vi: 'Ổ gốc đang gắn với tuỳ chọn nào', en: 'Mount options of /' }] },

  { id: 'oom', re: /Out of memory|Cannot allocate memory|oom-kill|Killed process \d+/i,
    vi: ['Hết bộ nhớ (RAM)', 'Một chương trình bị hệ thống dừng vì thiếu RAM. Xem ai dùng nhiều nhất; có thể thêm swap.'],
    en: ['Out of memory', 'A program was killed because RAM ran out. See what uses the most; consider adding swap.'],
    cmds: [{ c: 'free -h', vi: 'RAM và swap', en: 'RAM and swap' },
           { c: 'ps -eo pid,%mem,rss,cmd --sort=-%mem | head -10', vi: 'Chương trình dùng nhiều RAM nhất', en: 'Top memory users' },
           { c: 'dmesg -T | grep -i "killed process" | tail', vi: 'Chương trình nào đã bị dừng', en: 'What was killed' }] },

  { id: 'reboot_required', re: /\*\*\* System restart required \*\*\*|reboot-required/i,
    vi: ['Cần khởi động lại máy', 'Kernel hoặc thư viện hệ thống mới chỉ có hiệu lực sau khi khởi động lại.'],
    en: ['A restart is required', 'The new kernel or system libraries take effect after a restart.'],
    cmds: [{ c: 'cat /var/run/reboot-required.pkgs 2>/dev/null', vi: 'Gói nào cần khởi động lại', en: 'Which packages need it' }] },

  { id: 'conffile', re: /Configuration file '([^']+)'|\*\*\* [^ ]+ \(Y\/I\/N\/O\/D\/Z\)/i,
    vi: ['Gói hỏi giữ hay thay file cấu hình', 'Bạn đã sửa "{1}" và bản mới cũng đổi file đó. Ubuntu Update luôn giữ file của bạn; bản mới được lưu thành .dpkg-dist để so sánh.'],
    en: ['A package asks about a config file', 'You changed "{1}" and the new version changes it too. Ubuntu Update keeps your file; the new one is saved as .dpkg-dist.'],
    cmds: [{ c: 'find /etc -name "*.dpkg-dist" -o -name "*.dpkg-new" 2>/dev/null', vi: 'File cấu hình bản mới để so sánh', en: 'New config files to compare' }] },

  { id: 'permission', re: /Permission denied|Operation not permitted|are you root\?/i,
    vi: ['Không đủ quyền', 'Lệnh cần quyền root, hoặc file bị khoá (chattr), hoặc thao tác bị chặn trong container.'],
    en: ['Permission denied', 'The command needs root, or the file is locked (chattr), or the action is blocked in a container.'],
    cmds: [{ c: 'id', vi: 'Đang chạy bằng tài khoản nào', en: 'Which user runs this' }] },
];

// Safe, read-only commands offered when nothing known matched.
const FIX_GENERIC = [
  { c: 'dpkg --audit', vi: 'Gói nào đang hỏng', en: 'Broken packages' },
  { c: 'systemctl --failed --no-pager', vi: 'Dịch vụ đang lỗi', en: 'Failed services' },
  { c: 'journalctl -p err -b --no-pager | tail -40', vi: 'Lỗi hệ thống gần đây', en: 'Recent system errors' },
  { c: 'df -h', vi: 'Dung lượng ổ', en: 'Disk space' },
];

const ANSI_RE = /\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[()][A-Z0-9]|\r/g;

/* analyzeFix(text) → [{rule, args, line}] — the matched rules, most specific
   first (rule order), each once, with the line that matched. */
function analyzeFix(text) {
  const lines = String(text || '').replace(ANSI_RE, '').split('\n').slice(-600);
  const found = [];
  const seen = new Set();
  for (const rule of FIX_RULES) {
    for (let i = lines.length - 1; i >= 0; i--) {
      const m = lines[i].match(rule.re);
      if (!m) continue;
      if (seen.has(rule.id)) break;
      seen.add(rule.id);
      const caps = m.slice(1).filter(x => x !== undefined);
      found.push({ rule, args: caps, line: lines[i].trim().slice(0, 300) });
      break;
    }
  }
  // dpkg_interrupted already says what the generic dpkg error says.
  if (seen.has('boot_full')) return found.filter(f => f.rule.id !== 'dpkg_error' && f.rule.id !== 'disk_full' && f.rule.id !== 'kernel_cfg');
  if (seen.has('dpkg_interrupted') || seen.has('kernel_cfg')) return found.filter(f => f.rule.id !== 'dpkg_error');
  if (seen.has('dns')) return found.filter(f => f.rule.id !== 'network');
  return found;
}

const SAFE_ARG = /^[A-Za-z0-9@._+\-\/:]{1,120}$/;
function fixFill(s, args) {
  return s.replace(/\{(\d)\}/g, (_, n) => {
    const v = args[+n - 1] !== undefined ? args[+n - 1] : args[0];
    return v && SAFE_ARG.test(v) ? v : '<?>';
  });
}

function fixLang() { return (typeof currentLang === 'function' && currentLang() === 'en') ? 'en' : 'vi'; }

function fixCmdRow(cmd, args) {
  const l = fixLang();
  const c = fixFill(cmd.c, args || []);
  const termOn = window.termEnabled && window.termEnabled();
  return `<div class="fix-cmd ${cmd.risk ? 'risk' : ''}">
    <p class="text-[.74rem] font-semibold ${cmd.risk ? 'text-amber-500' : 'muted'}">${cmd.risk ? DLG_ICONS.warn.replace('<svg ', '<svg class="mr-1 inline h-3.5 w-3.5 align-[-2px]" ') : ''}${esc(fixFill(cmd[l], args || []))}</p>
    <div class="mt-1 flex items-start gap-1.5">
      <code class="fix-code min-w-0 flex-1">${esc(c)}</code>
      <button class="btn glass-ctl h-9 shrink-0 px-2.5" onclick="copyText(this.dataset.c, t('copied'), this.previousElementSibling)" data-c="${esc(c)}" aria-label="${esc(t('copy'))}">${uiIcon('copy', 'h-4 w-4')}</button>
      ${termOn ? `<button class="btn btn-accent h-9 shrink-0 gap-1 px-2.5 text-[.74rem]" onclick="fixInsert(this.dataset.c)" data-c="${esc(c)}">${uiIcon('terminal', 'h-4 w-4')}<span>${esc(t('fix_insert'))}</span></button>` : ''}
    </div>
  </div>`;
}

let _fixSheet = null;
/* openFixHelp(text, source) — source: 'terminal' | 'update' | 'log'. */
function openFixHelp(text, source) {
  const l = fixLang();
  const found = analyzeFix(text);
  const cards = found.map(f => {
    const [title, desc] = f.rule[l];
    return `<div class="tile mt-3 p-3.5" data-fix="${esc(f.rule.id)}">
      <b class="block text-[.92rem]">${esc(fixFill(title, f.args))}</b>
      <p class="muted mt-1 text-[.78rem] leading-relaxed">${esc(fixFill(desc, f.args))}</p>
      <pre class="mt-2 max-h-16 overflow-auto whitespace-pre-wrap break-words r-inner p-2 font-mono text-[.68rem]" style="background:var(--subtle-2)">${esc(f.line)}</pre>
      ${f.rule.repair && current.mode_code === 'host' ? `<button class="btn btn-accent mt-2.5 w-full py-2.5 text-[.84rem]" onclick="closeFixHelp();repairDpkg()">${esc(t('dpkg_repair_btn'))}</button>` : ''}
      <div class="mt-2 space-y-2.5">${f.rule.cmds.map(c => fixCmdRow(c, f.args)).join('')}</div>
    </div>`;
  }).join('');
  const none = `<div class="tile mt-3 p-3.5">
      <b class="block text-[.9rem]">${esc(t('fix_none'))}</b>
      <p class="muted mt-1 text-[.78rem] leading-relaxed">${esc(t('fix_none_sub'))}</p>
      <div class="mt-2 space-y-2.5">${FIX_GENERIC.map(c => fixCmdRow(c, [])).join('')}</div>
    </div>`;
  closeFixHelp();
  _fixSheet = uiSheet(`
    <div class="flex items-center gap-3">
      <span class="app-tile t-green">${uiIcon('diagnose', '')}</span>
      <div class="min-w-0 flex-1"><h3 class="truncate text-[1.02rem] font-bold">${esc(t('fix_title'))}</h3>
        <p class="muted text-[.74rem]">${esc(found.length ? tf('fix_found_n', { n: found.length }) : t('fix_scanned'))}</p></div>
      <button data-close class="round-btn sm" aria-label="${esc(t('close'))}">${uiIcon('close', 'rb-ic')}</button>
    </div>
    <div class="fix-body mt-1 max-h-[64vh] overflow-y-auto overscroll-contain">${found.length ? cards : none}</div>
    <p class="faint mt-3 text-[.7rem] leading-snug">${esc(t('fix_note'))}</p>`, '!max-w-[480px] fix-sheet');
  _fixSheet.el.dataset.source = source || '';
}

function closeFixHelp() { if (_fixSheet) { _fixSheet.close(); _fixSheet = null; } }

function fixInsert(cmd) {
  closeFixHelp();
  if (window.termInsert) window.termInsert(cmd);
}

if (typeof module !== 'undefined') module.exports = { analyzeFix, fixFill, FIX_RULES };
