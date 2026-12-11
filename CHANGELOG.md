# Changelog

## v0.1.0 — 2026-12-11

- First public release: SG login (keys/auth/login), AES-CBC bodies, HMAC/RSA
  signatures, response decoding.
- Reads: status, clients, Wi-Fi forms, internet state and system log, with
  masking.
- Native configuration backup/restore transfer.
- Write gate (`EnableWrites`) and host `Guard` for session serialization.
- `be900test` protocol double with synthetic data.
- Verified on Archer BE900 v2, firmware 1.3.2 Build 20261119.
