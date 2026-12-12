# be900-go

[Русский](README.ru.md) · **English**

[![CI](https://github.com/dmitriy1ebedev/be900-go/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/dmitriy1ebedev/be900-go/actions/workflows/ci.yml) [![Go reference](https://pkg.go.dev/badge/github.com/dmitriy1ebedev/be900-go.svg)](https://pkg.go.dev/github.com/dmitriy1ebedev/be900-go) [MIT license](LICENSE)

A Go library for reading data from a TP-Link Archer BE900 on your local network. Use it to see which devices are connected, check the router's internet and Wi-Fi status, or inspect its system log from a script or a Go application.

## Will it work with my router?

Tested on **Archer BE900 v2**, firmware **1.3.2 Build 20261119 (SG)**. Other hardware revisions, regions and firmware builds are not verified. See the [compatibility notes](COMPATIBILITY.md).

You need Go 1.24 or newer, the address of the router's web interface, and its administrator password. **A login can end an existing browser session on the router.** Run the example when no one is using the admin page.

## Try it without changing settings

Clone this repository and run the [read-only example](examples/readonly). In Bash, enter the full address you normally open in your browser, including `http://` or `https://`. The password prompt does not echo your input.

```bash
git clone https://github.com/dmitriy1ebedev/be900-go.git
cd be900-go
read -r -p "Router URL: " BE900_HOST
read -rs -p "Router admin password: " BE900_PASSWORD
printf '\n'
BE900_HOST="$BE900_HOST" BE900_PASSWORD="$BE900_PASSWORD" go run ./examples/readonly
unset BE900_PASSWORD
```

The example prints JSON with four sections: router status, connected clients, Wi-Fi settings, and internet and system-log details. It does not change settings or download a backup. It uses `admin` by default; set `BE900_USER` if yours differs.

## Use it in your Go project

```bash
go get github.com/dmitriy1ebedev/be900-go@v0.1.0
```

The [Go API reference](https://pkg.go.dev/github.com/dmitriy1ebedev/be900-go) covers login, logout and the data methods. The library handles the router protocol, including login encryption and request signing. For tests without a physical router, use the [`be900test` simulator](be900test).

Writes and restoring a backup are disabled by default. If your application deliberately enables them, it must handle authorization, backups, verification and rollback itself. Some fields are masked, but output can still contain private network details. Review it before sharing.

[Changelog](CHANGELOG.md) · [Security and vulnerability reporting](SECURITY.md)
