# be900-go

[Русский](README.ru.md) · **English**

[![Version](https://img.shields.io/github/v/tag/dmitriy1ebedev/be900-go?sort=semver&label=version)](https://github.com/dmitriy1ebedev/be900-go/tags) [![CI](https://github.com/dmitriy1ebedev/be900-go/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/dmitriy1ebedev/be900-go/actions/workflows/ci.yml) [![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[![Go 1.24+](https://img.shields.io/badge/Go-1.24%2B-00ADD8)](go.mod) [![Go API reference](https://pkg.go.dev/badge/github.com/dmitriy1ebedev/be900-go.svg)](https://pkg.go.dev/github.com/dmitriy1ebedev/be900-go)

A Go library for the **TP-Link Archer BE900**. Read connected clients, Wi-Fi settings, internet status, and the system log from the router's local web interface. Use the included example for a quick snapshot, or import the library into a service or tool of your own.

## Compatibility

Verified on **Archer BE900 v2** with firmware **1.3.2 Build 20261119 (SG)**. Other hardware revisions, regions, and firmware builds are not verified. Check [compatibility](COMPATIBILITY.md) before relying on it.

The example needs **Go 1.24+**, access to the router's local web address, and the router administrator password. **Logging in can end an existing browser session.** Run it when no one is using the router admin page.

## Quick start: read-only snapshot

In Bash, enter the same URL you use to open the router admin page, including `http://` or `https://`. The password will not appear as you type.

```bash
git clone https://github.com/dmitriy1ebedev/be900-go.git
cd be900-go
read -r -p "Router URL: " BE900_HOST
read -rs -p "Router admin password: " BE900_PASSWORD
printf '\n'
BE900_HOST="$BE900_HOST" BE900_PASSWORD="$BE900_PASSWORD" \
  go run ./examples/readonly
unset BE900_PASSWORD
```

The [example](examples/readonly) prints JSON to standard output. It does not change settings or download a backup. The username defaults to `admin`; export `BE900_USER` first if yours is different.

## What you can read

- **Router status:** `Status` retrieves the router's status view.
- **Connected clients:** `Clients` combines the client views into a list sorted by MAC address.
- **Wi-Fi:** `WiFi` reads configuration forms for the supported bands.
- **Internet and system log:** `Evidence` collects internet status and recent system-log entries.
- **Native configuration backup:** `Backup` returns the router's backup file as bytes. The caller decides where to store it. Treat it as sensitive and do not share it publicly.

The example emits `status`, `clients`, `wifi`, and `evidence`. Some secret fields are masked, but the result can still identify devices and networks. Review the output before posting it in an issue.

## Use it in your Go project

```bash
go get github.com/dmitriy1ebedev/be900-go@v0.1.0
```

This example shows the session lifecycle and prints the number of connected clients. Pass credentials from your application's configuration rather than hard-coding them.

```go
package example

import (
	"context"
	"fmt"
	"time"

	be900 "github.com/dmitriy1ebedev/be900-go"
)

func printClientCount(ctx context.Context, address, password string) error {
	client, err := be900.New(be900.Credentials{Host: address, Password: password})
	if err != nil {
		return err
	}
	if err := client.Login(ctx); err != nil {
		return err
	}
	defer func() {
		logoutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = client.Logout(logoutCtx)
	}()

	clients, err := client.Clients(ctx)
	if err != nil {
		return err
	}
	fmt.Println(len(clients))
	return nil
}
```

See the [Go API reference](https://pkg.go.dev/github.com/dmitriy1ebedev/be900-go) for other methods. The library handles login, signing, encryption and response decoding. The caller controls scheduling and credentials, and can supply a `Guard` to serialize logins when several processes share the router. Avoid automatic login retries.

## Writes and recovery

Writes and configuration restore are **off by default**. The library exposes protocol operations, not a transaction manager. An application that explicitly enables writes is responsible for owner approval, a native backup, checking what actually changed, and a way to roll back. Start with the read-only example if your goal is diagnostics.

## Testing and support

Run `go test ./...` from the repository. The tests use synthetic data; they do not need a router. The [`be900test` package](be900test) provides a fake router for application tests. GitHub CI checks formatting, vet, tests, and both build commands.

If login fails, check the router URL, credentials and firmware before trying again. If reporting compatibility, include the hardware revision and exact firmware build, but not live credentials, device IDs or backups.

[Changelog](CHANGELOG.md) · [Roadmap](ROADMAP.md) · [Security](SECURITY.md) · [MIT license](LICENSE)
