<div align="center">

# be900-go

Go client for the TP-Link Archer BE900 (SG firmware) LuCI protocol

**English** · [Русский](README.ru.md)

[![Go Reference](https://pkg.go.dev/badge/github.com/dmitriy1ebedev/be900-go.svg)](https://pkg.go.dev/github.com/dmitriy1ebedev/be900-go)
[![CI](https://github.com/dmitriy1ebedev/be900-go/actions/workflows/ci.yml/badge.svg)](https://github.com/dmitriy1ebedev/be900-go/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/dmitriy1ebedev/be900-go)](https://goreportcard.com/report/github.com/dmitriy1ebedev/be900-go)
[![Go version](https://img.shields.io/github/go-mod/go-version/dmitriy1ebedev/be900-go)](go.mod)
[![Tag](https://img.shields.io/github/v/tag/dmitriy1ebedev/be900-go)](https://github.com/dmitriy1ebedev/be900-go/tags)
[![License](https://img.shields.io/github/license/dmitriy1ebedev/be900-go)](LICENSE)
![Firmware](https://img.shields.io/badge/firmware-1.3.2%20Build%2020261119%20(SG)-blue)

</div>

Encrypted login, signed requests, response decoding and typed reads for status, clients, Wi-Fi forms and the router system log.

This module is the protocol half of the BE900 bridge used by Lane. It knows nothing about the host: credentials at rest, session locking, snapshots, plans, transactions and rollback stay in the embedding application.

## Contents

- [Verified firmware](#verified-firmware)
- [Install](#install)
- [Read-only example](#read-only-example)
- [Writes](#writes)
- [Session guard](#session-guard)
- [Masking](#masking)
- [Test helper](#test-helper)
- [Security](#security)
- [Changelog](#changelog)
- [License](#license)

## Verified firmware

Only Archer BE900 **v2**, **1.3.2 Build 20261119** (SG) is verified. See [COMPATIBILITY.md](COMPATIBILITY.md); other models and firmware builds are not declared compatible.

## Install

```bash
go get github.com/dmitriy1ebedev/be900-go@v0.1.0
```

## Read-only example

```go
client, err := be900.New(be900.Credentials{
	Host:     "http://10.0.0.1",
	Username: "admin", // optional, defaults to admin
	Password: os.Getenv("BE900_PASSWORD"),
})
if err != nil {
	return err
}
if err := client.Login(ctx); err != nil {
	return err
}
defer client.Logout(context.Background()) // a login evicts the router web UI

status, err := client.Status(ctx)    // admin/status?form=all, masked
clients, err := client.Clients(ctx)  // joined, sorted by MAC
wifi, err := client.WiFi(ctx)        // masked multi-band forms
log, err := client.Evidence(ctx, 50) // internet state + system log
```

A complete program is in [examples/readonly](examples/readonly).

## Writes

The write gate allows read operations (`operation=read|load|loadDevice`) and the native backup availability check without arming writes. Other form operations are refused with `BE900 production writes disabled` until the caller arms the session:

```go
client.EnableWrites()
_, err := client.Request(ctx, be900.Forms["2g"].Path, url.Values{
	"operation": {"write"},
	"channel":   {"11"},
})
```

> [!WARNING]
> `EnableWrites` is a policy gate, not a transaction. A caller that writes must present the change to its owner first, take a native backup, verify the readback, and roll back on failure. Lane implements that chain; this module only supplies the protocol.

Login is never retried: a failed login is reported once, because repeated attempts evict the owner's browser session and can lock the admin UI.

## Session guard

A router allows one admin session. Production callers pass a `Guard` so two processes cannot log in at once:

```go
type Guard interface {
	Lock() error
	Unlock()
}

client, _ := be900.New(creds, be900.WithGuard(myFlockGuard))
```

The guard is held from `Login` until `Logout`, and released if login fails. Without a guard the module allows parallel sessions; do not do that on a shared host.

## Masking

`Status`, `WiFi` and `Evidence` mask values whose key contains `psk`, `wpa_key`, `wep_key`, `password`, `secret`, `token`, `cookie` or `private_key`. `Read` and `Request` return raw payloads for callers that need digests; mask before showing them to a person.

## Test helper

`be900test` is a faithful test double: it performs the real key exchange, signature and encryption checks and serves synthetic data.

```go
server := be900test.New(t)
client, _ := be900.New(be900.Credentials{Host: server.URL, Password: be900test.Password})
```

## Security

To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Changelog

See [CHANGELOG.md](CHANGELOG.md).

## License

[MIT](LICENSE)

This project is independent and is not affiliated with or endorsed by TP-Link. "TP-Link" and "Archer" are trademarks of their respective owners.
