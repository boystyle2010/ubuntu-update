/* i18n.js — Tiếng Việt / English (tách khỏi index.html) */
const I18N = {
  vi: {
    app_title: 'Cập nhật<br>Ubuntu',
    subtitle: 'Giao diện dịu mắt — xem gói nào có bản mới và cập nhật máy host bằng một chạm.',
    loading: 'Đang tải…', settings: 'Cài đặt', display: 'Hiển thị',
    pwa_title: 'Thêm app vào màn hình chính',
    pwa_sub: 'Mở như app thật, không cần mở trình duyệt mỗi lần.',
    install_app: 'Cài đặt app',
    pwa_show_again: 'Hiện lại thông báo thêm vào màn hình chính',
    pwa_dismissed_note: '— đã tắt, bấm để hiện lại.',
    pwa_hint: 'Trên iPhone/iPad: bấm nút Chia sẻ ở dưới Safari → Thêm vào Màn hình chính. Trên Android/Chrome: bấm Cài đặt app ở trên, hoặc menu ⋮ → Cài đặt ứng dụng.',
    check: 'Kiểm tra', update_all: 'Cập nhật tất cả', preview: 'Xem trước',
    search_ph: 'Tìm gói…  (⌘K)', all: 'Tất cả', security: 'Bảo mật', other: 'Khác',
    history: 'Lịch sử', log: 'Nhật ký', security_badge: 'Bảo mật', update: 'Cập nhật', hold: 'Giữ lại',
    settings_sub: 'Để Ubuntu Update chạy theo ý bạn',
    dark_mode: 'Chế độ tối', dark_mode_sub: 'Chạm để đổi giao diện',
    personalization: 'Cá nhân hoá', general: 'Chung',
    storage: 'Lưu trữ & SSD', notifications: 'Thông báo',
    appearance: 'Giao diện', language: 'Ngôn ngữ', general_row: 'Chung',
    theme_color: 'Màu chủ đề', text_size: 'Cỡ chữ', ui_style: 'Kiểu giao diện',
    glass_material: 'Chất liệu kính', glass_blur: 'Độ mờ kính', surface_opacity: 'Độ đặc bề mặt',
    about: 'Giới thiệu', about_desc: 'Xem gói nào có bản mới và cập nhật máy host Ubuntu Server bằng một chạm — không cần chạy lệnh trên Terminal.',
    source_code: 'Mã nguồn', releases_changelog: 'Releases & changelog', ghcr_image: 'GHCR image',
    report_bug: 'Báo lỗi / đề xuất tính năng',
    license_title: 'Giấy phép MIT', license_text: 'Được dùng, sao chép, sửa đổi và phân phối miễn phí, miễn là giữ lại thông báo bản quyền và giấy phép. Cung cấp “nguyên trạng”, không bảo hành dưới bất kỳ hình thức nào.',
    read_license: 'Đọc đầy đủ giấy phép',
    // --- Main page (used to be hard-coded Vietnamese; now every string goes through i18n) ---
    managing: 'Đang quản lý',
    mode_host: 'HOST — máy Ubuntu Server thật',
    mode_container: 'CONTAINER — chỉ trong container',
    kernel: 'Kernel', uptime: 'Uptime', disk: 'Ổ đĩa',
    reboot_title: 'Cần khởi động lại máy host',
    reboot_desc: 'Đã cài kernel / thư viện hệ thống mới. Khởi động lại để áp dụng.',
    reboot_btn: 'Khởi động lại',
    stat_new: 'Gói có bản mới', stat_sec: 'Bản vá bảo mật', stat_last: 'Lần kiểm tra cuối', stat_state: 'Trạng thái',
    check_updates: 'Kiểm tra cập nhật', checking: 'Đang kiểm tra…', updating: 'Đang cập nhật…',
    updating_pkg: 'Đang cập nhật: ', ready: 'Sẵn sàng', never: 'Chưa có',
    updates_n: 'bản mới', uptodate: 'Host đã mới nhất',
    no_history: 'Chưa có lịch sử.', history_title: 'Lịch sử cập nhật', refresh: 'Làm mới',
    log_title: 'Nhật ký',
    log_hint: 'Nếu cập nhật lỗi, xem log ở đây. Lỗi hay gặp nhất: container chưa chạy privileged + pid: host.',
    list_updates: 'Có bản mới', packages: 'gói', excluded: 'gói bị loại trừ',
    no_match: 'Không có gói nào phù hợp',
    no_match_hint: 'Thử đổi bộ lọc hoặc bấm “Kiểm tra cập nhật”.',
    preview_title: 'Xem trước (dry-run) — chưa cài gì cả',
    close: 'Đóng', save: 'Lưu',
    confirm_all: 'Cập nhật tất cả {n} gói TRÊN HOST?',
    confirm_one: 'Cập nhật gói {pkg} TRÊN HOST?',
    confirm_hold: 'Giữ gói {pkg} lại (apt-mark hold), không cập nhật nữa?',
    confirm_clean: 'Dọn gói thừa trên host (autoremove + autoclean)?',
    confirm_reboot: 'Khởi động lại máy HOST ngay bây giờ?',
    reboot_wait: 'Máy host sẽ khởi động lại. Chờ 1-2 phút rồi mở lại trang này.',
    save_failed: 'Lưu cài đặt thất bại.',
    simulating: 'Đang chạy apt-get -s upgrade…',
    no_preview: 'Không có gì để xem trước.',
    footer_note: 'Go + Tailwind CSS 4 • Font Ubuntu Sans • Chế độ dịu mắt bật mặc định',
    // --- Status message codes (backend sends message_code; frontend translates) ---
    msg_checking_host: 'Đang kiểm tra cập nhật trên HOST…',
    msg_check_failed: 'apt-get update trên host bị lỗi — xem log. Kiểm tra container có privileged + pid: host chưa.',
    msg_found_n: 'Tìm thấy {n} gói có bản mới trên HOST ({sec} bảo mật).',
    msg_uptodate: 'HOST đã cập nhật mới nhất. Không có gói nào cần cập nhật.',
    msg_upgrade_done: 'Cập nhật HOST xong.',
    msg_upgrade_failed: 'Cập nhật HOST có lỗi, xem log bên dưới.',
    msg_initial: 'Chưa kiểm tra lần nào. Bấm nút Kiểm tra cập nhật.',
    // --- Settings (used to be hard-coded English) ---
    check_interval: 'Khoảng thời gian kiểm tra',
    auto_sec: 'Tự cài bản vá bảo mật',
    confirm_before: 'Hỏi trước khi cập nhật',
    notify_reboot: 'Báo khi cần khởi động lại',
    excluded_title: 'Gói loại trừ', none_excluded: 'Không loại trừ gói nào.',
    held_title: 'Gói đang giữ', none_held: 'Không giữ gói nào.',
    add: 'Thêm', unhold: 'Bỏ giữ', cleanup: 'Dọn dẹp',
    storage_sub: 'Thư mục dữ liệu, dọn SSD, sao lưu app',
    notif_on: '1 kênh đang bật', notif_off: 'Tắt',
    auto_update_every: 'Tự cập nhật • kiểm tra mỗi {h} giờ',
    update_avail: 'Có bản mới • {n} gói',
    pwa_http: 'HTTP — PWA bị chặn. Trên iPhone: Chia sẻ → Thêm vào Màn hình chính. Trên Android/Chrome: cần HTTPS.',
    pwa_unsupported: 'Trình duyệt này không hỗ trợ Service Worker / PWA ở địa chỉ hiện tại.',
    pwa_no_button: 'Trình duyệt chưa hiện nút cài đặt. Thử menu ⋮ → “Cài đặt ứng dụng” / “Install app”.'
  },
  en: {
    app_title: 'Ubuntu<br>Update',
    subtitle: 'Soft on the eyes — see which packages have updates and update the host in one tap.',
    loading: 'Loading…', settings: 'Settings', display: 'Display',
    pwa_title: 'Add app to Home Screen',
    pwa_sub: 'Open it like a real app, no browser needed.',
    install_app: 'Install app',
    pwa_show_again: 'Show the add-to-Home-Screen notice again',
    pwa_dismissed_note: '— dismissed, tap to show again.',
    pwa_hint: 'On iPhone/iPad: tap Share in Safari → Add to Home Screen. On Android/Chrome: tap Install app above, or menu ⋮ → Install app.',
    check: 'Check', update_all: 'Update all', preview: 'Preview',
    search_ph: 'Search packages…  (⌘K)', all: 'All', security: 'Security', other: 'Other',
    history: 'History', log: 'Log', security_badge: 'Security', update: 'Update', hold: 'Hold',
    settings_sub: 'Make Ubuntu Update work your way',
    dark_mode: 'Dark Mode', dark_mode_sub: 'Tap to switch the look',
    personalization: 'Personalization', general: 'General',
    storage: 'Storage & SSD', notifications: 'Notifications',
    appearance: 'Appearance', language: 'Language', general_row: 'General',
    theme_color: 'Theme color', text_size: 'Text size', ui_style: 'UI style',
    glass_material: 'Glass material', glass_blur: 'Glass blur', surface_opacity: 'Surface opacity',
    about: 'About', about_desc: 'See which packages have updates and update the Ubuntu Server host in one tap — no Terminal commands needed.',
    source_code: 'Source code', releases_changelog: 'Releases & changelog', ghcr_image: 'GHCR image',
    report_bug: 'Report a bug / request a feature',
    license_title: 'MIT License', license_text: 'Free to use, copy, modify and distribute, provided the copyright notice and license are kept. Provided “as is”, without warranty of any kind.',
    read_license: 'Read the full license',
    // --- Main page (used to be hard-coded Vietnamese; now every string goes through i18n) ---
    managing: 'Managing',
    mode_host: 'HOST — real Ubuntu Server',
    mode_container: 'CONTAINER — container only',
    kernel: 'Kernel', uptime: 'Uptime', disk: 'Disk',
    reboot_title: 'Host reboot required',
    reboot_desc: 'A new kernel / system libraries were installed. Reboot to apply them.',
    reboot_btn: 'Reboot now',
    stat_new: 'Packages with updates', stat_sec: 'Security patches', stat_last: 'Last checked', stat_state: 'Status',
    check_updates: 'Check for updates', checking: 'Checking…', updating: 'Updating…',
    updating_pkg: 'Updating: ', ready: 'Ready', never: 'Never',
    updates_n: 'updates available', uptodate: 'Host is up to date',
    no_history: 'No history yet.', history_title: 'Update history', refresh: 'Refresh',
    log_title: 'Log',
    log_hint: 'If an update fails, check the log here. Most common cause: the container is not running privileged + pid: host.',
    list_updates: 'Updates available', packages: 'packages', excluded: 'excluded',
    no_match: 'No matching packages',
    no_match_hint: 'Try a different filter or tap “Check for updates”.',
    preview_title: 'Preview (dry-run) — nothing installed yet',
    close: 'Close', save: 'Save',
    confirm_all: 'Update all {n} packages ON THE HOST?',
    confirm_one: 'Update package {pkg} ON THE HOST?',
    confirm_hold: 'Hold package {pkg} (apt-mark hold) and skip it from now on?',
    confirm_clean: 'Clean up unused packages on the host (autoremove + autoclean)?',
    confirm_reboot: 'Reboot the HOST now?',
    reboot_wait: 'The host will reboot. Wait 1–2 minutes, then reopen this page.',
    save_failed: 'Save settings failed.',
    simulating: 'Running apt-get -s upgrade…',
    no_preview: 'Nothing to preview.',
    footer_note: 'Go + Tailwind CSS 4 • Ubuntu Sans font • Soft mode on by default',
    // --- Status message codes (backend sends message_code; frontend translates) ---
    msg_checking_host: 'Checking for updates on the HOST…',
    msg_check_failed: 'apt-get update failed on the host — see the log. Check that the container runs privileged + pid: host.',
    msg_found_n: 'Found {n} packages with updates on the HOST ({sec} security).',
    msg_uptodate: 'The HOST is fully up to date. No packages need updating.',
    msg_upgrade_done: 'HOST update finished.',
    msg_upgrade_failed: 'HOST update failed, see the log below.',
    msg_initial: 'No check yet. Tap Check for updates.',
    // --- Settings (used to be hard-coded English) ---
    check_interval: 'Check interval',
    auto_sec: 'Auto-install security patches',
    confirm_before: 'Confirm before updating',
    notify_reboot: 'Notify when a reboot is needed',
    excluded_title: 'Excluded packages', none_excluded: 'None excluded.',
    held_title: 'Held packages', none_held: 'None held.',
    add: 'Add', unhold: 'Unhold', cleanup: 'Clean up',
    storage_sub: 'Data folders, SSD cleanup, app backups',
    notif_on: '1 channel on', notif_off: 'Off',
    auto_update_every: 'Auto-update · check every {h} h',
    update_avail: 'Update available · {n} packages',
    pwa_http: 'HTTP — PWA is blocked. On iPhone: Share → Add to Home Screen. On Android/Chrome: HTTPS is required.',
    pwa_unsupported: 'This browser does not support Service Worker / PWA at this address.',
    pwa_no_button: 'The browser has not shown the install button yet. Try menu ⋮ → “Install app”.'
  }
};
function t(key) {
  const lang = (typeof draft !== 'undefined' && draft.language) || (current.settings && current.settings.language) || 'vi';
  return (I18N[lang] && I18N[lang][key]) || I18N.vi[key] || key;
}
// t() with {placeholder} interpolation, e.g. tf('confirm_all', {n: 7})
function tf(key, vars) {
  let s = t(key);
  if (vars) for (const k in vars) s = s.split('{' + k + '}').join(String(vars[k]));
  return s;
}
function applyLanguage(lang) {
  const l = I18N[lang] ? lang : 'vi';
  document.documentElement.lang = l;
  document.querySelectorAll('[data-i18n]').forEach(el => {
    const k = el.dataset.i18n;
    if (I18N[l][k] !== undefined) el.innerHTML = I18N[l][k];
  });
  const q = document.getElementById('q');
  if (q) q.placeholder = I18N[l].search_ph;
}
function setLangVal(l) {
  draft.language = l;
  applyLanguage(l);
  applyAppearance();
  renderSettings();
  // Re-render the main page too: status pill, buttons, package list and
  // list title are drawn by render() — without this they stayed in the
  // old language until the next 3s auto-refresh (and hard-coded strings
  // never changed at all, which was the language bug).
  if (typeof render === 'function') render();
}
