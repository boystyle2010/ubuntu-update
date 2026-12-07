# Changelog

All notable changes to this project are documented here.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [v0.1.0] - 2026-12-07

### Base images

- Update golang base image 1.23-bookworm -> 1.23.12-bookworm

### Added
- Vietnamese / English language in Settings (`language: vi | en`).
- CasaOS support: `x-casaos` block in `docker-compose.yml`, a separate `docker-compose.casaos.yml` file, CasaOS icon.
- GitHub Actions: multi-arch build (amd64 + arm64), weekly base-image check, manual release.

## [v1.0.0] - 2026-12-06

### Added
- Go + Tailwind CSS 4, HOST MODE: updates the host Ubuntu Server via `nsenter`, not inside the container.
- Soft, easy-on-the-eyes iOS glass UI, Soft Mode, Rounded / Sharp / Squircle / Pill corner styles.
- Settings: auto-check interval, auto-install security patches, theme, package exclusions, hold/unhold.
- PWA: add to home screen, manifest + service worker, × button to dismiss the notice for 7 days.
- Main icon v2 (with depth) + 44 symbolic SVG icons for popular Linux apps.
- Docker Compose + multi-stage Dockerfile (golang:1.23-bookworm, ubuntu:24.04).

## [Unreleased]

### Changed
- Split the frontend + backend into many small files, each < 250 lines:
  Go: `main.go` (server + API), `types.go` (types + state), `apt.go` (check/upgrade),
  `system.go` (host info); Frontend: `templates/index.html` (shell, 195 lines),
  `static/css/app.css`, `static/js/{icons,i18n,pwa,settings,app}.js`.
- App icons built into `static/js/icons.js` (43 icons, 1 file) — deleted the 43 loose
  `icons/*.svg` files from the repo, keeping only PNGs for PWA/CasaOS.
- AppManager-style Settings: main page grouped into Dark Mode / Personalization / General /
  Security & Accounts, sub-pages Appearance (theme color, text size, UI style, glass blur,
  surface opacity), Language (hand-drawn SVG flags, no emoji), General.
- New settings: `theme_color` (pink/blue/purple/green/orange), `text_size`
  (small/default/large/huge), `glass_blur` (0-60px), `surface_opacity` (10-100%).

### Changed (2026-12-06, continued)
- Glass `.btn-glass` button (round, frosted, light border, blur) for the Back / × buttons in Settings, following the sample About screenshot.
- Removed placeholder rows in Settings (Servers, Vulnerability Scan, Security, SSO) — features the app doesn't have are not added, as requested.
- Added an About page (from Settings): large app icon, name, description, v1.0.0 + Host Mode pills, GHCR image, Source code / Releases & changelog / GHCR image / Report a bug links, MIT License card. GitHub links used the placeholder `boystyle2010/ubuntu-update`, to be replaced with the real repo after pushing.

### Changed (2026-12-06, icon v3)
- Redrew the main icon in the AppManager style: dark blue gradient background, 2x2 grid of
  rounded white tiles with drop shadows, top-right tile in the accent color with a white update arrow.
- Colors can change: the accent tile in the UI (inline SVG) uses `var(--accent)`, so it
  follows the theme color in Settings (Pink/Blue/Purple/Green/Orange); the PNG for PWA
  uses the default Pink -> purple, redrawn with `tools/make_png_icons.py`.
- `theme_color` (manifest + meta) changed to #1e3a8a to match the new icon background.

### Changed (2026-12-06, compose + repo + icon v3)
- Merged the 2 compose files into 1: only `docker-compose.yml` remains, for both Docker
  (`docker compose up -d --build`) and CasaOS (paste the file into "Install a customized app",
  CasaOS ignores `build:` and pulls `ghcr.io/boystyle2010/ubuntu-update:latest`).
  Deleted `docker-compose.casaos.yml`.
- Official repo: **boystyle2010/ubuntu-update** — replaced all `<user>/<repo>` placeholders
  in compose, README, the About page, and badges.
- Main icon v3 drawn from scratch (NOT a copy of the AppManager icon, only style-inspired):
  aubergine -> indigo background, 3 stacked glass cards, top card in orange gradient
  with a white arrow. The accent layer in the UI uses `var(--accent)`, so it follows the theme.

### Changed (2026-12-06, solid icon background + zip without dot folders)
- Main icon: removed the gradient background, using a SOLID #31206b background with 2 curving flow lines
  (indigo lighter than the background + 1 thin orange line). The top layer is still solid orange #ff7a2f,
  and follows the theme in the UI (var(--accent)).
- Workflows moved from `.github/` to `github-workflows/` (no leading dot, not hidden
  on Mac). Before pushing to GitHub, rename it back to `.github`
  (`mv github-workflows .github`) — see `github-workflows/README.md`.

### Changed (2026-12-06, more solid icon background)
- Icon background darker and more solid: #31206b -> #1e0f3d (dark black-purple, no gradient).
  The flow lines were faded (color close to the background #2e1f5e, thinner) so the
  background still looks solid overall, with the flow only visible up close. theme_color changed to #1e0f3d.

### Changed (2026-12-06, flowing light)
- Background still solid #1e0f3d, added FLOWING LIGHT: 2 glowing curving light streaks
  (white-blue at the bottom, orange at the top) — a soft glow halo (blur) + a thin bright core.
  SVG uses the feGaussianBlur filter, PNG is drawn via an overlay + GaussianBlur.

### Fixed (2026-12-06, real build check)
- Fixed a Go compile error: `mux.Handle("/icons/", ...ServeHTTP)` and
  `mux.Handle("/static/", ...ServeHTTP)` had the wrong type (a method value, not an
  http.Handler) — the build failed from when the /icons/ and /static/ routes were added.
  Fixed to `mux.Handle(path, http.StripPrefix(...))`.
- Removed the unused `log` import in `apt.go` (caused a build error).
- Verified for real with Go 1.23.4: `go vet` OK, `go build` OK, ran a live test server:
  `/`, `/api/status`, all `/static/js/*.js`, `/static/css/app.css`,
  `/manifest.webmanifest`, `/sw.js`, `/icons/icon-*.png` all return 200.
  POST `/api/settings` with the new `theme_color`/`text_size`/`glass_blur`/
  `surface_opacity`/`language`/`corner_style` saves correctly and survives
  a server restart.

### Changed (2026-12-06, glowing icon, lines removed)
- Removed all lines/flow from the icon (both SVG and PNG).
- Icon glows gently: blue halo around the edge + the orange top layer glowing
  (SVG: feGaussianBlur filter; PNG: a blurred copy placed behind the real layer).
  Background still solid #1e0f3d. Self-drawn design (3 stacked glass cards + arrow),
  not a copy of the OmniDrive or AppManager icons.

### Changed (2026-12-06, higher-quality icon)
- Redrew the icon to professional icon standards (self-designed, not a copy):
  low-alpha, large-blur outer halo (soft, no hard ring);
  a very faint white light glow above the background; SOFT (blurred) drop shadows under each layer;
  the orange layer with a very subtle vertical gradient #ffa25e -> #ff7a2f; a thinner arrow
  with a soft shadow. Removed all lines — the top edge of each layer now only has a fading
  light glow (fade), no lines left.

### Fixed (2026-12-06, jagged edges removed)
- Jagged edges were caused by PIL ImageDraw not antialiasing. Fixed with
  4x supersampling: the icon is drawn at 2048px, then downscaled to 512/192 with
  LANCZOS — rounded corners, diagonals and the arrow are as smooth as vectors.
  Checked by zooming 3x into the arrow area: the edges are smooth color gradients,
  no more stair steps.
- The arrow is drawn as a SOLID polygon (not 3 joined lines) — closed joins,
  no gap at the arrow tip. The SVG in the app was also changed to a polygon.

### Changed (2026-12-06, Dependabot removed — bot auto-commits new bases)
- Removed Dependabot entirely (`github-workflows/dependabot.yml` deleted).
- `check-base-images.yml`: no more PRs — the bot commits straight to `main`
  when a new base image (golang/ubuntu patch) is available, with a CHANGELOG [Unreleased] entry.
  Still runs Mondays 03:00 UTC or on manual run.
- Releases still only run when you trigger them manually (`workflow_dispatch`, enter the version number)
  — no automatic releases on commit, including bot commits.

### Fixed (2026-12-06, release.yml fix)
- Fixed the error that made GitHub report "Invalid workflow file" (Startup failure):
  a step name on line 68 was missing one `}` — `[${{ inputs.version }]` became
  `[${{ inputs.version }}]`. Re-scanned all 3 workflows; no more
  unclosed `${{ ... }` expressions.

### Changed (2026-12-06, workflow summary table)
- Added a "What you get after it runs" column to the workflow summary table in the README:
  it states clearly what each run produces (which GHCR image, which commit, which release).

### Changed (2026-12-07, pure Go — no more Python)
- The last 3 Python files are gone, the repo is now 100% Go:
  `scripts/check-base-images.py` -> `scripts/check-base-images.go`,
  `scripts/update-changelog.py` -> `scripts/update-changelog.go`,
  `tools/make_png_icons.py` -> `tools/make_png_icons.go`
  (pure Go stdlib: own Gaussian/box blur, rounded-rectangle mask, vertical
  gradient and polygon fill — no PIL, no external dependencies).
- Icon PNGs are still drawn at 4x supersampling and downscaled with a 4x4
  box average, so edges stay smooth with no jagged lines. Verified pixel
  by pixel against the old PIL output: same halo profile, same card color
  (255,151,81), same background.
- Workflows (`check-base-images.yml`, `release.yml`) now use
  `go run scripts/...` with an `actions/setup-go@v5` step (Go 1.23).
  The two single-file tools in `scripts/` carry a `//go:build ignore` tag
  so `go vet ./...` stays green (two `main` functions cannot share one
  package); `go run scripts/<tool>.go` still works as before.
- Note: `static/js/icons.js` still maps the apt package names
  `python3` / `python3.10` / `python3.12` to the Python app icon — those
  are real Ubuntu package names, not Python code.

### Fixed (2026-12-06, Dockerfile COPY bug)
- Dockerfile only copied `main.go` into the build stage, so `go build`
  failed with undefined types from `types.go` / `apt.go` / `system.go`.
  Changed to `COPY *.go ./`. (Found while converting the Python scripts
  to Go; the Docker build had never reached this step before because
  release.yml failed earlier at YAML parsing.)
