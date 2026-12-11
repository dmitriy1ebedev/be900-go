# Security

This module logs into a router admin interface. Treat every credential, cookie,
session token and native configuration backup as a secret.

- Never commit router credentials, backups, captures, real MAC addresses,
  SSIDs, public IPs or Home Assistant storage files.
- Report a vulnerability privately through GitHub Security Advisories
  ("Report a vulnerability" on the repository page), not in a public issue.
- A login evicts the router web UI and any other admin session. Do not retry a
  failed login automatically, and serialize sessions with a `Guard`.
- Writes are refused until `EnableWrites` is called. Do not build an
  unattended writer on top of this module without a snapshot, readback and
  rollback chain.
