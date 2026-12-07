<div align="center">
  <img src="icons/icon-512.png" alt="Ubuntu Update Icon" width="128" height="128" />
  <h1>Ubuntu Update GUI — HOST MODE</h1>
  <p><strong>Update your Ubuntu Server host from a modern iOS Liquid Glass web interface — no Terminal needed.</strong></p>

  <p>
    <img src="[https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)" alt="Go" />
    <img src="[https://img.shields.io/badge/Tailwind_CSS-4-38BDF8?logo=tailwindcss&logoColor=white](https://img.shields.io/badge/Tailwind_CSS-4-38BDF8?logo=tailwindcss&logoColor=white)" alt="Tailwind CSS 4" />
    <img src="[https://img.shields.io/badge/Docker-Host_Mode-2496ED?logo=docker&logoColor=white](https://img.shields.io/badge/Docker-Host_Mode-2496ED?logo=docker&logoColor=white)" alt="Docker Host Mode" />
    <img src="[https://img.shields.io/badge/CasaOS-Supported-0B5ED7?logo=casaos&logoColor=white](https://img.shields.io/badge/CasaOS-Supported-0B5ED7?logo=casaos&logoColor=white)" alt="CasaOS" />
    <img src="[https://img.shields.io/badge/Platform-Ubuntu_Server-E95420?logo=ubuntu&logoColor=white](https://img.shields.io/badge/Platform-Ubuntu_Server-E95420?logo=ubuntu&logoColor=white)" alt="Ubuntu Server" />
    <img src="[https://img.shields.io/badge/PWA-Installable-5A0FC8?logo=pwa&logoColor=white](https://img.shields.io/badge/PWA-Installable-5A0FC8?logo=pwa&logoColor=white)" alt="PWA" />
    <img src="[https://img.shields.io/badge/Language-EN_%7C_VI-2E7D32](https://img.shields.io/badge/Language-EN_%7C_VI-2E7D32)" alt="EN | VI" />
    <img src="[https://img.shields.io/badge/License-MIT-green](https://img.shields.io/badge/License-MIT-green)" alt="MIT" />
  </p>
  <p>
    <img src="[https://img.shields.io/github/actions/workflow/status/boystyle2010/ubuntu-update/build.yml?label=build](https://img.shields.io/github/actions/workflow/status/boystyle2010/ubuntu-update/build.yml?label=build)" alt="Build Status" />
    <img src="[https://img.shields.io/github/v/release/boystyle2010/ubuntu-update?label=release](https://img.shields.io/github/v/release/boystyle2010/ubuntu-update?label=release)" alt="Release" />
  </p>
</div>

---

## Highlights

- **iOS Liquid Glass UI:** Translucent navigation bar, Bento stats grid, customizable blur, opacity, corner styles, accent colors, Dark/Light mode, and calm background toggle.
- **Dedicated Login & Hardened Security:** Custom `/login` page with `HttpOnly` + `SameSite=Strict` session cookies, CSRF token validation, brute-force lockout (5 attempts / 5 min), strict package-name regex against argument injection, and `dpkg` concurrency lock.
- **Unified EN / VI Localization:** Instant language switching across the main dashboard, login screen, update history, disk usage, and settings.
- **Host Mode via `nsenter`:** Runs `apt-get` directly on the real Ubuntu Server host from inside a lightweight Go container.
- **PWA & CasaOS Ready:** Installable on iOS/Android home screen; single `docker-compose.yml` works for both plain Docker and CasaOS.

## Quick Start

### Docker Compose
```bash
git clone https://github.com/boystyle2010/ubuntu-update.git
cd ubuntu-update
# Edit UPDATE_GUI_PASSWORD in docker-compose.yml first
docker compose up -d --build
```
Open `http://<IP-of-Ubuntu-Server>:5000` and sign in with `admin` (or your `UPDATE_GUI_USERNAME`) and `UPDATE_GUI_PASSWORD`.

### CasaOS
1. Open CasaOS Dashboard → **+** → **Install a customized app**.
2. Paste `docker-compose.yml` (CasaOS pulls `ghcr.io/boystyle2010/ubuntu-update:latest` automatically).
3. Change `UPDATE_GUI_PASSWORD` and click **Install**.

### Local Dev (without Docker)
```bash
go run .
# Open http://localhost:5000 (HOST_MODE=0 runs locally without nsenter)
```

## Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `UPDATE_GUI_USERNAME` | `admin` | Login username for the `/login` page |
| `UPDATE_GUI_PASSWORD` | *(empty)* | Login password (**required for production**) |
| `HOST_MODE` | `1` | Set to `1` to run APT on the host via `nsenter` |

## ⚠️ Security Notice

Because Host Mode requires `privileged: true` and `pid: host`, anyone authenticated to the Web UI can update or reboot the Ubuntu host.
- Always set a strong `UPDATE_GUI_PASSWORD`.
- Expose port `5000` on **LAN or VPN (Tailscale / WireGuard)** only — never directly to the public Internet.

## Project Structure

```text
ubuntu-update/
├── auth.go                    # Session cookies, CSRF, rate limiting, /login & /api/logout
├── main.go                    # HTTP server, security headers & API routes
├── types.go                   # State, Settings, History & state.json persistence
├── apt.go                     # APT check / upgrade / auto-security via nsenter
├── system.go                  # Host OS, kernel, uptime, disk, reboot-required & held pkgs
├── Dockerfile                 # Multi-stage: golang:1.23-bookworm -> ubuntu:24.04
├── docker-compose.yml         # Docker + CasaOS (x-casaos)
├── icons/                     # 192px, 512px, 512px-maskable PNG icons
├── public/                    # manifest.webmanifest & sw.js (Service Worker)
├── templates/
│   ├── index.html             # Main iOS Liquid Glass dashboard
│   └── login.html             # Dedicated login page
├── static/
│   ├── css/app.css            # iOS Liquid Glass design system
│   └── js/                    # app.js, settings.js, i18n.js, icons.js, pwa.js
├── scripts/                   # check-base-images.go & update-changelog.go
└── tools/make_png_icons.go    # Regenerates icons/*.png with 4x supersampling
```

## GitHub Actions Workflows

| Workflow | Trigger | Purpose |
| :--- | :--- | :--- |
| `build.yml` | Push to `main`, PR, or manual | Runs `go vet` + `go build`, builds multi-arch (`amd64` + `arm64`), pushes `latest` to GHCR, writes Job Summary |
| `check-base-images.yml` | Weekly (Mon 03:00 UTC) or manual | Checks `golang` / `ubuntu` LTS patch updates via Docker Hub API and updates `Dockerfile` + `CHANGELOG.md` |
| `release.yml` | **Manual only** | Updates base images & `CHANGELOG.md`, tags `vX.Y.Z`, pushes versioned GHCR image, creates GitHub Release |
