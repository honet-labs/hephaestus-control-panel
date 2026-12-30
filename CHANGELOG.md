# Changelog

All notable changes are documented here. This project follows
[Semantic Versioning](https://semver.org/) and
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- `SECURITY.md`, `CODE_OF_CONDUCT.md`, issue and pull request templates,
  Dependabot updates.
- Prettier configuration and `format`/`format:check` scripts for the frontend.
- Self-hosted Inter and JetBrains Mono fonts (no external font requests).

### Changed

- Frontend HTTP calls go through one module (`web/src/lib/api.ts`).
- GitHub Actions are pinned to commit SHAs; the PostgreSQL image is pinned by digest.
- Go tooling: `gofmt` and `golangci-lint` gates in CI.

### Fixed

- SSH host credentials fail closed when encryption or decryption fails instead
  of silently dropping or misreading the secret.
- WireGuard client configs use the server's public IP and real listen port.
- WireGuard peers can be edited, and delete/add show progress and stop with a
  clear error instead of hanging.

### Removed

- Dead service and repository functions reported by `deadcode`.
- The stale `update-versi.sh` duplicate.
