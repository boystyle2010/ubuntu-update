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
### Go + Tailwind CSS 4 • Update the HOST Ubuntu Server (no UI) from a soft iOS-style glass interface

> A beautiful web UI to check, preview and install Ubuntu Server updates from your browser — no terminal needed. Host mode via Docker, PWA-ready, CasaOS support.

> **New icon (v3):** inspired by the AppManager style (glass, depth, bold colors) but drawn from scratch: solid #1e0f3d background, soft blue halo + gently glowing orange top layer, 3 stacked glass cards, white update arrow. PNGs rendered with 4x supersampling + LANCZOS, so no jagged edges. The accent follows the theme color in Settings. See `icons/icon-512.png`.
>
> **Language:** Vietnamese / English — change it in Settings → Language, saved to Settings (`language: vi | en`).
>
> **CasaOS:** a single `docker-compose.yml` works for both plain Docker and CasaOS (the `x-casaos` block + `image: ghcr.io/boystyle2010/ubuntu-update:latest`). Docker: `docker compose up -d --build`; CasaOS: paste this file into "Install a customized app" (CasaOS ignores `build:` and pulls the ready GHCR image).

This version is a complete rewrite in **Go (backend) + Tailwind CSS 4 (frontend)**, with stronger glass effects. No more Python/Flask.

## Stack

- **Backend: Go 1.23** — split into `main.go` / `types.go` / `apt.go` / `system.go` (each file < 250 lines), no heavy framework, static binary, fast, low RAM
  - `GET /` → UI, `GET /api/status`, `GET/POST /api/settings`, `POST /api/check`, `POST /api/simulate` (dry-run), `POST /api/upgrade-all`, `POST /api/upgrade/{pkg}`, `POST /api/hold/{pkg}`, `POST /api/unhold/{pkg}`, `POST /api/clean`, `POST /api/reboot`
  - Basic Auth via `UPDATE_GUI_PASSWORD`, automatic checks on the interval from Settings (default 6 hours), state + settings saved to `data/state.json`
  - Verified: `go vet` and `go build` both pass; the server runs for real and returns correct `/api/status`, `/api/settings`, `/api/simulate`.
- **Frontend: Tailwind CSS 4** — `@tailwindcss/browser@4` via CDN, no build step
  - Font **Ubuntu Sans** (Google Fonts) + Ubuntu Mono for logs
  - Custom `.glass` class defined in `<style type="text/tailwindcss">`: `backdrop-blur-3xl backdrop-saturate-200`, `bg-white/35`, white border, diagonal highlight, multi-layer shadow
  - Background has 4 slowly drifting color blobs (`blur-3xl`), plus a frosted glass overlay across the whole page
  - Dark Mode support (System / Light / Dark in Settings), package search (⌘K / Ctrl+K), gradient icons by package name

## Extra features

- **Settings (gear button):** auto-check interval (off / 1 / 2 / 6 / 12 / 24 hours), auto-install security patches, confirm before upgrading, theme, reboot reminders, excluded packages.
- **Security:** security package count (detected via the `-security` repo + `apt-check`), All / Security filter.
- **Host system:** kernel, uptime, free disk space, **Reboot required** banner when `/var/run/reboot-required` exists (with a Reboot button), held packages (`apt-mark hold` / unhold).
- **History:** every update / automatic security install is recorded and shown in the UI.
- **Cleanup & preview:** `apt autoremove + autoclean` in one click, and **Preview (dry-run)** runs `apt-get -s upgrade` before the real upgrade.

## How it works (HOST MODE)

Docker containers are isolated by default, so updating the host needs special privileges:

- `privileged: true` + `pid: host` in `docker-compose.yml`
- The Go app in the container runs commands via `nsenter` to the host's PID 1:
  ```
  nsenter --target 1 --mount --uts --ipc --net --pid -- apt-get update
  nsenter --target 1 --mount --uts --ipc --net --pid -- apt-get upgrade -y
  ```
- That means `apt`, `/var/lib/dpkg`, `/etc/apt` are the **host's**, not the container's.
- The UI shows the host name + Ubuntu version at the top of the page so you can double-check.

## Running it

### Requirements
- An Ubuntu Server machine with Docker + Docker Compose installed.
- Run the container **on that Ubuntu Server machine itself**.

### Option 1: Use Portainer on the server — clicks only

1. Portainer → **Stacks** → **Add stack**, name `ubuntu-update`
2. Paste the entire `docker-compose.yml`
3. **Change the password** `UPDATE_GUI_PASSWORD=doi-mat-khau-nay-di` to your own password
4. Click **Deploy the stack**
5. Open: `http://<IP-of-Ubuntu-Server>:5000` — log in as `admin` / your password

> Note: pasting only `docker-compose.yml` in Portainer is not enough, because the Dockerfile + `main.go` + `templates/` must exist on the server. The correct way with Portainer is to use **Git**: push this folder to Git, then choose **Repository** in Portainer, or copy the folder to the server once and use option 2 below.

### Option 2: A single command on the server (recommended)

```bash
cd ubuntu-update
# Change the password in docker-compose.yml first
docker compose up -d --build
# Open http://<IP-server>:5000
```

Stop: `docker compose down`
Rebuild after editing code: `docker compose up -d --build`

Run Go directly without Docker (for dev):
```bash
go run .   # open http://localhost:5000, HOST_MODE=0 updates only the dev machine
```

## Daily use

1. Open `http://<IP-server>:5000`
2. Check the top line: is it the right host name + your Ubuntu Server? If not, don't press update.
3. Click **Check for updates**, review old → new versions
4. Click **Update** per package, or **Update all**
5. Check the **Log** to see when it's done. Auto-scan every 6 hours.

## ⚠️ Security

The container is **privileged + pid: host** — anyone who can reach the web UI can update the whole host machine.

- **You MUST change the password** `UPDATE_GUI_PASSWORD`.
- **LAN / VPN only.** Do not expose port 5000 to the Internet.
- Safer alternative: **Cockpit** — `sudo apt install cockpit -y && sudo systemctl enable --now cockpit`, open `https://<IP-server>:9090` → Software Updates.

## GitHub Actions — build, base image, release

> **Note about the workflow folder:** in this ZIP the workflows live in `github-workflows/`
> (no leading `.`, so they are not hidden on Mac). Before pushing to GitHub,
> rename it to `.github` (`mv github-workflows .github` and `mv gitignore .gitignore`) — see
> `github-workflows/README.md`. Without the rename, GitHub will not run the workflows.

| Workflow | Runs when | What it does | What you get after it runs |
|---|---|---|---|
| `build.yml` | Push to `main`, PR, or manual run | Multi-arch build **linux/amd64 + linux/arm64** (QEMU + Buildx), pushes to GHCR on push to main (`latest` + `sha-…`). **Does not create a Release.** | New image on GHCR: `ghcr.io/boystyle2010/ubuntu-update:latest` + `sha-…`. PRs only build to test, no push. |
| `check-base-images.yml` | Mondays 03:00 UTC, or manual run | Checks the `golang` / `ubuntu` base images in `Dockerfile` via the Docker Hub API; if a new patch is available, updates it and the **bot commits straight to `main`** (no PR, no auto-release). | New patch → 1 commit by `github-actions[bot]` on `main` (`Dockerfile` + `go.mod` + `CHANGELOG.md` updated). Nothing new → no commit, nothing changes. |
| `release.yml` | **Manual only** (Actions → Release → Run workflow) | Asks for the **version number** (e.g. `v1.1.0`) → checks + updates base images → updates `CHANGELOG.md` ([Unreleased] → [vX.Y.Z]) → builds + pushes the amd64+arm64 image to GHCR (version tag + `latest`) → creates a **GitHub Release via the GitHub API** (`gh release create`), with notes from CHANGELOG. | Tag `vX.Y.Z` + **GitHub Release** (notes from CHANGELOG) + GHCR image tagged with the version and `latest` + `CHANGELOG.md` with the new version entry on `main`. |

**No automatic releases when editing code:** `release.yml` only has the `workflow_dispatch` trigger (manual run), no `on: push`. `build.yml` on push to main only pushes the `latest` image — no version tag, no release.

**Helper scripts:**
- `go run scripts/check-base-images.go --dry-run` — see which bases have a newer version (patch only within the same minor, e.g. `1.23` → `1.23.12`; it never jumps `1.23` → `1.27`).
- `go run scripts/check-base-images.go --update` — writes Dockerfile + `go.mod` + CHANGELOG.
- `go run scripts/update-changelog.go --version v1.1.0` — turns [Unreleased] into a new version.
- `go run scripts/update-changelog.go --extract v1.1.0` — gets the notes for that version (used as release notes).


## CasaOS (same single docker-compose.yml)

```bash
# Just 1 file for both Docker and CasaOS:
# - Docker:  docker compose up -d --build   (build from source, GHCR tag)
# - CasaOS:  Dashboard -> + -> Install a customized app -> paste docker-compose.yml
#   CasaOS ignores `build:` and pulls the image ghcr.io/boystyle2010/ubuntu-update:latest.
#   This image is pushed automatically by the Release workflow on GitHub,
#   or build + push it manually once:
#        docker build -t ghcr.io/boystyle2010/ubuntu-update:latest .
#        docker push ghcr.io/boystyle2010/ubuntu-update:latest
#   Change UPDATE_GUI_PASSWORD, then click Install.
```

## Push to GitHub

```bash
cd ubuntu-update
git init
git add .
git commit -m "Ubuntu Update GUI v1.0 — Go + Tailwind 4, HOST MODE, PWA, CasaOS"
git branch -M main
git remote add origin https://github.com/boystyle2010/ubuntu-update.git
git push -u origin main
```

Official repo: **github.com/boystyle2010/ubuntu-update** — every link in
`docker-compose.yml` (the `x-casaos.icon` block, `labels.icon`), the About page in the app
and the badges at the top of this README already use this repo; the CasaOS / Portainer icon loads via
jsDelivr from GitHub after pushing.

## Structure

```
ubuntu-update/
├── main.go                    # Go: HTTP server + API handlers (221 lines)
├── types.go                   # Go: types, state, save/load state.json
├── apt.go                     # Go: apt check/upgrade via nsenter
├── system.go                  # Go: host info (kernel, uptime, disk)
├── go.mod                     # module ubuntu-update, go 1.23
├── Dockerfile                 # Multi-stage: golang:1.23 build → ubuntu:24.04 runtime
├── docker-compose.yml         # 1 file for both Docker + CasaOS (build + GHCR image + x-casaos)
├── github-workflows/          # build / release / check-base-images
│   # (rename to .github before pushing to GitHub — see the README inside)
├── gitignore            # rename to .gitignore when pushing to GitHub
├── LICENSE                    # MIT
├── public/
│   ├── manifest.webmanifest   # PWA: name, 192/512 icons, standalone
│   └── sw.js                  # PWA: service worker (caches only public static files)
├── icons/                     # Only PNGs left for PWA/CasaOS (SVGs are built into static/js/icons.js)
│   ├── icon-192.png / icon-512.png / icon-512-maskable.png
│   └── README.md
├── templates/
│   └── index.html             # HTML shell, 195 lines — logic lives in static/js/
├── static/
│   ├── css/app.css            # glass, theme colors, AppManager-style Settings
│   └── js/
│       ├── icons.js           # 43 app icons + 14 UI icons + 2 SVG language flags (built in)
│       ├── i18n.js            # Vietnamese / English
│       ├── pwa.js             # add to home screen
│       ├── settings.js        # AppManager-style Settings (main page + 3 sub-pages)
│       └── app.js             # Main logic: status, package list, updates
├── tools/
│   └── make_png_icons.go      # Redraws the 192/512 PNG icons from the main icon design v2 (pure Go stdlib)
└── README.md
```

## Change the port

Change in `docker-compose.yml`:
```yaml
ports:
  - "5001:5000"   # then open http://<IP-server>:5001
```
