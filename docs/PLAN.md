# Kế hoạch — Ubuntu Update

## v0.6.0 (chủ repo chốt 2026-12-08)

Làm **tất cả** các mục dưới đây trong bản v0.6.0, theo đúng thứ tự (bảng tiến trình trước). Xong mục nào thì gạch đi (`~~…~~`) và ghi commit; phát hành một lần khi xong cả bản (trước khi phát hành: ghi `CHANGELOG.md` → `[Unreleased]` bằng tiếng Anh).

1. **Bảng tiến trình khi cập nhật** (Cập nhật tất cả / cập nhật 1 gói / Xem trước)
   - Bảng (sheet) hiện ngay khi bấm: thanh % + các bước *Chuẩn bị → Tải gói (n/N, MB) → Giải nén / cài đặt (gói đang cài) → Cấu hình → Dọn dẹp → Xong*, thời gian đã chạy.
   - Lấy tiến trình thật từ apt: `apt-get -o APT::Status-Fd=3` (dòng `dlstatus:` / `pmstatus:` có % và tên gói) thay vì đoán từ log; gửi qua API `GET /api/status` (trường `progress {stage, percent, pkg, done, total}`) — giữ tương thích nếu sau này Home OS / AppManager hiển thị tiến trình (giống `progress` của AppManager `jobs`).
   - Đóng bảng vẫn chạy nền; mở lại trang thì hiện tiếp đúng bước; có nút xem log chi tiết (Terminal Log).
   - Kết thúc: tóm tắt số gói đã cập nhật / lỗi, có cần khởi động lại không (nút Khởi động lại); lỗi thì hiện dòng lỗi apt dễ hiểu + gợi ý (dpkg bị khoá, mất mạng, hết dung lượng).
   - Không cho bấm cập nhật lần 2 khi đang chạy (nút chuyển thành "Đang cập nhật… xem tiến trình").
2. **Tự cập nhật theo lịch**
   - Tuỳ chọn: chỉ bản vá bảo mật / mọi bản, ngày trong tuần + giờ (vd 03:00), bỏ qua gói đang giữ.
   - Tự khởi động lại khi `/var/run/reboot-required` có, trong khung giờ cho phép (tắt mặc định).
   - Ghi kết quả vào Lịch sử; lỗi thì không thử lại liên tục.
3. **Thông báo**
   - Kênh: ntfy, Telegram, Gotify, Webhook, Web Push (giống AppManager `notify.py` / `webpush.py`).
   - Sự kiện: có bản vá bảo mật mới, cập nhật xong / lỗi, cần khởi động lại, ổ đĩa sắp đầy, có phiên bản Ubuntu Update mới.
4. **Đăng nhập từ Home OS + nhúng trong Home OS**
   - Mã liên kết `hos_…`, vé v1 HMAC-SHA256 dùng 1 lần (≤ 120 s, nonce) giống AppManager `homeos_link.py` / OmniDrive.
   - `?embed=homeos&theme&accent&lang`: theo màu / sáng tối / kính / bo góc của Home OS, nút "‹ Home OS", ẩn thanh cuộn.
   - Cập nhật Ubuntu Update qua Home OS → AppManager (postMessage `homeos:update`).
5. **Changelog từng gói** trước khi cập nhật (`apt changelog <gói>` / ghi chú USN cho bản vá bảo mật), hiện trong cửa sổ xác nhận.
6. **API Token chỉ đọc** (`uu_…`, chỉ lưu SHA-256): `GET /api/v1/status` (số gói, bản vá bảo mật, cần khởi động lại) cho Home OS / Home Assistant / Uptime Kuma.
7. **Nhật ký thao tác (audit log)**: ai làm gì, lúc nào, từ IP nào (đăng nhập, đổi mật khẩu, 2FA, cập nhật, dọn rác, khởi động lại).
8. Mã dự phòng cho 2FA (10 mã dùng 1 lần) — hiện mất điện thoại chỉ còn cách `RESET_AUTH=1`.
9. Nâng cấp bản phát hành Ubuntu (`do-release-upgrade`) — chỉ hiện thông báo + hướng dẫn, không tự chạy.
10. Theo dõi kernel / livepatch, dung lượng `/boot`.

Ngôn ngữ: chỉ giữ **tiếng Anh + tiếng Việt** (chủ repo chốt 2026-12-08, không thêm ngôn ngữ khác). Mọi chữ mới phải có ở cả `I18N.en` và `I18N.vi` trong `static/js/i18n.js`.

## Cần chủ repo thử trên máy thật
- Build image Docker (CI) + chạy Host Mode trên Ubuntu thật: apt / snap / journalctl, trình dọn rác (đặc biệt Snap cũ, `autoremove`).
- iPhone PWA: thanh trạng thái đặc cùng màu header (phải xoá biểu tượng cũ rồi thêm lại vào màn hình chính).
- Chạy sau reverse proxy: đặt `TRUSTED_PROXIES`, kiểm tra khoá đăng nhập theo IP thật.
