// Command readonly prints a masked, read-only snapshot of one Archer BE900:
// status, clients, Wi-Fi forms and the router system log. It never arms
// writes and never stores credentials.
//
// The router certificate (validity > 825 days) is accepted on macOS only
// through the on-disk SSL_CERT_FILE override; see COMPATIBILITY.md.
//
//	BE900_HOST=http://10.0.0.1 \
//	BE900_USER=admin \
//	BE900_PASSWORD=... \
//	go run ./examples/readonly
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	be900 "github.com/dmitriy1ebedev/be900-go"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	host := os.Getenv("BE900_HOST")
	user := os.Getenv("BE900_USER")
	password := os.Getenv("BE900_PASSWORD")
	if host == "" || password == "" {
		return fmt.Errorf("set BE900_HOST and BE900_PASSWORD (BE900_USER defaults to admin)")
	}
	client, err := be900.New(be900.Credentials{Host: host, Username: user, Password: password})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := client.Login(ctx); err != nil {
		return err
	}
	defer client.Logout(context.Background()) // a login evicts the router web UI

	status, err := client.Status(ctx)
	if err != nil {
		return err
	}
	clients, err := client.Clients(ctx)
	if err != nil {
		return err
	}
	wifi, err := client.WiFi(ctx)
	if err != nil {
		return err
	}
	evidence, err := client.Evidence(ctx, 50)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(map[string]any{
		"status": status, "clients": clients, "wifi": wifi, "evidence": evidence,
	}, "", "  ")
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(encoded, '\n'))
	return err
}
