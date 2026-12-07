# Changelog

Tất cả thay đổi đáng chú ý của dự án được ghi ở đây.
Định dạng theo [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added
- Ngôn ngữ Tiếng Việt / English trong Cài đặt (`language: vi | en`).
- Hỗ trợ CasaOS: khối `x-casaos` trong `docker-compose.yml`, file `docker-compose.casaos.yml` riêng, icon CasaOS.
- GitHub Actions: build đa kiến trúc (amd64 + arm64), check base image hàng tuần, release chạy tay.

## [v1.0.0] - 2026-12-06

### Added
- Go + Tailwind CSS 4, HOST MODE: cập nhật máy host Ubuntu Server qua `nsenter`, không phải trong container.
- Giao diện kính iOS dịu mắt, Soft Mode, kiểu góc Rounded / Sharp / Squircle / Pill.
- Cài đặt: khoảng tự kiểm tra, tự cài bản vá bảo mật, theme, loại trừ gói, hold/unhold.
- PWA: thêm vào màn hình chính, manifest + service worker, nút × tắt thông báo 7 ngày.
- Icon chính v2 (có chiều sâu) + 44 icon SVG tượng trưng cho các app Linux phổ biến.
- Docker Compose + Dockerfile multi-stage (golang:1.23-bookworm, ubuntu:24.04).

## [Unreleased]

### Changed
- Tách frontend + backend ra thành nhiều file nhỏ, mỗi file < 250 dòng:
  Go: `main.go` (server + API), `types.go` (types + state), `apt.go` (check/upgrade),
  `system.go` (thông tin host); Frontend: `templates/index.html` (vỏ, 195 dòng),
  `static/css/app.css`, `static/js/{icons,i18n,pwa,settings,app}.js`.
- Icon app tích hợp sẵn vào `static/js/icons.js` (43 icon, 1 file) — xóa 43 file
  `icons/*.svg` rời rạc trong repo, chỉ giữ PNG cho PWA/CasaOS.
- Cài đặt kiểu AppManager: trang chính nhóm Dark Mode / Personalization / General /
  Security & Accounts, trang con Appearance (màu chủ đề, cỡ chữ, kiểu UI, độ mờ kính,
  độ đặc bề mặt), Language (cờ SVG vẽ tay, không dùng emoji), General.
- Thêm cài đặt mới: `theme_color` (pink/blue/purple/green/orange), `text_size`
  (small/default/large/huge), `glass_blur` (0-60px), `surface_opacity` (10-100%).

### Changed (2026-12-06, tiếp)
- Nút kính `.btn-glass` (tròn, mờ, viền sáng, blur) cho nút Back / × trong Cài đặt, theo ảnh About mẫu.
- Bỏ các hàng placeholder trong Cài đặt (Servers, Vulnerability Scan, Security, SSO) — tính năng nào không có thì không thêm vào, đúng ý bạn.
- Thêm trang About (từ Cài đặt): icon app lớn, tên, mô tả, pill v1.0.0 + Host Mode, image GHCR, các link Source code / Releases & changelog / GHCR image / Report a bug, thẻ MIT License. Link GitHub dùng placeholder `boystyle2010/ubuntu-update`, thay bằng repo thật sau khi push.

### Changed (2026-12-06, icon v3)
- Vẽ lại icon chính theo phong cách AppManager: nền xanh đậm gradient, lưới 2x2 ô
  trắng bo tròn có bóng nổi khối, ô góc phải trên màu accent với mũi tên cập nhật trắng.
- Màu sắc có thể thay đổi: ô accent trong UI (SVG inline) dùng `var(--accent)` nên
  đổi theo màu chủ đề trong Cài đặt (Pink/Blue/Purple/Green/Orange); PNG cho PWA
  dùng màu mặc định Pink -> tím, vẽ lại bằng `tools/make_png_icons.py`.
- `theme_color` (manifest + meta) đổi sang #1e3a8a cho hợp nền icon mới.

### Changed (2026-12-06, compose + repo + icon v3)
- Gộp 2 file compose thành 1: chỉ còn `docker-compose.yml` dùng cho cả Docker
  (`docker compose up -d --build`) và CasaOS (dán file vào Install a customized app,
  CasaOS bỏ qua `build:` và pull `ghcr.io/boystyle2010/ubuntu-update:latest`).
  Đã xóa `docker-compose.casaos.yml`.
- Repo chính thức: **boystyle2010/ubuntu-update** — thay hết placeholder
  `<ten-user>/<ten-repo>` trong compose, README, trang About, badge.
- Icon chính v3 vẽ riêng (KHÔNG copy icon AppManager, chỉ lấy cảm hứng phong cách):
  nền aubergine -> indigo, 3 lớp thẻ kính xếp chồng, lớp trên màu cam gradient
  với mũi tên trắng. Lớp accent trong UI dùng `var(--accent)` nên đổi theo theme.

### Changed (2026-12-06, icon nền đặc + zip không thư mục chấm)
- Icon chính: bỏ nền gradient, dùng nền ĐẶC #31206b với 2 đường flow uốn lượn
  (màu indigo nhạt hơn nền + 1 đường cam mỏng). Lớp trên vẫn cam đặc #ff7a2f,
  đổi màu theo theme trong UI (var(--accent)).
- Workflow dời từ `.github/` sang `github-workflows/` (không dấu chấm, không bị
  ẩn trên máy Mac). Trước khi push lên GitHub, đổi tên lại thành `.github`
  (`mv github-workflows .github`) — xem `github-workflows/README.md`.

### Changed (2026-12-06, icon nền đặc hơn)
- Nền icon tối và đặc hơn: #31206b -> #1e0f3d (tím-đen đặc, không gradient).
  Đường flow làm mờ hẳn (màu sát nền #2e1f5e, mỏng hơn) để nhìn tổng thể
  nền vẫn đặc, chỉ nhìn gần mới thấy flow. theme_color đổi theo #1e0f3d.

### Changed (2026-12-06, ánh sáng flow)
- Nền vẫn đặc #1e0f3d, thêm ÁNH SÁNG FLOW: 2 vệt sáng phát quang uốn lượn
  (trắng-xanh ở dưới, cam ở trên) — lớp hào quang mờ (blur) + lõi sáng mảnh.
  SVG dùng filter feGaussianBlur, PNG vẽ qua overlay + GaussianBlur.

### Fixed (2026-12-06, kiểm chứng build thật)
- Sửa lỗi biên dịch Go: `mux.Handle("/icons/", ...ServeHTTP)` và
  `mux.Handle("/static/", ...ServeHTTP)` sai kiểu (method value, không phải
  http.Handler) — build không chạy được từ khi thêm route /icons/ và /static/.
  Đã sửa thành `mux.Handle(path, http.StripPrefix(...))`.
- Xóa import `log` thừa trong `apt.go` (gây lỗi build).
- Đã kiểm chứng thật với Go 1.23.4: `go vet` OK, `go build` OK, chạy server
  thật: `/`, `/api/status`, tất cả `/static/js/*.js`, `/static/css/app.css`,
  `/manifest.webmanifest`, `/sw.js`, `/icons/icon-*.png` đều trả 200.
  POST `/api/settings` với `theme_color`/`text_size`/`glass_blur`/
  `surface_opacity`/`language`/`corner_style` mới lưu đúng và còn nguyên
  sau khi khởi động lại server.

### Changed (2026-12-06, icon phát sáng, bỏ đường line)
- Bỏ hết đường line/flow khỏi icon (cả SVG lẫn PNG).
- Icon phát sáng nhẹ: hào quang xanh quanh viền + lớp cam trên cùng phát sáng
  (SVG: filter feGaussianBlur; PNG: bản sao mờ blur đặt sau lớp thật).
  Nền vẫn đặc #1e0f3d. Thiết kế tự vẽ (3 lớp thẻ kính xếp chồng + mũi tên),
  không copy icon OmniDrive hay AppManager.

### Changed (2026-12-06, icon chất lượng cao)
- Vẽ lại icon cho đạt chuẩn icon chuyên nghiệp (tự thiết kế, không copy):
  hào quang ngoài alpha thấp + blur rất lớn (mềm, không vòng cứng);
  quầng sáng trắng rất mờ phía trên nền; bóng đổ MỀM (blur) dưới từng lớp;
  lớp cam chuyển màu dọc rất nhẹ #ffa25e -> #ff7a2f; mũi tên mảnh hơn,
  có bóng mềm. Bỏ hẳn mọi vạch kẻ — mép trên mỗi lớp chỉ còn quầng sáng
  mờ dần (fade), không còn đường line nào.

### Fixed (2026-12-06, khử răng cưa)
- Răng cưa là do PIL ImageDraw không khử răng cưa. Đã sửa bằng
  supersampling 4x: vẽ icon ở 2048px rồi thu nhỏ về 512/192 bằng
  LANCZOS — cạnh bo, đường chéo, mũi tên đều mịn như vector.
  Đã soi thử bằng cách phóng to 3x vùng mũi tên: viền là gradient
  chuyển sắc mịn, không còn bậc thang.
- Mũi tên vẽ bằng đa giác ĐẶC (không ghép 3 đường line) — góc nối kín,
  không còn khe hở ở đầu mũi tên. SVG trong app cũng đổi sang đa giác.
