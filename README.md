<p align="center">
<img src="icons/icon-512.png" alt="Ubuntu Update Icon" width="128" height="128">
</p>

<h1 align="center">Ubuntu Update GUI — HOST MODE</h1>

<p align="center">
<strong>Update your Ubuntu Server host from a modern iOS Liquid Glass web interface — no Terminal needed.</strong>
</p>

<p align="center">
<img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go">
<img src="https://img.shields.io/badge/Tailwind_CSS-4-38BDF8?style=flat-square&logo=tailwindcss&logoColor=white" alt="Tailwind CSS 4">
<img src="https://img.shields.io/badge/Docker-Host_Mode-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker Host Mode">
<img src="https://img.shields.io/badge/CasaOS-Supported-0B5ED7?style=flat-square&logo=casaos&logoColor=white" alt="CasaOS">
<img src="https://img.shields.io/badge/Platform-Ubuntu_Server-E95420?style=flat-square&logo=ubuntu&logoColor=white" alt="Ubuntu Server">
<img src="https://img.shields.io/badge/PWA-Installable-5A0FC8?style=flat-square&logo=pwa&logoColor=white" alt="PWA">
<img src="https://img.shields.io/badge/Language-EN_%7C_VI-2E7D32?style=flat-square" alt="EN | VI">
<img src="https://img.shields.io/badge/License-MIT-green?style=flat-square" alt="MIT">
</p>

<p align="center">
<img src="https://img.shields.io/github/actions/workflow/status/boystyle2010/ubuntu-update/build.yml?style=flat-square&label=build" alt="Build Status">
<img src="https://img.shields.io/github/v/release/boystyle2010/ubuntu-update?style=flat-square&label=release" alt="Release">
</p>

---

## Highlights

- **iOS Liquid Glass UI:** Translucent navigation bar, Bento stats grid, Glass blur & opacity, corner styles, any accent color (hex), 5 wallpapers, Dark/Light/Auto mode and a solid PWA status bar.
- **Dedicated Login & Hardened Security:** Custom `/login` page with `HttpOnly` + `SameSite=Strict` session cookies, CSRF token validation, brute-force lockout (5 attempts / 5 min), strict package-name regex against argument injection, and `dpkg` concurrency lock.
- **Unified EN / VI Localization:** Instant language switching across the main dashboard, login screen, update history, disk usage, and settings.
- **Host Mode via `nsenter`:** Runs `apt-get` directly on the real Ubuntu Server host from inside a lightweight Go container.
- **Update progress, schedule & notifications:** Live apt progress panel, scheduled security / full updates with optional restart window, ntfy / Telegram / Gotify / Webhook / Web Push notifications.
- **Plays well with the host's own apt:** waits for unattended-upgrades instead of failing on the apt lock, stops a hung `apt-get update` after 10 minutes, and respects Ubuntu's phased updates (marked "Phased", skipped by Update All and schedules unless you opt in).
- **Terminal & fix assistant:** Optional shell on the host in the browser (off by default, password to enable). It starts as the machine's normal user; a root session asks for the password again. Quick commands, plus a free offline assistant that explains common apt / dpkg errors and suggests fixes. One-tap repair of an interrupted dpkg.
- **Services, snaps and a snapshot:** needrestart lists services to restart without a full reboot; pending snaps can be refreshed one or all; an optional snapshot (Timeshift, btrfs or zfs, off by default) runs before an upgrade and stops the upgrade if it fails; old btrfs / zfs snapshots made by the app can be deleted automatically (all are kept by default).
- **Ubuntu Pro and Livepatch:** esm-infra, esm-apps and Livepatch status are shown. The app never attaches a machine and never accepts an Ubuntu Pro token. If the machine is already attached, Livepatch can be turned on here; if it is already on, pending patches can be applied.
- **Sample password is locked down:** while `UPDATE_GUI_PASSWORD` is still the public sample, host-changing actions are refused. Changing the password also clears the Home OS link code. Turning on 2FA, notification channels, Web Push, API tokens, the Home OS link, the schedule, the snapshot and the excluded packages ask for the password again. Notification and Web Push URLs cannot point at link-local addresses (including the cloud metadata address).
- **Home OS integration:** Single-use signed sign-in tickets and an embedded mode that follows Home OS styling.
- **Read-only API:** `uu_…` API Tokens for `GET /api/v1/status` (Home Assistant, Uptime Kuma…), plus an audit log and 2FA backup codes.
- **PWA & CasaOS Ready:** Installable on iOS/Android home screen; single `docker-compose.yml` works for both plain Docker and CasaOS.

## Quick Start

### Docker Compose
```bash
git clone [https://github.com/boystyle2010/ubuntu-update.git](https://github.com/boystyle2010/ubuntu-update.git)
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
| `UPDATE_GUI_PASSWORD` | *(empty)* | First login password (**required for production**). It cannot be set from the web page. Once `data/auth.json` exists, change the password in Settings |
| `RESET_AUTH` | *(empty)* | `1` replaces the account with `UPDATE_GUI_USERNAME` / `UPDATE_GUI_PASSWORD` on start and turns 2FA off. Remove it afterwards |
| `HOST_MODE` | `1` | Set to `1` to run APT on the host via `nsenter` |
| `TRUSTED_PROXIES` | *(empty)* | Comma-separated IPs/CIDRs of reverse proxies whose `X-Forwarded-For` / `X-Forwarded-Proto` headers are trusted (e.g. `172.17.0.1,10.0.0.0/8`) |

### Locked out or damaged `data/auth.json`

If `data/auth.json` cannot be read, the app refuses every request instead of opening without a password. Restore the file from a backup and restart, or:

1. Set `RESET_AUTH=1` and `UPDATE_GUI_PASSWORD` to a new password, then run `docker compose up -d`.
2. Sign in, remove `RESET_AUTH` and run `docker compose up -d` again. Turn 2FA back on if you used it.

## Read-only API

Create a Token in **Settings → API Token**, then:

```bash
curl -H "Authorization: Bearer uu_…" http://<server>:5000/api/v1/status
```

Returns JSON with `updates`, `security`, `held`, `reboot_required`, `last_check`, `updating`, `progress`, `disk_free_bytes`, `kernel`, `release_upgrade`, `app_update` and `next_auto_run`. Tokens can only read; they never update or restart the host.

## ⚠️ Security Notice

Because Host Mode requires `privileged: true` and `pid: host`, anyone authenticated to the Web UI can update or reboot the Ubuntu host.
- Always set a strong `UPDATE_GUI_PASSWORD`.
- Expose port `5000` on **LAN or VPN (Tailscale / WireGuard)** only — never directly to the public Internet.
- The Terminal (Settings → Terminal) starts as the machine's normal user. A root session needs the password again, and so does any shell when you came in from Home OS. A shell belongs to the session that opened it and ends when that session signs out. Keep it off unless you need it, and turn on 2FA when you use it.

## Project Structure

```text
ubuntu-update/
├── auth.go                    # Session cookies, CSRF, rate limiting, /login & /api/logout
├── main.go                    # HTTP server, security headers & API routes
├── types.go                   # State, Settings, History & state.json persistence
├── apt.go                     # APT check / upgrade / auto-security via nsenter
├── hostjob.go                 # apt jobs in a systemd-run unit (survive a Docker restart), dpkg repair
├── terminal.go                # Terminal: PTY + Server-Sent Events
├── system.go                  # Host OS, kernel, uptime, disk, reboot-required & held pkgs
├── Dockerfile                 # Multi-stage: golang:1.27-bookworm -> ubuntu:26.04
├── docker-compose.yml         # Docker + CasaOS (x-casaos)
├── icons/                     # 192px, 512px, 512px-maskable PNG icons
├── public/                    # manifest.webmanifest & sw.js (Service Worker)
├── templates/
│   ├── index.html             # Main iOS Liquid Glass dashboard
│   └── login.html             # Dedicated login page
├── static/
│   ├── css/app.css            # iOS Liquid Glass design system
│   └── js/                    # app.js, settings.js, i18n.js, terminal.js, termsuggest.js, fixhelp.js, vendor/xterm
├── scripts/                   # check-base-images.go & update-changelog.go
└── tools/render-icons.js      # Renders icons/icon.svg to icons/*.png (Playwright)
```

## GitHub Actions Workflows

| Workflow | Trigger | Purpose |
| :--- | :--- | :--- |
| `build.yml` | Push to `main`, PR, or manual | Runs `go vet` + `go build`, builds multi-arch (`amd64` + `arm64`), pushes `edge` + `sha-*` to GHCR (`latest` is only pushed by releases), writes Job Summary |
| `check-base-images.yml` | Weekly (Mon 03:00 UTC) or manual | Checks `golang` / `ubuntu` LTS patch updates via Docker Hub API and updates `Dockerfile` + `CHANGELOG.md`; a newer Go minor or Ubuntu LTS is only reported (notice), never applied |
| `release.yml` | **Manual only** | Creates a Verified commit via GitHub GraphQL API, pushes versioned GHCR image, creates GitHub Release |
