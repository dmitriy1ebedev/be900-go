package be900

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// reservationForm is the BE900 SG address-reservation list. Verified shape
// from the web UI bundle (dhcp chunk): load returns the row array; insert
// posts operation=insert with the record as a JSON string in `new` plus
// index; remove posts operation=remove with key and index.
const reservationForm = "admin/dhcps?form=reservation"

// DHCPReservation is one address reservation entry as the router lists it.
// MAC uses the router's uppercase dashed form (BC-89-C1-DD-33-EA);
// AddDHCPReservation normalizes colon, dot and lowercase inputs.
type DHCPReservation struct {
	MAC      string
	IP       string
	Hostname string
	Enable   bool
}

// normalizeReservationMAC accepts any common MAC spelling and returns the
// router's uppercase dashed form, or an error for anything else.
func normalizeReservationMAC(mac string) (string, error) {
	raw := strings.NewReplacer(":", "", "-", "", ".", "").Replace(strings.TrimSpace(mac))
	if len(raw) != 12 {
		return "", fmt.Errorf("BE900 reservation MAC has %d hex digits, want 12", len(raw))
	}
	for _, c := range raw {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return "", errors.New("BE900 reservation MAC contains non-hex characters")
		}
	}
	up := strings.ToUpper(raw)
	parts := make([]string, 0, 6)
	for i := 0; i < 12; i += 2 {
		parts = append(parts, up[i:i+2])
	}
	return strings.Join(parts, "-"), nil
}

// validateReservationIP requires a literal private or loopback IPv4 address.
func validateReservationIP(ip string) (string, error) {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil || parsed.To4() == nil {
		return "", fmt.Errorf("BE900 reservation IP %q is not an IPv4 address", ip)
	}
	v4 := parsed.To4()
	if !v4.IsPrivate() && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
		return "", fmt.Errorf("BE900 reservation IP %q is not a private LAN address", ip)
	}
	return v4.String(), nil
}

// validateReservationHostname rejects empty, over-long and structurally
// unsafe hostnames before they reach the router form.
func validateReservationHostname(h string) (string, error) {
	h = strings.TrimSpace(h)
	if h == "" || len(h) > 63 {
		return "", errors.New("BE900 reservation hostname must be 1-63 characters")
	}
	for _, c := range h {
		if c <= ' ' || c == '"' || c == '\\' || c == '&' || c == '/' {
			return "", fmt.Errorf("BE900 reservation hostname %q contains an illegal character", h)
		}
	}
	return h, nil
}

// insertRecord mirrors the web UI's insert body field order: the record
// travels as a JSON string in the `new` form field (update-store insert).
type insertRecord struct {
	Enable   string `json:"enable"`
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
	MAC      string `json:"mac"`
}

// DHCPReservations lists the current address reservations. Reads stay
// available without armed writes.
func (r *Router) DHCPReservations(ctx context.Context) ([]DHCPReservation, error) {
	raw, err := r.Request(ctx, reservationForm, url.Values{"operation": {"load"}})
	if err != nil {
		return nil, err
	}
	var list []struct {
		MAC      string `json:"mac"`
		IP       string `json:"ip"`
		Hostname string `json:"hostname"`
		Enable   string `json:"enable"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, ErrProtocol
	}
	out := make([]DHCPReservation, 0, len(list))
	for _, e := range list {
		out = append(out, DHCPReservation{MAC: e.MAC, IP: e.IP, Hostname: e.Hostname, Enable: e.Enable == "on"})
	}
	return out, nil
}

// AddDHCPReservation inserts one reservation at list position 0. The write
// gate of Request applies: the session must be armed with EnableWrites.
func (r *Router) AddDHCPReservation(ctx context.Context, rec DHCPReservation) error {
	mac, err := normalizeReservationMAC(rec.MAC)
	if err != nil {
		return err
	}
	ip, err := validateReservationIP(rec.IP)
	if err != nil {
		return err
	}
	host, err := validateReservationHostname(rec.Hostname)
	if err != nil {
		return err
	}
	enable := "off"
	if rec.Enable {
		enable = "on"
	}
	body, err := json.Marshal(insertRecord{Enable: enable, Hostname: host, IP: ip, MAC: mac})
	if err != nil {
		return ErrProtocol
	}
	_, err = r.Request(ctx, reservationForm, url.Values{
		"operation": {"insert"},
		"new":       {string(body)},
		"index":     {"0"},
	})
	return err
}

// removeKeyAlphabet mirrors the web UI's client-side row-key generator
// (vendor nanoid variant, 21 characters). The router accepts an arbitrary
// key together with the row index; live probe 2026-12-29 confirmed remove
// with index only fails (HTTP 500) while key+index succeeds.
const removeKeyAlphabet = "useandom-26T198340PX75pxJACKVERYMINDBUSHWOLF_GQZbfghjklqvwyzrict"

func randomRemoveKey() string {
	b := make([]byte, 21)
	if _, err := rand.Read(b); err != nil {
		return "be900-remove-key"
	}
	out := make([]byte, len(b))
	for i, c := range b {
		out[i] = removeKeyAlphabet[int(c)&63]
	}
	return string(out)
}

// RemoveDHCPReservation deletes the reservation at list position index.
// The router requires a row key plus the index (the web UI sends both; the
// key value is render-local and arbitrary). The write gate of Request
// applies.
func (r *Router) RemoveDHCPReservation(ctx context.Context, index int) error {
	if index < 0 {
		return fmt.Errorf("BE900 reservation index %d is negative", index)
	}
	_, err := r.Request(ctx, reservationForm, url.Values{
		"operation": {"remove"},
		"key":       {randomRemoveKey()},
		"index":     {strconv.Itoa(index)},
	})
	return err
}
