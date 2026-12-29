// Package be900test is a test double for the Archer BE900 SG protocol. It
// performs the real key exchange, signature and encryption checks and serves
// synthetic data only, so tests can exercise login, reads, backups, restores
// and DHCP tables without a router.
//
//	server := be900test.New(t)
//	client, _ := be900.New(be900.Credentials{Host: server.URL, Password: be900test.Password})
package be900test

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	be900 "github.com/dmitriy1ebedev/be900-go"
)

// Password is the fixture login password; Secret is a value the synthetic
// forms report so tests can prove it never leaks unmasked.
const (
	Password = "fixture-secret"
	Secret   = "fixture-secret"
)

// Server is one fake BE900. Fields are read and written by tests; the
// handler is single-threaded like the real admin session.
type Server struct {
	URL      string
	Channel  string
	Tables   map[string][]any
	Recorded map[string]any
	// RequireBackupCheck makes the first native backup fail until the
	// configuration preflight ran, as the firmware does after a restart.
	RequireBackupCheck bool
	BackupChecked      bool
	Logins, Logouts    int
	Writes             int
	LoseClients        bool
	TableLoseClients   bool
	RejoinAfter        int
	FailTableOnce      bool
	Private            *rsa.PrivateKey
	Key, IV            []byte

	server *httptest.Server
	t      testing.TB
}

// New starts a fake router and registers cleanup with t.
func New(t testing.TB) *Server {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{t: t, Private: key, Channel: "6", RequireBackupCheck: true}
	s.server = httptest.NewServer(http.HandlerFunc(s.handle))
	s.URL = s.server.URL
	t.Cleanup(s.server.Close)
	return s
}

// Close stops the server early; New also registers it with t.Cleanup.
func (s *Server) Close() { s.server.Close() }

func (s *Server) errorf(format string, args ...any) {
	s.t.Helper()
	s.t.Errorf(format, args...)
}

func (s *Server) reply(w http.ResponseWriter, form string, data any) {
	plain, _ := json.Marshal(map[string]any{"success": true, "data": data})
	if len(s.Key) > 0 && form != "keys" && form != "auth" {
		encrypted, _ := be900.EncryptCBC(plain, s.Key, s.IV)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": encrypted})
		return
	}
	_, _ = w.Write(plain)
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	form := r.URL.Query().Get("form")
	if form == "keys" {
		s.reply(w, form, map[string]any{"password": []string{fmt.Sprintf("%x", s.Private.N), fmt.Sprintf("%x", s.Private.E)}})
		return
	}
	if form == "auth" {
		s.reply(w, form, map[string]any{"key": []string{fmt.Sprintf("%x", s.Private.N), fmt.Sprintf("%x", s.Private.E)}, "seq": 123})
		return
	}
	raw, _ := io.ReadAll(r.Body)
	if form == "login" {
		s.handleLogin(w, raw)
		return
	}
	if !strings.Contains(r.URL.Path, ";stok=fixture-stok/") {
		s.errorf("missing session token")
		w.WriteHeader(403)
		return
	}
	if _, err := r.Cookie("sysauth"); err != nil {
		s.errorf("missing cookie")
		w.WriteHeader(403)
		return
	}
	if form == "config_multipart" {
		s.handleConfigUpload(w, r, raw)
		return
	}
	encoded, _ := url.ParseQuery(string(raw))
	data := encoded.Get("data")
	hash := sha256.Sum256([]byte(data))
	signed := fmt.Sprintf("h=%x&s=%d", hash, 123+len(data))
	signature := ""
	for len(signed) > 0 {
		n := 53
		if len(signed) < n {
			n = len(signed)
		}
		mac := hmac.New(sha256.New, []byte("k="+string(s.Key)+"&i="+string(s.IV)))
		mac.Write([]byte(signed[:n]))
		signature += hex.EncodeToString(mac.Sum(nil))
		signed = signed[n:]
	}
	if signature != encoded.Get("sign") {
		s.errorf("request HMAC mismatch")
		w.WriteHeader(400)
		return
	}
	plain, e := be900.DecryptCBC(data, s.Key, s.IV)
	if e != nil {
		s.errorf("decrypt: %v", e)
		return
	}
	values, _ := url.ParseQuery(string(plain))
	if r.URL.Query().Get("operation") != "" {
		s.errorf("duplicate operation query")
	}
	if form == "config" && strings.HasSuffix(r.URL.Path, "/admin/firmware") && values.Get("operation") == "check" {
		s.BackupChecked = true
		s.reply(w, form, map[string]any{})
		return
	}
	if form == "logout" {
		s.Logouts++
		s.reply(w, form, map[string]any{})
		return
	}
	if s.handleTables(w, form, values) {
		return
	}
	if values.Get("operation") == "write" {
		s.Writes++
		if channel := values.Get("channel"); channel != "" {
			s.Channel = channel
		}
		s.reply(w, form, map[string]any{})
		return
	}
	if s.handleRecorded(w, form) {
		return
	}
	if form == "game_accelerator" {
		s.reply(w, form, []any{
			map[string]any{"mac": "AA-BB-CC-DD-EE-01", "signal": -48},
			map[string]any{"mac": "aa:bb:cc:dd:ee:ff", "onlineTime": 0, "deviceTag": "6g"},
		})
		return
	}
	if form == "all" {
		clients := []any{map[string]any{"macaddr": "aa:bb:cc:dd:ee:01", "ipaddr": "192.0.2.22", "hostname": "fixture-device", "wire_type": "5g", "signal": -48}}
		if s.LoseClients && s.Channel == "11" || s.TableLoseClients && len(s.Tables["reservation"]) > 0 {
			clients = []any{}
		}
		if s.RejoinAfter > 0 && s.Writes > 0 {
			s.RejoinAfter--
			clients = []any{}
		}
		s.reply(w, form, map[string]any{"access_devices_wireless_host": clients, "lan_ipv4_ipaddr": "192.0.2.1", "nested": []any{map[string]any{"wpa_key": Secret}}})
		return
	}
	if form == "wireless_2g" {
		s.reply(w, form, map[string]any{"channel": s.Channel, "ssid": "fixture", "psk_key": Secret})
		return
	}
	if form == "reservation" || form == "isolated_list" {
		s.reply(w, form, []any{})
		return
	}
	if form == "log" {
		s.reply(w, form, []any{map[string]any{"time": "2026-01-01 00:00:00", "type": "DHCP", "level": "info", "content": "fixture event"}})
		return
	}
	s.reply(w, form, map[string]any{"enable": "on", "password": Secret})
}

func (s *Server) handleLogin(w http.ResponseWriter, raw []byte) {
	s.Logins++
	key := s.Private
	values, _ := url.ParseQuery(string(raw))
	signature, _ := hex.DecodeString(values.Get("sign"))
	size := key.Size()
	signed := ""
	for len(signature) >= size {
		part, e := rsa.DecryptOAEP(sha1.New(), rand.Reader, key, signature[:size], nil)
		if e != nil {
			s.errorf("OAEP signature decryption")
			w.WriteHeader(400)
			return
		}
		signed += string(part)
		signature = signature[size:]
	}
	session, _ := url.ParseQuery(signed)
	s.Key = []byte(session.Get("k"))
	s.IV = []byte(session.Get("i"))
	data := values.Get("data")
	expectedHash := sha256.Sum256([]byte("admin" + Password))
	hashOK := session.Get("h") == hex.EncodeToString(expectedHash[:])
	if session.Get("s") != fmt.Sprint(123+len(data)) {
		s.errorf("login sequence")
		return
	}
	plain, e := be900.DecryptCBC(data, s.Key, s.IV)
	if e != nil {
		s.errorf("login decrypt: %v", e)
		return
	}
	fields, _ := url.ParseQuery(string(plain))
	password, _ := hex.DecodeString(fields.Get("password"))
	plain, e = rsa.DecryptPKCS1v15(rand.Reader, key, password)
	if e != nil || string(plain) != Password {
		w.WriteHeader(403)
		return
	}
	if !hashOK {
		s.errorf("login hash")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "sysauth", Value: "fixture-cookie", Path: "/"})
	s.reply(w, "login", map[string]any{"stok": "fixture-stok"})
}

func (s *Server) handleConfigUpload(w http.ResponseWriter, r *http.Request, raw []byte) {
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err := r.ParseMultipartForm(1024); err != nil {
		s.errorf("multipart: %v", err)
		return
	}
	defer r.MultipartForm.RemoveAll()
	operation := r.FormValue("operation")
	if operation == "backup" {
		if s.RequireBackupCheck && !s.BackupChecked {
			_, _ = w.Write([]byte(`{"success":false}`))
			return
		}
		s.BackupChecked = false
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(append([]byte("BE900TEST-CONFIG:"+s.Channel+":"), bytes.Repeat([]byte{0x42}, 64)...))
		return
	}
	s.Writes++
	file, _, e := r.FormFile("file")
	if e != nil {
		s.errorf("restore file: %v", e)
		return
	}
	saved, _ := io.ReadAll(file)
	file.Close()
	fields := strings.SplitN(string(saved), ":", 3)
	if len(fields) != 3 || fields[0] != "BE900TEST-CONFIG" {
		s.errorf("bad native backup")
		return
	}
	s.Channel = fields[1]
	// File-transfer endpoints bypass the encrypted request envelope.
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{}})
}

func (s *Server) handleTables(w http.ResponseWriter, form string, values url.Values) bool {
	if s.Tables == nil || (form != "reservation" && form != "isolated_list") {
		return false
	}
	rows := s.Tables[form]
	if rows == nil {
		rows = []any{}
	}
	op := values.Get("operation")
	if op == "load" {
		s.reply(w, form, rows)
		return true
	}
	s.Writes++
	switch op {
	case "insert":
		var row map[string]any
		if json.Unmarshal([]byte(values.Get("new")), &row) != nil {
			s.errorf("bad table new")
			return true
		}
		row["key"] = fmt.Sprint("key-", s.Writes)
		rows = append(rows, row)
	case "write":
		if values.Get("totalNum") != "1" {
			s.errorf("bad IoT totalNum")
			return true
		}
		rows = append(rows, map[string]any{"mac": values.Get("mac")})
	case "remove":
		next := []any{}
		for i, r := range rows {
			row := r.(map[string]any)
			if form == "reservation" {
				// The web UI sends key plus index; accept either so tests can
				// exercise both targeting styles.
				if values.Get("key") != "" && fmt.Sprint(row["key"]) == values.Get("key") {
					continue
				}
				if idx, err := strconv.Atoi(values.Get("index")); err == nil && idx == i {
					continue
				}
			}
			if form == "isolated_list" && fmt.Sprint(row["mac"]) == values.Get("mac") {
				continue
			}
			next = append(next, row)
		}
		rows = next
	default:
		s.errorf("unexpected table operation %q", op)
		return true
	}
	s.Tables[form] = rows
	if s.FailTableOnce {
		s.FailTableOnce = false
		w.WriteHeader(503)
		return true
	}
	s.reply(w, form, map[string]any{})
	return true
}

func (s *Server) handleRecorded(w http.ResponseWriter, form string) bool {
	if s.Recorded == nil {
		return false
	}
	for name, description := range be900.Forms {
		u, _ := url.Parse(description.Path)
		if u.Query().Get("form") == form {
			if value, ok := s.Recorded[name]; ok {
				s.reply(w, form, value)
				return true
			}
		}
	}
	return false
}
