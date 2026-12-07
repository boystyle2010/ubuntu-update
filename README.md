![Go](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)
![Tailwind CSS](https://img.shields.io/badge/Tailwind_CSS-4-38BDF8?logo=tailwindcss&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-Host_Mode-2496ED?logo=docker&logoColor=white)
![CasaOS](https://img.shields.io/badge/CasaOS-Supported-0B5ED7?logo=casaos&logoColor=white)
![Platform](https://img.shields.io/badge/Platform-Ubuntu_Server-E95420?logo=ubuntu&logoColor=white)
![PWA](https://img.shields.io/badge/PWA-Installable-5A0FC8?logo=pwa&logoColor=white)
![Language](https://img.shields.io/badge/Language-EN_%7C_VI-2E7D32)
![License](https://img.shields.io/badge/License-MIT-green)
![Build](https://img.shields.io/github/actions/workflow/status/boystyle2010/ubuntu-update/build.yml?label=build)
![Release](https://img.shields.io/github/v/release/boystyle2010/ubuntu-update?label=release)

# 🐧 Ubuntu Update GUI — HOST MODE
### Go + Tailwind CSS 4 • Cập nhật máy HOST Ubuntu Server (no UI) bằng giao diện kính iOS

> **Icon mới (v3):** lấy cảm hứng từ phong cách AppManager (kính, nổi khối, màu đậm) nhưng vẽ riêng: nền gradient aubergine → indigo, 3 lớp thẻ kính xếp chồng, lớp trên cùng màu cam gradient với mũi tên cập nhật trắng. Ô accent đổi màu theo theme trong Cài đặt. Xem `icons/icon-512.png`.
>
> **Ngôn ngữ:** Tiếng Việt / English — đổi trong Cài đặt → Ngôn ngữ / Language, lưu vào Settings (`language: vi | en`).
>
> **CasaOS:** 1 file `docker-compose.yml` duy nhất dùng cho cả Docker thường và CasaOS (khối `x-casaos` + `image: ghcr.io/boystyle2010/ubuntu-update:latest`). Docker thì `docker compose up -d --build`, CasaOS thì dán file này vào Install a customized app (CasaOS bỏ qua `build:`, pull image GHCR có sẵn).

Bản này đã viết lại hoàn toàn bằng **Go (backend) + Tailwind CSS 4 (frontend)**, hiệu ứng kính tăng cường. Không còn Python/Flask.

## Stack

- **Backend: Go 1.23** — tách thành `main.go` / `types.go` / `apt.go` / `system.go` (mỗi file < 250 dòng), không framework nặng, binary tĩnh, chạy nhanh, ít RAM
  - `GET /` → giao diện, `GET /api/status`, `GET/POST /api/settings`, `POST /api/check`, `POST /api/simulate` (dry-run), `POST /api/upgrade-all`, `POST /api/upgrade/{pkg}`, `POST /api/hold/{pkg}`, `POST /api/unhold/{pkg}`, `POST /api/clean`, `POST /api/reboot`
  - Basic Auth bằng `UPDATE_GUI_PASSWORD`, tự kiểm tra theo khoảng trong Cài đặt (mặc định 6 giờ), lưu state + settings vào `data/state.json`
  - Đã kiểm chứng: `go vet` và `go build` đều pass, server chạy thật và trả đúng `/api/status`, `/api/settings`, `/api/simulate`.
- **Frontend: Tailwind CSS 4** — dùng `@tailwindcss/browser@4` qua CDN, không cần build step
  - Font **Ubuntu Sans** (Google Fonts) + Ubuntu Mono cho log
  - Class `.glass` tự định nghĩa trong `<style type="text/tailwindcss">`: `backdrop-blur-3xl backdrop-saturate-200`, `bg-white/35`, viền trắng, highlight chéo, shadow nhiều lớp
  - Nền có 4 mảng màu (blob) `blur-3xl` trôi chậm, thêm lớp phủ kính mờ toàn trang
  - Hỗ trợ Dark Mode (Hệ thống / Sáng / Tối trong Cài đặt), tìm kiếm gói (⌘K / Ctrl+K), icon gradient theo tên gói

## Tính năng thêm

- **Cài đặt (nút bánh răng):** khoảng tự kiểm tra (tắt / 1 / 2 / 6 / 12 / 24 giờ), tự cài bản vá bảo mật, xác nhận trước khi cập nhật, theme, nhắc khởi động lại, loại trừ gói không cập nhật.
- **Bảo mật:** đếm gói bảo mật (nhận diện qua kho `-security` + `apt-check`), lọc Tất cả / Bảo mật.
- **Hệ thống host:** kernel, uptime, dung lượng trống, banner **Cần khởi động lại** khi có `/var/run/reboot-required` (kèm nút Reboot), gói đang giữ (`apt-mark hold` / unhold).
- **Lịch sử:** mọi lần cập nhật / tự cài bảo mật đều ghi lại, hiện trong giao diện.
- **Dọn dẹp & xem trước:** `apt autoremove + autoclean` bằng 1 nút, và **Xem trước (dry-run)** chạy `apt-get -s upgrade` trước khi cập nhật thật.

## Nó hoạt động thế nào? (HOST MODE)

Docker mặc định bị cô lập, nên muốn cập nhật host phải cho container quyền đặc biệt:

- `privileged: true` + `pid: host` trong `docker-compose.yml`
- App Go trong container chạy lệnh qua `nsenter` tới PID 1 của host:
  ```
  nsenter --target 1 --mount --uts --ipc --net --pid -- apt-get update
  nsenter --target 1 --mount --uts --ipc --net --pid -- apt-get upgrade -y
  ```
- Tức là `apt`, `/var/lib/dpkg`, `/etc/apt` được dùng là **của host**, không phải của container.
- Giao diện hiển thị tên host + phiên bản Ubuntu của host ở đầu trang để đối chiếu.

## Cách chạy

### Điều kiện
- Máy Ubuntu Server đã cài Docker + Docker Compose.
- Chạy container **trên chính máy Ubuntu Server đó**.

### Cách 1: Dùng Portainer trên server — chỉ click chuột

1. Portainer → **Stacks** → **Add stack**, tên `ubuntu-update`
2. Dán toàn bộ `docker-compose.yml` vào
3. **Đổi mật khẩu** `UPDATE_GUI_PASSWORD=doi-mat-khau-nay-di` thành mật khẩu của bạn
4. Bấm **Deploy the stack**
5. Mở: `http://<IP-cua-Ubuntu-Server>:5000` — đăng nhập `admin` / mật khẩu bạn đặt

> Lưu ý: Portainer chỉ dán `docker-compose.yml` thì chưa đủ, vì Dockerfile + `main.go` + `templates/` phải có trên server. Cách đúng khi dùng Portainer là dùng **Git**: đẩy thư mục này lên Git rồi trong Portainer chọn **Repository**, hoặc copy thư mục lên server 1 lần rồi dùng cách 2 bên dưới.

### Cách 2: 1 lệnh duy nhất trên server (khuyên dùng)

```bash
cd ubuntu-update
# Sửa mật khẩu trong docker-compose.yml trước đã
docker compose up -d --build
# Mở http://<IP-server>:5000
```

Dừng: `docker compose down`
Build lại sau khi sửa code: `docker compose up -d --build`

Chạy Go trực tiếp không cần Docker (để dev):
```bash
go run .   # mở http://localhost:5000, HOST_MODE=0 thì chỉ cập nhật trong máy dev
```

## Cách dùng hàng ngày

1. Mở `http://<IP-server>:5000`
2. Kiểm tra dòng đầu trang: đúng tên host + Ubuntu Server của bạn không? Nếu sai, đừng bấm cập nhật.
3. Bấm **Kiểm tra cập nhật**, xem gói cũ → mới
4. Bấm **Cập nhật** từng gói, hoặc **Cập nhật tất cả**
5. Xem **Nhật ký** để biết đã xong chưa. Tự quét lại mỗi 6 giờ.

## ⚠️ Bảo mật

Container có quyền **privileged + pid: host** — ai vào được web là cập nhật được cả máy host.

- **Bắt buộc đổi mật khẩu** `UPDATE_GUI_PASSWORD`.
- **Chỉ mở trong LAN / VPN.** Không mở port 5000 ra Internet.
- Lựa chọn an toàn hơn: **Cockpit** — `sudo apt install cockpit -y && sudo systemctl enable --now cockpit`, mở `https://<IP-server>:9090` → Software Updates.

## GitHub Actions — build, base image, release

> **Lưu ý về thư mục workflow:** trong ZIP này workflow nằm ở `github-workflows/`
> (không dấu `.`, để không bị ẩn trên máy Mac). Trước khi push lên GitHub,
> đổi tên thành `.github` (`mv github-workflows .github` và `mv gitignore .gitignore`) — xem
> `github-workflows/README.md`. Không đổi tên thì GitHub không chạy workflow.

| Workflow | Chạy khi nào | Làm gì |
|---|---|---|
| `build.yml` | Push lên `main`, PR, hoặc chạy tay | Build đa kiến trúc **linux/amd64 + linux/arm64** (QEMU + Buildx), push lên GHCR khi push main (`latest` + `sha-…`). **Không tạo Release.** |
| `check-base-images.yml` | Thứ Hai 03:00 UTC, hoặc chạy tay | Check base image `golang` / `ubuntu` trong `Dockerfile` qua Docker Hub API, update nếu có patch mới, mở **Pull Request** (không tự merge, không tự release). |
| `release.yml` | **Chỉ chạy tay** (Actions → Release → Run workflow) | Hỏi **số version** (ví dụ `v1.1.0`) → check + update base image → update `CHANGELOG.md` ([Unreleased] → [vX.Y.Z]) → build + push image amd64+arm64 lên GHCR (tag version + `latest`) → tạo **GitHub Release qua GitHub API** (`gh release create`), lấy notes từ CHANGELOG. |

**Không tự phát hành khi sửa commit code:** `release.yml` chỉ có trigger `workflow_dispatch` (chạy tay), không có `on: push`. `build.yml` push lên main chỉ push image `latest`, không tạo tag version, không tạo release.

**Scripts hỗ trợ:**
- `scripts/check-base-images.py --dry-run` — xem base nào có bản mới (chỉ patch trong cùng minor, vd `1.23` → `1.23.12`, không tự nhảy `1.23` → `1.27`).
- `scripts/check-base-images.py --update` — ghi Dockerfile + `go.mod` + CHANGELOG.
- `scripts/update-changelog.py --version v1.1.0` — chuyển [Unreleased] thành version mới.
- `scripts/update-changelog.py --extract v1.1.0` — lấy notes của version đó (dùng làm release notes).

**Dependabot** (`github-workflows/dependabot.yml`, đổi thành `.github/dependabot.yml` khi push): check Docker / Go module / GitHub Actions hàng tuần, mở PR.

## CasaOS (cùng 1 file docker-compose.yml)

```bash
# Chỉ 1 file duy nhất cho cả Docker và CasaOS:
# - Docker:  docker compose up -d --build   (build từ source, tag GHCR)
# - CasaOS:  Dashboard -> + -> Install a customized app -> dán docker-compose.yml
#   CasaOS bỏ qua `build:` và pull image ghcr.io/boystyle2010/ubuntu-update:latest.
#   Image này được push tự động bởi workflow Release trên GitHub,
#   hoặc build + push tay 1 lần:
#        docker build -t ghcr.io/boystyle2010/ubuntu-update:latest .
#        docker push ghcr.io/boystyle2010/ubuntu-update:latest
#   Đổi UPDATE_GUI_PASSWORD, bấm Install.
```

## Đưa lên GitHub

```bash
cd ubuntu-update
git init
git add .
git commit -m "Ubuntu Update GUI v1.0 — Go + Tailwind 4, HOST MODE, PWA, CasaOS"
git branch -M main
git remote add origin https://github.com/boystyle2010/ubuntu-update.git
git push -u origin main
```

Repo chính thức: **github.com/boystyle2010/ubuntu-update** — mọi link trong
`docker-compose.yml` (khối `x-casaos.icon`, `labels.icon`), trang About trong app
và badge ở đầu README đều đã dùng repo này, icon CasaOS / Portainer load qua
jsDelivr từ GitHub sau khi push.

## Cấu trúc

```
ubuntu-update/
├── main.go                    # Go: HTTP server + API handlers (221 dòng)
├── types.go                   # Go: types, state, lưu/đọc state.json
├── apt.go                     # Go: apt check/upgrade qua nsenter
├── system.go                  # Go: thông tin host (kernel, uptime, disk)
├── go.mod                     # module ubuntu-update, go 1.23
├── Dockerfile                 # Multi-stage: golang:1.23 build → ubuntu:24.04 runtime
├── docker-compose.yml         # 1 file cho cả Docker + CasaOS (build + image GHCR + x-casaos)
├── github-workflows/          # build / release / check-base-images / dependabot
│   # (đổi tên thành .github trước khi push lên GitHub — xem README trong đó)
├── gitignore            # đổi tên thành .gitignore khi push lên GitHub
├── LICENSE                    # MIT
├── public/
│   ├── manifest.webmanifest   # PWA: tên, icon 192/512, standalone
│   └── sw.js                  # PWA: service worker (chỉ cache file tĩnh công khai)
├── icons/                     # Chỉ còn PNG cho PWA/CasaOS (SVG đã tích hợp vào static/js/icons.js)
│   ├── icon-192.png / icon-512.png / icon-512-maskable.png
│   └── README.md
├── templates/
│   └── index.html             # Vỏ HTML, 195 dòng — logic nằm ở static/js/
├── static/
│   ├── css/app.css            # glass, màu chủ đề, Settings kiểu AppManager
│   └── js/
│       ├── icons.js           # 43 icon app + 14 icon UI + 2 cờ SVG (tích hợp sẵn)
│       ├── i18n.js            # Tiếng Việt / English
│       ├── pwa.js             # thêm vào màn hình chính
│       ├── settings.js        # Cài đặt kiểu AppManager (trang chính + 3 trang con)
│       └── app.js             # Logic chính: status, danh sách gói, cập nhật
├── tools/
│   └── make_png_icons.py      # Vẽ lại icon PNG 192/512 từ thiết kế icon chính v2
└── README.md
```

## Đổi port

Sửa trong `docker-compose.yml`:
```yaml
ports:
  - "5001:5000"   # thì mở http://<IP-server>:5001
```
