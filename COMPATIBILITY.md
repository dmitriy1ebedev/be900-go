# Compatibility

Verified on one real device only:

| Model | Hardware | Firmware | Verified |
| --- | --- | --- | --- |
| TP-Link Archer BE900 | v2 | 1.3.2 Build 20261119 (SG) | read: login, status, clients, Wi-Fi forms, system log, native backup; write: confirmed native transaction through Lane |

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
