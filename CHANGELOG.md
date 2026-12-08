# Changelog

All notable changes to this project are documented here.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [v0.5.3] - 2026-12-08

### Fixed
- iPhone: the bottom of the wallpaper now eases into the base colour, so it blends with the strip Safari paints under its floating toolbar (visible seam in Settings).

## [v0.5.2] - 2026-12-08

### Changed
- Wallpapers use a tinted base colour like Home OS / AppManager Pro (e.g. navy `#090f1d` instead of pure black) with glows spread down to the bottom edge, so the page fills the whole screen on iPhone, including the strip behind Safari's floating toolbar.

## [v0.5.1] - 2026-12-08

### Changed
- New app icon (console window + update badge) in the same style as AppManager Pro and OmniDrive; `icons/icon.svg` is the source, PNGs are rendered with `tools/render-icons.js`.
- Pushes to `main` now publish the `edge` image; `latest` is only published by releases.

### Fixed
- Host tiles (kernel / disk / uptime) no longer wrap: short value on one line with a small second line (e.g. `7.0.0-38` / `generic`).
- Redesigned the default-password and reboot-required notices: tinted card, readable text and a full-width action button.
- Home page wallpaper was hidden behind the page background (only black was visible).
- Settings wallpaper did not reach the bottom of the screen behind Safari's toolbar on iPhone.
- Image now carries OCI labels (version, source), so AppManager Pro and other update checkers show the real version instead of `latest`.

## [v0.5.0] - 2026-12-08

### Added
- **Junk Cleaner 2.0:** Background cleanup job with live progress, two new categories (crash reports, disabled Snap revisions), per-item details (e.g. packages `autoremove` will remove) and a confirmation listing exactly what will be cleaned. The **Clean Up** button on the home page now opens the cleaner and shows how much space can be freed.
- **Confirmation dialogs:** Glass confirm dialogs with a "This will…" list for upgrade all / upgrade one, hold / unhold, reboot, cleanup, password change, disabling 2FA, logout and closing Settings with unsaved changes.
- **Appearance:** Any accent color with a hex code field, 5 wallpapers, glass blur and surface opacity sliders, Dark / Light / Auto theme.
- **About page:** App update card (current vs latest, release notes, check now), server info, links and license.
- **Default password warning** on the home page when the sample password from `docker-compose.yml` is still in use.
- `TRUSTED_PROXIES` environment variable for running behind a reverse proxy.

### Changed
- Redesigned UI to match Home OS / AppManager Pro: stronger glass, consistent rounded corners in Settings, Settings with a draft + save bar, solid PWA status bar in the same color as the header.
- Login page redesigned with the shared design system and a 6-cell OTP input (paste, autofill, auto-submit, countdown).
- Tailwind CSS is compiled at image build time (no CDN); QR code library is bundled.
- Release changelog generation groups conventional commits and no longer writes placeholder sections.

### Removed
- "Calm background" setting.

### Fixed
- Brute-force lockout never triggered after 5 failed sign-ins.
- Cleanup button on the home page was not connected to the junk cleaner.

### Security
- Only trust `X-Forwarded-For` / `X-Forwarded-Proto` from `TRUSTED_PROXIES` (lockout could be bypassed by spoofing the header).
- Reject cross-site state-changing requests (Origin / Sec-Fetch-Site check), add Content-Security-Policy, COOP, CORP and HSTS (over HTTPS).
- Limit OTP guesses to 3 per sign-in ticket; wrong current-password checks count toward the lockout.
- `apt-get install` for single packages uses `--only-upgrade` so the UI cannot install new packages.
- Validate app update links and release notes from GitHub; no directory listing for static files.

## [v0.4.0] - 2026-12-08

Disk & Junk Cleaner, PBKDF2-SHA256 credential management, and 2FA OTP authentication.

### Added
- **Disk & Junk Cleaner:** Inspect host disk usage (used, free, percentage) and selectively clean 5 safe categories (APT cache, unused `autoremove` packages, systemd journal logs, old rotated logs, and stale `/tmp` files) with freed-space reporting.
- **Account Management:** Change username and password directly in **Settings → Security & Login**, persisted to `data/auth.json` (with `RESET_AUTH=1` recovery support).
- **Two-Factor Authentication (2FA OTP):** Standard RFC 6238 TOTP support with client-side QR code setup, secret key copy, replay protection, and a 2-step OTP flow on `/login`.

### Security
- **Encrypted Passwords:** Switched password storage to **PBKDF2-HMAC-SHA256** (210,000 iterations + 16-byte random salt) and automatically revoke other active sessions when the password is changed.

### Fixed
- Removed the left border line on mobile in the Settings drawer and updated the English language flag to the US flag.
- Blended top/bottom background edges on `/login` with the iOS status bar and reset scroll position to top when navigating to Settings sub-pages.

## [v0.2.0] - 2026-12-07

### Added
- Dedicated iOS Liquid Glass login page (`/login`) with HttpOnly session cookies, CSRF protection, and brute-force rate limiting.
- Redesigned iOS Liquid Glass UI across dashboard, settings drawer, and app icon.

### Fixed
- Unified Vietnamese / English translations across UI, history, disk info, and settings.
- Hardened APT package validation against argument injection and added `dpkg` execution lock.

## [v0.1.0] - 2026-12-07

### Base images
- Update golang base image `1.23-bookworm` -> `1.23.12-bookworm`

### Added
- Initial Go + Tailwind CSS 4 release with Host Mode (`nsenter`), CasaOS support, PWA, and EN/VI settings.
