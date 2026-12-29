package be900

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"time"
)

// Form names one BE900 web form endpoint and the operation used to read it.
// Writable marks settings Lane may change through a confirmed transaction;
// it never enables a write by itself.
type Form struct {
	Path, Operation string
	Writable        bool
}

// Forms is the BE900 form catalog verified on the reference firmware.
var Forms = map[string]Form{
	"client_signals":    {"admin/smart_network?form=game_accelerator", "loadDevice", false},
	"statistics":        {"admin/wireless?form=statistics", "load", false},
	"status":            {"admin/status?form=all", "read", false},
	"firmware":          {"admin/firmware?form=upgrade", "read", false},
	"2g":                {"admin/wireless?form=wireless_2g", "read", true},
	"5g":                {"admin/wireless?form=wireless_5g", "read", true},
	"5g_2":              {"admin/wireless?form=wireless_5g_2", "read", true},
	"6g":                {"admin/wireless?form=wireless_6g", "read", true},
	"smart_connect":     {"admin/wireless?form=smart_connect", "read", true},
	"mlo":               {"admin/wireless?form=mlo_host", "read", true},
	"wireless_multi":    {"admin/wireless?form=wireless_multi", "read", true},
	"iot_2g":            {"admin/wireless?form=iot_2g", "read", true},
	"iot_5g":            {"admin/wireless?form=iot_5g", "read", true},
	"guest_2g":          {"admin/wireless?form=guest_2g", "read", true},
	"guest_5g":          {"admin/wireless?form=guest_5g", "read", true},
	"guest_5g_2":        {"admin/wireless?form=guest_5g_2", "read", true},
	"guest_6g":          {"admin/wireless?form=guest_6g", "read", true},
	"eco":               {"admin/wireless?form=eco", "read", true},
	"twt":               {"admin/wireless?form=twt", "read", true},
	"ofdma":             {"admin/wireless?form=ofdma", "read", true},
	"ofdma_mimo":        {"admin/wireless?form=ofdma_mimo", "read", true},
	"wireless_addition": {"admin/wireless?form=wireless_addition_setting", "read", true},
	"dhcp_clients":      {"admin/dhcps?form=client", "load", false},
	"reservations":      {"admin/dhcps?form=reservation", "load", true},
	"dhcp":              {"admin/dhcps?form=setting", "read", true},
	"iot_security":      {"admin/iot_security?form=enable", "read", true},
	"isolated_iot":      {"admin/iot_security?form=isolated_devices_iot", "load", false},
	"isolated_main":     {"admin/iot_security?form=isolated_devices_main", "load", false},
	"isolated_list":     {"admin/iot_security?form=isolated_list", "load", true},
	"easymesh":          {"admin/easymesh?form=easymesh_enable", "read", true},
	"mesh_status":       {"admin/easymesh?form=get_status", "read", false},
	"mesh_topology":     {"admin/easymesh_network?form=get_mesh_topo", "read", false},
	"mesh_devices":      {"admin/easymesh_network?form=get_mesh_device_list_all", "read", false},
	"survey":            {"admin/wireless?form=survey", "read", false},
	"survey_bssid":      {"admin/wireless?form=survey_bssid_list", "read", false},
	"vpn_profiles":      {"admin/vpn?form=server", "load", false},
	"vpn_device_list":   {"admin/vpn?form=vpn_user_list", "load", false},
}

// Read fetches one known form and returns its decoded JSON value. The value
// is raw router data; call Mask before showing it to a person.
func (r *Router) Read(ctx context.Context, name string) (any, error) {
	f, ok := Forms[name]
	if !ok {
		return nil, errors.New("unknown BE900 form")
	}
	raw, err := r.Request(ctx, f.Path, url.Values{"operation": {f.Operation}})
	if r.observed == nil {
		r.observed = map[string]string{}
	}
	r.observed[name] = "UNKNOWN"
	if err != nil {
		return nil, err
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil, ErrProtocol
	}
	r.observed[name] = "SUPPORTED"
	return value, nil
}

// Observed reports the last read result for a form: SUPPORTED, UNKNOWN, or
// an empty string when the form was not read in this session.
func (r *Router) Observed(name string) string { return r.observed[name] }

// Mask replaces nested secret-looking values with "***". Keys are matched by
// substring, so prefixed Wi-Fi keys and table/list rows are covered too.
func Mask(value any) any {
	switch v := value.(type) {
	case map[string]any:
		result := map[string]any{}
		for k, item := range v {
			secret := false
			for _, part := range []string{"psk", "wpa_key", "wep_key", "password", "secret", "token", "cookie", "private_key"} {
				if containsFold(k, part) {
					secret = true
					break
				}
			}
			if secret {
				result[k] = "***"
			} else {
				result[k] = Mask(item)
			}
		}
		return result
	case []any:
		result := make([]any, len(v))
		for i, item := range v {
			result[i] = Mask(item)
		}
		return result
	default:
		return value
	}
}

func containsFold(s, sub string) bool {
	if len(sub) > len(s) {
		return false
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		match := true
		for j := 0; j < len(sub); j++ {
			c := s[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			d := sub[j]
			if c != d {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// Status is the masked admin/status form (WAN, LAN and access-device groups).
func (r *Router) Status(ctx context.Context) (any, error) {
	value, err := r.Read(ctx, "status")
	return Mask(value), err
}

// WiFi is the masked multi-band Wi-Fi form set.
func (r *Router) WiFi(ctx context.Context) (map[string]any, error) {
	out := map[string]any{}
	for _, name := range []string{"2g", "5g", "5g_2", "6g", "smart_connect", "mlo", "iot_2g", "iot_5g", "guest_2g", "guest_5g", "guest_5g_2", "guest_6g", "eco", "twt", "ofdma", "ofdma_mimo"} {
		value, err := r.Read(ctx, name)
		if err != nil {
			out[name] = map[string]any{"state": "UNKNOWN"}
		} else {
			out[name] = Mask(value)
		}
	}
	return out, nil
}

// Client is one associated or wired device. Signal stays nil when the
// firmware did not report it; a missing value is never turned into zero.
type Client struct {
	MAC    string `json:"mac"`
	IP     string `json:"ip"`
	Name   string `json:"name"`
	Band   string `json:"band"`
	Signal any    `json:"signal"`
	// Network is the router's access group: wired, main, iot, guest, mlo.
	Network string `json:"network,omitempty"`
}

func networkOf(group string) string {
	n := trimPrefix(group, "access_devices_")
	switch {
	case n == "wireless_host" || n == "host":
		return "main"
	case containsFold(n, "iot"):
		return "iot"
	case containsFold(n, "guest"):
		return "guest"
	case containsFold(n, "mlo"):
		return "mlo"
	}
	return n
}

func trimPrefix(s, prefix string) string {
	if len(s) >= len(prefix) && s[:len(prefix)] == prefix {
		return s[len(prefix):]
	}
	return s
}

// Clients joins the status access groups with per-device signal data and
// sorts by normalized MAC. It fails on a malformed client row instead of
// silently dropping a device.
func (r *Router) Clients(ctx context.Context) ([]Client, error) {
	value, err := r.Read(ctx, "status")
	if err != nil {
		return nil, err
	}
	status, ok := value.(map[string]any)
	if !ok {
		return nil, ErrProtocol
	}
	out := []Client{}
	for key, group := range status {
		if !hasPrefix(key, "access_devices_") {
			continue
		}
		rows, ok := group.([]any)
		if !ok {
			return nil, ErrProtocol
		}
		for _, row := range rows {
			r, ok := row.(map[string]any)
			if !ok {
				return nil, ErrProtocol
			}
			text := func(k string) string { s, _ := r[k].(string); return s }
			parsedMAC, err := net.ParseMAC(text("macaddr"))
			if err != nil {
				return nil, ErrProtocol
			}
			mac := parsedMAC.String()
			if mac == "" {
				return nil, ErrProtocol
			}
			band := text("wire_type")
			if band == "" {
				band = text("type")
			}
			if band == "" {
				band = key
			}
			out = append(out, Client{MAC: mac, IP: text("ipaddr"), Name: text("hostname"), Band: band, Signal: r["signal"], Network: networkOf(key)})
		}
	}
	index := map[string]int{}
	for i, c := range out {
		index[c.MAC] = i
	}
	if value, err := r.Read(ctx, "client_signals"); err == nil {
		if rows, ok := value.([]any); ok {
			for _, row := range rows {
				r, ok := row.(map[string]any)
				if !ok {
					continue
				}
				text := func(k string) string { s, _ := r[k].(string); return s }
				parsed, err := net.ParseMAC(text("mac"))
				if err != nil {
					continue
				}
				mac := parsed.String()
				if i, exists := index[mac]; exists {
					out[i].Signal = r["signal"]
					continue
				}
				online, exists := r["onlineTime"]
				if !exists {
					online = r["online_time"]
				}
				if online == nil || online == float64(0) || online == "0" || online == "0.0" {
					continue
				}
				index[mac] = len(out)
				out = append(out, Client{MAC: mac, IP: text("ip"), Name: text("deviceName"), Band: text("deviceTag"), Signal: r["signal"]})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MAC < out[j].MAC })
	return out, nil
}

func hasPrefix(s, prefix string) bool { return len(s) >= len(prefix) && s[:len(prefix)] == prefix }

// Evidence is what an incident report needs: the internet state per uplink
// and the router's own system log (WAN renewals, reboots, Wi-Fi events).
// It is read-only and outside Forms, so snapshots ignore it. The result is
// masked and each half reports its own state; an unavailable uplink does not
// hide the log.
func (r *Router) Evidence(ctx context.Context, maxLog int) (map[string]any, error) {
	out := map[string]any{}
	if raw, err := r.Request(ctx, "admin/status?form=internet", url.Values{"operation": {"load"}}); err == nil {
		var v any
		if json.Unmarshal(raw, &v) == nil {
			out["internet"] = Mask(v)
		}
	} else {
		out["internet"] = map[string]any{"state": "UNKNOWN", "error": err.Error()}
	}
	raw, err := r.Request(ctx, "admin/syslog?form=log", url.Values{"operation": {"load"}})
	if err != nil {
		out["syslog"] = map[string]any{"state": "UNKNOWN", "error": err.Error()}
		return out, nil
	}
	var entries []any
	if json.Unmarshal(raw, &entries) != nil {
		out["syslog"] = map[string]any{"state": "UNKNOWN", "error": "unexpected syslog shape"}
		return out, nil
	}
	total := len(entries)
	if maxLog > 0 && len(entries) > maxLog {
		entries = entries[:maxLog] // newest first, as the router lists it
	}
	out["syslog"] = map[string]any{"state": "OK", "total": total, "entries": Mask(entries)}
	return out, nil
}

// lookupHost resolves a hostname to IP addresses. Tests replace it.
var lookupHost = func(ctx context.Context, host string) ([]net.IP, error) {
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, net.IP(a.AsSlice()))
	}
	return out, nil
}

// privateOnly reports whether a non-empty address list contains only private
// or loopback addresses. Unspecified answers (""/::) are ignored: some router
// firmwares emit them and they are never valid dial targets.
func privateOnly(ips []net.IP) bool {
	seen := false
	for _, ip := range ips {
		if ip.IsUnspecified() {
			continue
		}
		seen = true
		if !ip.IsPrivate() && !ip.IsLoopback() {
			return false
		}
	}
	return seen
}

// VerifyOrigin reports whether a URL is an acceptable BE900 origin: http(s),
// no path, query or user info, and a host that is either a private/loopback
// IP or a hostname whose current DNS answer is exclusively private/loopback.
// New pins the dial to freshly validated private addresses, so the hostname
// form keeps the same SSRF boundary as the IP form. Hostname origins exist
// because some router certificates carry only a DNS SAN (tplinkwifi.net).
func VerifyOrigin(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return fmt.Errorf("invalid BE900 origin")
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if !ip.IsPrivate() && !ip.IsLoopback() {
			return fmt.Errorf("BE900 requires a private IP origin")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := lookupHost(ctx, host)
	if err != nil {
		return fmt.Errorf("BE900 origin hostname does not resolve: %w", err)
	}
	if !privateOnly(ips) {
		return fmt.Errorf("BE900 origin hostname must resolve only to private or loopback addresses")
	}
	return nil
}
