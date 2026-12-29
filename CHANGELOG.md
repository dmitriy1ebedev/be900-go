# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Until v1.0.0 the public API may change between minor versions.

## [0.2.0] - 2026-12-29

### Added

- Hostname origins in `VerifyOrigin` for routers whose certificate carries
  only a DNS SAN (`tplinkwifi.net`): the answer must be exclusively
  private/loopback and every dial is re-resolved and pinned to validated
  private addresses (`pinnedPrivateDial`), preserving the SSRF boundary.
- Typed DHCP address-reservation API: `DHCPReservations`,
  `AddDHCPReservation` (normalized MAC/IP/hostname validation, insert at
  position 0) and `RemoveDHCPReservation` (render-local key plus row index,
  as the firmware requires). Live-probed on the reference router
  2026-12-29; `be900test` accepts index-based reservation removal.
- `origin_test.go` covering IP literals, hostname answers (private, mixed,
  public, unresolvable, unspecified AAAA) and the dial pinning refusal.
- Russian README (`README.ru.md`) with a language switcher.
- Status badges in the README.
- Keep a Changelog structure for this file.

### Changed

- Module language version raised to `go 1.27` (CI container `golang:1.27-trixie`).
  On macOS this makes the `SSL_CERT_FILE` override bypass the platform
  certificate policy, which rejects the BE900's long-lived router
  certificate; see COMPATIBILITY.md.

### Fixed

- `post()` now wraps the underlying transport error instead of returning an
  opaque message, so TLS/DNS failures are diagnosable.
- CI build checks no longer require VCS metadata from the container checkout.
- Roadmap phases and item IDs are recognized by MCPshka.

## [0.1.0] - 2026-12-11

First public release.

### Added

- Login for SG firmware: key exchange, auth and login (`keys`/`auth`/`login`).
- Protocol layer: AES-CBC request and response bodies, HMAC and RSA signatures, response decoding.
- Typed reads: status, clients, Wi-Fi forms, internet state and system log. Sensitive values are masked.
- Native configuration backup and restore transfer.
- Write gate (`EnableWrites`): every non-read form operation is refused until the session is armed.
- Host `Guard` interface to serialize access to the router's single admin session.
- `be900test`: test double that performs the real key exchange, signature and encryption checks and serves synthetic data.
- Read-only example program in `examples/readonly`.
- `COMPATIBILITY.md` and `SECURITY.md`.

### Verified on

- TP-Link Archer BE900 v2, firmware 1.3.2 Build 20261119 (SG).

[Unreleased]: https://github.com/dmitriy1ebedev/be900-go/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/dmitriy1ebedev/be900-go/releases/tag/v0.2.0
[0.1.0]: https://github.com/dmitriy1ebedev/be900-go/releases/tag/v0.1.0
