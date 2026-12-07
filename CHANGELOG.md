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
