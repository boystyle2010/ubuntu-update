# Kế hoạch — Ubuntu Update

Việc đề xuất sau bản v0.5.0 (2026-12-08). Làm theo thứ tự ưu tiên; xong việc nào thì gạch đi và ghi phiên bản.

## Ưu tiên cao
1. **Tự cập nhật theo lịch**
   - Tuỳ chọn: chỉ bản vá bảo mật / mọi bản, ngày trong tuần + giờ (vd 03:00), bỏ qua gói đang giữ.
   - Tự khởi động lại khi `/var/run/reboot-required` có, trong khung giờ cho phép (tắt mặc định).
   - Ghi kết quả vào Lịch sử; lỗi thì không thử lại liên tục.
2. **Thông báo**
   - Kênh: ntfy, Telegram, Gotify, Webhook, Web Push (giống AppManager `notify.py` / `webpush.py`).
   - Sự kiện: có bản vá bảo mật mới, cập nhật xong / lỗi, cần khởi động lại, ổ đĩa sắp đầy, có phiên bản Ubuntu Update mới.
3. **Đăng nhập từ Home OS + nhúng trong Home OS**
   - Mã liên kết `hos_…`, vé v1 HMAC-SHA256 dùng 1 lần (≤ 120 s, nonce) giống AppManager `homeos_link.py` / OmniDrive.
   - `?embed=homeos&theme&accent&lang`: theo màu / sáng tối / kính / bo góc của Home OS, nút "‹ Home OS", ẩn thanh cuộn.
   - Cập nhật Ubuntu Update qua Home OS → AppManager (postMessage `homeos:update`).

## Ưu tiên vừa
4. **Changelog từng gói** trước khi cập nhật (`apt changelog <gói>` / ghi chú USN cho bản vá bảo mật), hiện trong cửa sổ xác nhận.
5. **API Token chỉ đọc** (`uu_…`, chỉ lưu SHA-256): `GET /api/v1/status` (số gói, bản vá bảo mật, cần khởi động lại) cho Home OS / Home Assistant / Uptime Kuma.
6. **Nhật ký thao tác (audit log)**: ai làm gì, lúc nào, từ IP nào (đăng nhập, đổi mật khẩu, 2FA, cập nhật, dọn rác, khởi động lại).

## Thêm nếu có thời gian
7. Mã dự phòng cho 2FA (10 mã dùng 1 lần) — hiện mất điện thoại chỉ còn cách `RESET_AUTH=1`.
8. Nâng cấp bản phát hành Ubuntu (`do-release-upgrade`) — chỉ hiện thông báo + hướng dẫn, không tự chạy.
9. Theo dõi kernel / livepatch, dung lượng `/boot`.
10. Thêm ngôn ngữ (zh / es / de / fr / ja) như AppManager.

## Cần chủ repo thử trên máy thật
- Build image Docker (CI) + chạy Host Mode trên Ubuntu thật: apt / snap / journalctl, trình dọn rác (đặc biệt Snap cũ, `autoremove`).
- iPhone PWA: thanh trạng thái đặc cùng màu header (phải xoá biểu tượng cũ rồi thêm lại vào màn hình chính).
- Chạy sau reverse proxy: đặt `TRUSTED_PROXIES`, kiểm tra khoá đăng nhập theo IP thật.
