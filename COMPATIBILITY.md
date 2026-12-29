# Compatibility

Verified on one real device only:

| Model | Hardware | Firmware | Verified |
| --- | --- | --- | --- |
| TP-Link Archer BE900 | v2 | 1.3.2 Build 20261119 (SG) | read: login, status, clients, Wi-Fi forms, system log, native backup; write: confirmed native transaction through Lane; DHCP address reservations: list/insert/remove live-probed 2026-12-29 (remove requires a render-local key plus the row index; index alone returns HTTP 500) |

Nothing else is declared compatible. A different model, hardware revision or
firmware build may use another login scheme, form layout or signature rule;
do not assume it works because the web UI looks similar.

If you verify another combination, open an issue with the exact model,
hardware revision, firmware build string (from `admin/firmware?form=upgrade`)
and which read operations worked. Never paste credentials, cookies, tokens,
real MAC addresses, SSIDs, public IP addresses or router backups.

The test fixture in `testdata/` is synthetic: TEST-NET addresses
(`192.0.2.0/24`), locally administered MAC addresses and `fixture` names. It
documents response shapes, not version support.

## Origin forms and TLS on macOS

`VerifyOrigin` accepts two origin forms:

- a private/loopback **IP literal** (classic form);
- a **hostname** whose DNS answer is exclusively private/loopback (required
  when the router certificate carries only a DNS SAN, e.g. `tplinkwifi.net`).
  Every dial is re-resolved and pinned to validated private addresses, so the
  hostname form keeps the same SSRF boundary as the IP form.

On macOS the BE900 certificate (validity well over 825 days) is rejected by
the platform verifier (`x509: "…" certificate is not standards compliant`).
Point `SSL_CERT_FILE` at a pinned copy of the router certificate to use the
on-disk pool instead; since Go 1.27 (this module declares `go 1.27`) that
override also bypasses the platform policy. Binaries built from an older
language version keep the platform policy and need
`GODEBUG=x509sslcertoverrideplatform=1` plus the same `SSL_CERT_FILE`.
Treat the pinned certificate as host state: refresh it if the router is
reset or reinstalled, and never ship it in a public repository.
