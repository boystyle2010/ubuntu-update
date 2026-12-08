# Changelog

All notable changes to this project are documented here.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [v0.4.0] - 2026-12-08

### Changed

- Release v0.4.0

## [v0.4.0] - 2026-12-07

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
