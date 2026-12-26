# Kế hoạch — Ubuntu Update

## v0.6.0 (chủ repo chốt 2026-12-08)

Làm **tất cả** các mục dưới đây trong bản v0.6.0, theo đúng thứ tự (bảng tiến trình trước). Xong mục nào thì gạch đi (`~~…~~`) và ghi commit; phát hành một lần khi xong cả bản (trước khi phát hành: ghi `CHANGELOG.md` → `[Unreleased]` bằng tiếng Anh).

1. ~~**Bảng tiến trình khi cập nhật** (Cập nhật tất cả / cập nhật 1 gói / Xem trước)~~
   - ~~Bảng (sheet) hiện ngay khi bấm: thanh % + các bước *Chuẩn bị → Tải gói (n/N, MB) → Giải nén / cài đặt (gói đang cài) → Cấu hình → Dọn dẹp → Xong*, thời gian đã chạy.~~
   - ~~Lấy tiến trình thật từ apt: `apt-get -o APT::Status-Fd=3` (dòng `dlstatus:` / `pmstatus:` có % và tên gói) thay vì đoán từ log; gửi qua API `GET /api/status` (trường `progress {stage, percent, pkg, done, total}`) — giữ tương thích nếu sau này Home OS / AppManager hiển thị tiến trình (giống `progress` của AppManager `jobs`).~~
   - ~~Đóng bảng vẫn chạy nền; mở lại trang thì hiện tiếp đúng bước; có nút xem log chi tiết (Terminal Log).~~
   - ~~Kết thúc: tóm tắt số gói đã cập nhật / lỗi, có cần khởi động lại không (nút Khởi động lại); lỗi thì hiện dòng lỗi apt dễ hiểu + gợi ý (dpkg bị khoá, mất mạng, hết dung lượng).~~
   - ~~Không cho bấm cập nhật lần 2 khi đang chạy (nút chuyển thành "Đang cập nhật… xem tiến trình").~~
2. ~~**Tự cập nhật theo lịch**~~
   - ~~Tuỳ chọn: chỉ bản vá bảo mật / mọi bản, ngày trong tuần + giờ (vd 03:00), bỏ qua gói đang giữ.~~
   - ~~Tự khởi động lại khi `/var/run/reboot-required` có, trong khung giờ cho phép (tắt mặc định).~~
   - ~~Ghi kết quả vào Lịch sử; lỗi thì không thử lại liên tục.~~
3. ~~**Thông báo**~~
   - ~~Kênh: ntfy, Telegram, Gotify, Webhook, Web Push (giống AppManager `notify.py` / `webpush.py`).~~
   - ~~Sự kiện: có bản vá bảo mật mới, cập nhật xong / lỗi, cần khởi động lại, ổ đĩa sắp đầy, có phiên bản Ubuntu Update mới.~~
4. ~~**Đăng nhập từ Home OS + nhúng trong Home OS**~~
   - ~~Mã liên kết `hos_…`, vé v1 HMAC-SHA256 dùng 1 lần (≤ 120 s, nonce) giống AppManager `homeos_link.py` / OmniDrive.~~
   - ~~`?embed=homeos&theme&accent&lang`: theo màu / sáng tối / kính / bo góc của Home OS, nút "‹ Home OS", ẩn thanh cuộn.~~
   - ~~Cập nhật Ubuntu Update qua Home OS → AppManager (postMessage `homeos:update`).~~
5. ~~**Changelog từng gói** trước khi cập nhật (`apt changelog <gói>` / ghi chú USN cho bản vá bảo mật), hiện trong cửa sổ xác nhận.~~
6. ~~**API Token chỉ đọc** (`uu_…`, chỉ lưu SHA-256): `GET /api/v1/status` (số gói, bản vá bảo mật, cần khởi động lại) cho Home OS / Home Assistant / Uptime Kuma.~~
7. ~~**Nhật ký thao tác (audit log)**: ai làm gì, lúc nào, từ IP nào (đăng nhập, đổi mật khẩu, 2FA, cập nhật, dọn rác, khởi động lại).~~
8. ~~Mã dự phòng cho 2FA (10 mã dùng 1 lần) — hiện mất điện thoại chỉ còn cách `RESET_AUTH=1`.~~
9. ~~Nâng cấp bản phát hành Ubuntu (`do-release-upgrade`) — chỉ hiện thông báo + hướng dẫn, không tự chạy.~~
10. ~~Theo dõi kernel / livepatch, dung lượng `/boot`.~~

Ngôn ngữ: chỉ giữ **tiếng Anh + tiếng Việt** (chủ repo chốt 2026-12-08, không thêm ngôn ngữ khác). Mọi chữ mới phải có ở cả `I18N.en` và `I18N.vi` trong `static/js/i18n.js`.

**Trạng thái 2026-12-13:** đã code xong cả 10 mục (nhánh `claude/relaxed-edison-7iwgt1`, chưa phát hành). Ghi chú kỹ thuật:
- Tiến trình: `progress.go` (`aptTracker` đọc `APT::Status-Fd=1` + `Dpkg::Use-Pty=0`, `LC_ALL=C`), `state.progress` {active, kind, stage, percent, pkg, done, total, size, failed_at, result}; giao diện `static/js/progress.js`. Một lần cập nhật một lúc (`startUpgrade` trả 409 `busy`); khởi động lại giữa chừng → `error_code: interrupted`.
- Lịch: `schedule.go` (`settings.schedule`), chạy bù trong ngày, lỗi thì chặn 12 giờ (`lastAutoFail`); múi giờ lấy của host (`useHostTimezone`).
- Thông báo: `notify.go` (`data/notify.json`) + `webpush.go` (VAPID ES256 + RFC 8291 bằng thư viện chuẩn Go, HKDF tự viết vì image build bằng Go 1.23).
- Home OS: `homeos.go` (`data/homeos_link.json`, `GET /api/auth/homeos?ticket&next`), `static/js/embed.js` (`?embed=homeos`, `window.UU_EMBED`, `UU_POST`). Home OS ký vé ở `GET /api/ubuntuupdate/sso` (repo home-os).
- Token: `tokens.go` (chỉ GET `/api/v1/status`, `/api/status`, `/api/packages/installed`). Nhật ký: `audit.go` (`data/audit.json`, 500 dòng).
- Danh sách tất cả gói: `packages.go` (`dpkg-query`, bộ đệm 2 phút) + `static/js/packages.js`; changelog `GET /api/changelog/<gói>` (`apt-get changelog`).
- Splash (sau 10 mục): `static/js/splash.js` + `static/css/splash.css` (giống AppManager), `settings.splash` on/off → `html[data-splash]`, `sessionStorage.uu_sp`, `UU_BOOT_DONE` sau `/api/status` đầu tiên, `UU_SPLASH_PREVIEW` (Giao diện → Mở app). Thoát phải dùng keyframe riêng `sp-gone` (không dùng lại `sp-out`).
- Test: `v060_test.go` (`go test ./...`).

## Cần chủ repo thử trên máy thật
- v0.6.0: cập nhật thật trên host qua nsenter (bảng tiến trình), lịch tự cập nhật + tự khởi động lại, gửi thông báo thật (ntfy / Telegram / Gotify / Web Push trên iPhone qua HTTPS), mở trong Home OS (vé đăng nhập, nút ‹, màu / kính), kernel / `/boot` / Livepatch / `do-release-upgrade -c` trên máy thật.
- Build image Docker (CI) + chạy Host Mode trên Ubuntu thật: apt / snap / journalctl, trình dọn rác (đặc biệt Snap cũ, `autoremove`).
- iPhone PWA: thanh trạng thái đặc cùng màu header (phải xoá biểu tượng cũ rồi thêm lại vào màn hình chính).
- Chạy sau reverse proxy: đặt `TRUSTED_PROXIES`, kiểm tra khoá đăng nhập theo IP thật.

## v0.7.5 (chủ repo yêu cầu 2026-12-18: "làm hết tất cả")

Rà soát sau v0.7.4 — đã code xong, chưa phát hành:
1. ~~Go 1.23 hết hỗ trợ → Go 1.27 (`go.mod`, Dockerfile); HKDF tự viết → `crypto/hkdf` (test vector RFC 8291).~~
2. ~~apt chờ khoá thay vì lỗi ngay: `DPkg::Lock::Timeout=300` (`aptOptions`, `repairCmd`, dọn rác); `progress.waiting` = chương trình giữ khoá, hiện trong bảng tiến trình.~~
3. ~~`apt-get update` có giới hạn: `timeout(1)` trên host (10 phút) + `Acquire::http(s)::Timeout=30`; truy vấn apt 3 phút (`runCmdFor`, `outputFor`).~~
4. ~~"Xem trước" mô phỏng đúng lệnh cập nhật thật (`apt-get -s install --only-upgrade <gói>`).~~
5. ~~Race `lastCheckAt` / `lastAutoFail` (giờ đọc / ghi dưới `mu`).~~
6. ~~Phased updates: `Package.phased` (đọc từ `apt-get -s upgrade`), Cập nhật tất cả / tự động bỏ qua, `settings.include_phased` để cài luôn. Cập nhật 1 gói vẫn cài (apt chỉ áp phasing cho upgrade, không cho install).~~
7. ~~Image runtime Ubuntu 26.04 LTS, Node 24 cho bước build CSS; `check-base-images.go` theo dòng LTS hiện tại và báo (không tự đổi) khi có Go minor / Ubuntu LTS mới hơn.~~

Cần thử trên máy thật: build image Ubuntu 26.04 (CI, amd64 + arm64), cập nhật khi unattended-upgrades đang chạy (thấy dòng "đang dùng apt"), máy có gói phased (Ubuntu desktop / 24.04 thường có).

## Sửa lỗi sau đợt kiểm tra v0.8.25 (chủ repo chốt thứ tự 2026-12-25)

### Đợt 1 — đăng nhập và ghi tệp (đã code, chưa phát hành)
1. ~~`auth.json` hỏng → từ chối mọi truy cập (`readAuthFile`, `authBroken`); không đặt được mật khẩu đầu tiên từ web (`checkCurrentPassword` → `auth_off`).~~
2. ~~Ghi nguyên tử cho mọi tệp trong `data/` (`store.go`: `saveFile`, `saveJSON`, `loadJSON`); `changeAuth` sửa trên bản sao, ghi xong mới đổi bộ nhớ.~~
3. ~~Giữ chỗ trước khi kiểm tra (`guess.go`: `beginGuess`): đăng nhập, mật khẩu hiện tại, 2FA; token API và vé Home OS đếm riêng.~~
4. ~~`parsePasswordHash` chặn hash rỗng / lạ.~~
5. ~~`go test -race` trong `build.yml` và `release.yml`. Test hồi quy: `auth_guard_test.go`.~~
6. ~~Giao diện: kiểu bo góc, popup, chuyển động (`setHtml` chỉ sửa phần khác, `closeOverlay` đóng có hiệu ứng).~~

### Đợt 2 — quyền trong phiên (đã code, chưa phát hành)
1. ~~Hỏi lại mật khẩu (`confirmPassword`, giao diện `postConfirmed`): bật 2FA, lưu / xoá / gửi thử kênh thông báo, Web Push, xoá token, bật / xoá liên kết Home OS (tắt thì không hỏi); trong Cài đặt chỉ hỏi khi đổi lịch, snapshot, danh sách loại trừ (`hostPolicyChanged`), không hỏi khi đổi giao diện. Không đặt mật khẩu thì không hỏi.~~
2. ~~Phiên đăng nhập bằng vé Home OS (`Via=homeos`): mở Terminal nào cũng cần mật khẩu; đổi / xoá / tắt liên kết thì các phiên khác vào bằng vé bị đăng xuất (`endHomeosSessions`).~~
3. ~~Phiên Terminal thuộc về phiên đăng nhập đã mở nó (`termSession.Owner`, `getTerm`, `closeOrphanTerminals`); 3 shell mỗi phiên, 9 tất cả.~~
4. ~~Lịch sử gợi ý chỉ giữ dòng terminal có hiện ra (`tsKeep`); xoá lịch sử cũ một lần. Test hồi quy: `session_guard_test.go`, `testdata/termsuggest_check.js`.~~

### Đợt 3 — lệnh trên host (đã code, chưa phát hành)
1. ~~Mọi lệnh host có giới hạn thời gian (`runLines`, `runFor` trong `system.go`; `timeout(1)` cả trong unit systemd); dòng quá dài hoặc tiến trình giữ ống không làm treo (`lineWriter`).~~
2. ~~Không khởi động lại khi đang dọn rác hoặc cập nhật, cả nút lẫn lịch (`reboot.go`: `beginReboot`); đã nhận lệnh khởi động lại thì không bắt đầu việc mới.~~
3. ~~Kho apt chết: `APT::Update::Error-Mode=any`, apt cũ thì đọc dòng báo lỗi (`updateLists`); còn gói từ kho khác thì `check_partial`, vẫn báo bản vá bảo mật.~~
4. ~~Mã thoát lạ là thất bại (`parseRC`); `systemd-run` trả lời chậm không chạy lệnh hai lần (`unitStarted`).~~
5. ~~Lỗi gửi thông báo không chứa địa chỉ / token (`hideSecrets`), xoá dòng lộ trong log đã lưu; chuyển hướng chỉ theo trong cùng máy chủ (`notifyClient`). Test hồi quy: `host_guard_test.go`.~~

### Đợt 4 — mục nhẹ của báo cáo (đã code, chưa phát hành)
1. ~~Tệp job phải đúng tên unit, đường dẫn, loại việc và tên gói của app (`loadJob`, `valid`); cả hai tệp job cùng có thì làm lần lượt (`resumeJobs`); log job trên tmpfs trả lại phần đã đọc (`logKeep`).~~
2. ~~Gói kiến trúc thứ hai: `libc6` gộp một mục, chỉ có i386 thì tên là `wine32:i386` (`parseUpgradable`, `parseDpkgQuery`); nguồn gói đọc đúng (`instLineRe`).~~
3. ~~Kiểm tra hỏng thì không tự cài (`doCheck` trả về bool); thử lại sau 1 giờ (`checkDue`), theo lịch sau 30 phút (`schedRetry`).~~
4. ~~Dọn rác chỉ gỡ đúng thứ đã quét (`unseen`, `errChanged`), `/var/log` có `-xdev`, quét bằng POST.~~
5. ~~Số ảnh btrfs / zfs giữ lại (`Snapshot.Keep`, `pruneSnapshots`); mặc định giữ tất cả.~~
6. ~~Kênh thông báo tìm lại theo mã khi ghi; gửi hỏng thì thử lại (`deliver`); Web Push gửi song song, kiểm tra khoá trước.~~
7. ~~`data/reboot-since` xoá khi không cần khởi động lại, bỏ mốc trước lần khởi động gần nhất.~~
8. ~~Đổi tên đăng nhập / bật 2FA đăng xuất phiên khác (`endOtherSessions`); đăng nhập hỏng tối đa 150 mục nhật ký (`trimFailed`); vé Home OS ghi tên người dùng.~~
9. ~~Tên token có dấu nháy; Tailwind theo `package-lock.json`; CI kiểm tra `scripts/`. Test hồi quy: `item_guard_test.go`.~~

Chưa làm: ghim GitHub Actions theo mã commit (đang theo thẻ chính `v5`, `v6`…).
