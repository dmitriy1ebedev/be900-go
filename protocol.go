// Package be900 speaks the TP-Link Archer BE900 (SG firmware) LuCI protocol:
// key discovery, encrypted login, request signing, response decoding and
// typed read helpers for status, clients, Wi-Fi forms and the system log.
//
// The protocol was verified only against Archer BE900 v2 running
// 1.3.2 Build 20261119 (see COMPATIBILITY.md). Other models and firmware
// versions are not declared compatible.
//
// Reads are always available. Writes are refused until the owner of the
// process arms the session with EnableWrites; a caller that owns a router
// must serialize sessions itself (see Guard) because a second login evicts
// the web UI and an automated client.
package be900

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" // BE900 SG requires OAEP-SHA1 on the wire.
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

const maxResponse = 8 << 20

// ErrProtocol marks a router answer that did not match the expected schema.
// The response body is withheld; it may contain secrets.
var ErrProtocol = errors.New("BE900 protocol/schema error (response withheld)")

// Credentials is one router login. Password is never serialized by this
// package; a caller that stores it must do so in a private, mode-0600 file.
type Credentials struct {
	Host     string `json:"host"`
	Username string `json:"username"`
	Password string `json:"-"`
}

// Guard serializes router sessions in the caller's environment (for example
// a flock shared with another adapter). Lock is called once before login and
// Unlock once at logout or when login failed. A nil Guard allows concurrent
// sessions; production callers should always provide one.
type Guard interface {
	Lock() error
	Unlock()
}

// Router is one BE900 session. It is not safe for concurrent use.
type Router struct {
	observed                 map[string]string
	host, username, password string
	http                     *http.Client
	guard                    Guard
	stok                     string
	key, iv                  []byte
	authKey                  *rsa.PublicKey
	seq                      int64
	// Off by default; only a caller that confirmed a plan turns it on.
	writes bool
	// Settle is how long typed Wi-Fi verification should wait for readback;
	// the protocol package does not verify, it only exposes the knob to
	// adapters that do.
	Settle, SettleStep time.Duration
}

// Option customizes New.
type Option func(*Router)

// WithGuard sets the session guard used by Login and Logout.
func WithGuard(g Guard) Option { return func(r *Router) { r.guard = g } }

// New validates the origin and builds a session. It does not log in.
func New(c Credentials, opts ...Option) (*Router, error) {
	if err := VerifyOrigin(c.Host); err != nil {
		return nil, err
	}
	if c.Password == "" {
		return nil, errors.New("router credential unavailable")
	}
	if c.Username == "" {
		c.Username = "admin"
	}
	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{Proxy: nil}
	if u, err := url.Parse(strings.TrimRight(c.Host, "/")); err == nil && net.ParseIP(u.Hostname()) == nil {
		// Hostname origin: pin every dial to freshly validated private
		// addresses so DNS cannot redirect the session mid-flight.
		transport.DialContext = pinnedPrivateDial
	}
	r := &Router{host: strings.TrimRight(c.Host, "/"), username: c.Username, password: c.Password,
		Settle: 2 * time.Minute, SettleStep: 5 * time.Second,
		http: &http.Client{Jar: jar, Transport: transport, Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("router redirect refused") }}}
	for _, opt := range opts {
		opt(r)
	}
	return r, nil
}

// Host is the normalized origin, without a trailing slash.
func (r *Router) Host() string { return r.host }

// errNonPrivateDial marks a dial refused because the origin hostname no
// longer resolves only to private or loopback addresses.
var errNonPrivateDial = errors.New("BE900 dial refused: origin does not resolve to private addresses")

// pinnedPrivateDial resolves host at dial time and connects only to private
// or loopback addresses, so a DNS answer that changed after VerifyOrigin
// cannot redirect the session to a public host.
func pinnedPrivateDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := lookupHost(ctx, host)
	if err != nil {
		return nil, err
	}
	if !privateOnly(ips) {
		return nil, errNonPrivateDial
	}
	d := net.Dialer{}
	var lastErr error
	for _, ip := range ips {
		if ip.IsUnspecified() {
			continue
		}
		conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errNonPrivateDial
	}
	return nil, lastErr
}

func (r *Router) post(ctx context.Context, endpoint, body, contentType string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", r.host+"/cgi-bin/luci/;stok="+r.stok+"/"+endpoint, strings.NewReader(body))
	if err != nil {
		return nil, ErrProtocol
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Referer", r.host+"/webpages/index.html")
	req.Header.Set("Origin", r.host)
	resp, err := r.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("BE900 request failed (no automatic retry): %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("BE900 HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(raw) > maxResponse {
		return nil, ErrProtocol
	}
	return raw, nil
}

func decodeEnvelope(raw []byte) (json.RawMessage, error) {
	var env struct {
		Success bool
		Data    json.RawMessage
	}
	if json.Unmarshal(raw, &env) != nil || !env.Success {
		return nil, ErrProtocol
	}
	if len(env.Data) == 0 {
		return json.RawMessage("{}"), nil
	}
	return env.Data, nil
}

func publicKey(pair []string) (*rsa.PublicKey, error) {
	if len(pair) != 2 {
		return nil, ErrProtocol
	}
	n, ok := new(big.Int).SetString(pair[0], 16)
	if !ok || n.BitLen() < 1024 || n.BitLen() > 4096 {
		return nil, ErrProtocol
	}
	e, ok := new(big.Int).SetString(pair[1], 16)
	if !ok || !e.IsInt64() || e.Int64() < 3 || e.BitLen() > 31 || e.Bit(0) == 0 {
		return nil, ErrProtocol
	}
	return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
}

// Login performs the SG key exchange, encrypts the password and starts one
// admin session. A failed login is never retried: a retry would evict the
// owner's browser session for nothing.
func (r *Router) Login(ctx context.Context) error {
	if r.guard != nil {
		if err := r.guard.Lock(); err != nil {
			return err
		}
		defer func() {
			if r.stok == "" {
				r.guard.Unlock()
			}
		}()
	}
	raw, err := r.post(ctx, "login?form=keys&operation=read", "", "application/x-www-form-urlencoded")
	if err != nil {
		return err
	}
	data, err := decodeEnvelope(raw)
	if err != nil {
		return err
	}
	var keys struct{ Password []string }
	if json.Unmarshal(data, &keys) != nil {
		return ErrProtocol
	}
	passwordKey, err := publicKey(keys.Password)
	if err != nil {
		return err
	}
	encryptedPassword, err := rsa.EncryptPKCS1v15(rand.Reader, passwordKey, []byte(r.password))
	if err != nil {
		return ErrProtocol
	}
	raw, err = r.post(ctx, "login?form=auth&operation=read", "", "application/x-www-form-urlencoded")
	if err != nil {
		return err
	}
	data, err = decodeEnvelope(raw)
	if err != nil {
		return err
	}
	var auth struct {
		Key []string
		Seq json.Number
	}
	if json.Unmarshal(data, &auth) != nil {
		return ErrProtocol
	}
	r.authKey, err = publicKey(auth.Key)
	if err != nil {
		return err
	}
	r.seq, err = auth.Seq.Int64()
	if err != nil || r.seq < 0 {
		return ErrProtocol
	}
	for _, target := range []*[]byte{&r.key, &r.iv} {
		*target = make([]byte, 16)
		for i := range *target {
			digit, err := rand.Int(rand.Reader, big.NewInt(10))
			if err != nil {
				return err
			}
			(*target)[i] = byte('0' + digit.Int64())
		}
	}
	body, err := r.wrap("operation=login&password="+hex.EncodeToString(encryptedPassword)+"&confirm=true", true)
	if err != nil {
		return err
	}
	raw, err = r.post(ctx, "login?form=login", body, "application/x-www-form-urlencoded")
	if err != nil {
		return err
	}
	raw, err = r.unwrap(raw)
	if err != nil {
		return err
	}
	data, err = decodeEnvelope(raw)
	if err != nil {
		return err
	}
	var login struct{ Stok string }
	if json.Unmarshal(data, &login) != nil || login.Stok == "" || strings.ContainsAny(login.Stok, "/;?&#") {
		return ErrProtocol
	}
	r.stok = login.Stok
	return nil
}

func (r *Router) wrap(plain string, login bool) (string, error) {
	data, err := EncryptCBC([]byte(plain), r.key, r.iv)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(data))
	if login {
		hash = sha256.Sum256([]byte(r.username + r.password))
	}
	sign := fmt.Sprintf("h=%x&s=%d", hash, r.seq+int64(len(data)))
	aesString := "k=" + string(r.key) + "&i=" + string(r.iv)
	if login {
		sign = aesString + "&" + sign
	}
	signature := ""
	for len(sign) > 0 {
		n := 53
		if len(sign) < n {
			n = len(sign)
		}
		if login {
			encrypted, err := rsa.EncryptOAEP(sha1.New(), rand.Reader, r.authKey, []byte(sign[:n]), nil)
			if err != nil {
				return "", ErrProtocol
			}
			signature += hex.EncodeToString(encrypted)
		} else {
			mac := hmac.New(sha256.New, []byte(aesString))
			mac.Write([]byte(sign[:n]))
			signature += hex.EncodeToString(mac.Sum(nil))
		}
		sign = sign[n:]
	}
	// SG firmware (BE900 fw after 18.11) rejects the login with HTTP 403
	// unless the body is exactly "sign=…&data=…" in this order with data
	// escaped like Python's quote() (tplinkrouterc6u); url.Values sorts
	// keys and escapes '/', which the router refuses.
	return "sign=" + signature + "&data=" + Quote(data), nil
}

// Quote escapes like Python urllib.parse.quote: unreserved characters and
// '/' stay literal.
func Quote(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("_.-~/", c) >= 0 {
			out.WriteByte(c)
		} else {
			fmt.Fprintf(&out, "%%%02X", c)
		}
	}
	return out.String()
}

func (r *Router) unwrap(raw []byte) ([]byte, error) {
	var env struct{ Data string }
	if json.Unmarshal(raw, &env) != nil {
		return nil, ErrProtocol
	}
	return DecryptCBC(env.Data, r.key, r.iv)
}

// Request posts one form operation and returns the decoded "data" payload.
// Non-read operations are refused until EnableWrites was called; read/load
// operations stay available so a read-only adapter can enumerate forms.
func (r *Router) Request(ctx context.Context, form string, values url.Values) (json.RawMessage, error) {
	if r.stok == "" {
		return nil, errors.New("BE900 not authenticated")
	}
	op := values.Get("operation")
	backupCheck := form == firmwareConfigForm && op == "check" && len(values) == 1 && len(values["operation"]) == 1
	if op != "read" && op != "load" && op != "loadDevice" && !backupCheck && !r.writes {
		return nil, errors.New("BE900 production writes disabled")
	}
	// Form URL carries only 'form'; operation and settings stay in the
	// encrypted body. Duplicating query/body keys is rejected by SG firmware.
	body, err := r.wrap(values.Encode(), false)
	if err != nil {
		return nil, err
	}
	raw, err := r.post(ctx, form, body, "application/x-www-form-urlencoded")
	if err != nil {
		return nil, err
	}
	raw, err = r.unwrap(raw)
	if err != nil {
		return nil, err
	}
	return decodeEnvelope(raw)
}

// EnableWrites arms form writes for this session. Only a caller that showed
// the owner a plan and got a confirmation should call it.
func (r *Router) EnableWrites() { r.writes = true }

// WritesEnabled reports whether form writes are armed.
func (r *Router) WritesEnabled() bool { return r.writes }

// Logout closes the session, clears the password and releases the guard.
func (r *Router) Logout(ctx context.Context) error {
	if r.guard != nil {
		defer r.guard.Unlock()
	}
	if r.stok == "" {
		return nil
	}
	body, err := r.wrap("operation=write", false)
	if err == nil {
		_, err = r.post(ctx, "admin/system?form=logout", body, "application/x-www-form-urlencoded")
	}
	r.stok = ""
	r.password = ""
	r.key = nil
	r.iv = nil
	r.http.CloseIdleConnections()
	return err
}

// EncryptCBC is the AES-CBC/base64 body encoding used by SG firmware.
func EncryptCBC(plain, key, iv []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil || len(iv) != aes.BlockSize {
		return "", ErrProtocol
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	plain = append(append([]byte{}, plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(plain, plain)
	return base64.StdEncoding.EncodeToString(plain), nil
}

// DecryptCBC reverses EncryptCBC and validates PKCS#7 padding.
func DecryptCBC(data string, key, iv []byte) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(raw) == 0 || len(raw)%aes.BlockSize != 0 || len(iv) != aes.BlockSize {
		return nil, ErrProtocol
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrProtocol
	}
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(raw, raw)
	n := int(raw[len(raw)-1])
	if n < 1 || n > aes.BlockSize || n > len(raw) || !bytes.Equal(raw[len(raw)-n:], bytes.Repeat([]byte{byte(n)}, n)) {
		return nil, ErrProtocol
	}
	return raw[:len(raw)-n], nil
}
