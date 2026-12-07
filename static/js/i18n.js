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
    read_license: 'Đọc đầy đủ giấy phép'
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
    read_license: 'Read the full license'
  }
};
function t(key) {
  const lang = (typeof draft !== 'undefined' && draft.language) || (current.settings && current.settings.language) || 'vi';
  return (I18N[lang] && I18N[lang][key]) || I18N.vi[key] || key;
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
}
