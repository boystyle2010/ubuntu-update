# Changelog

All notable changes to this project are documented here.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [v0.1.1] - 2026-12-07

### Changed

- Update apt.go
- Update types.go
- Update app.css
- Update pwa.js
- Update settings.js
- Update app.js
- Update i18n.js
- Update index.html
- Update CHANGELOG.md
- Update types.go
- Update apt.go
- Update sw.js

## [v0.1.0] - 2026-12-07

### Base images

- Update golang base image 1.23-bookworm -> 1.23.12-bookworm

### Added
- Vietnamese / English language in Settings (`language: vi | en`).
- CasaOS support: `x-casaos` block in `docker-compose.yml`, a separate `docker-compose.casaos.yml` file, CasaOS icon.
- GitHub Actions: multi-arch build (amd64 + arm64), weekly base-image check, manual release.
