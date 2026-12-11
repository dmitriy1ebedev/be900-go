package be900_test

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"

	be900 "github.com/dmitriy1ebedev/be900-go"
	"github.com/dmitriy1ebedev/be900-go/be900test"
)

func login(t *testing.T, s *be900test.Server, opts ...be900.Option) *be900.Router {
	t.Helper()
	r, err := be900.New(be900.Credentials{Host: s.URL, Password: be900test.Password}, opts...)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Logout(context.Background()) })
	return r
}

func TestReadOnlySession(t *testing.T) {
	s := be900test.New(t)
	r := login(t, s)
	ctx := context.Background()

	status, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wifi, err := r.WiFi(ctx)
	if err != nil {
		t.Fatal(err)
	}
	clients, err := r.Clients(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(clients) != 1 || clients[0].Band != "5g" || clients[0].Signal != float64(-48) || clients[0].Network != "main" {
		t.Fatalf("clients = %+v", clients)
	}
	encoded, _ := json.Marshal([]any{status, wifi})
	if strings.Contains(string(encoded), be900test.Secret) {
		t.Fatal("secret leaked through Status/WiFi")
	}
	if s.Logins != 1 || s.Writes != 0 {
		t.Fatalf("read caused mutation or relogin: logins=%d writes=%d", s.Logins, s.Writes)
	}
	if got := r.Observed("status"); got != "SUPPORTED" {
		t.Fatalf("observed status = %q", got)
	}
	if got := r.Observed("never-read"); got != "" {
		t.Fatalf("unread form observed as %q", got)
	}
}

func TestWriteGate(t *testing.T) {
	s := be900test.New(t)
	r := login(t, s)
	write := url.Values{"operation": {"write"}, "channel": {"11"}}
	if _, err := r.Request(context.Background(), be900.Forms["2g"].Path, write); err == nil || !strings.Contains(err.Error(), "production writes disabled") {
		t.Fatalf("write before arming: %v", err)
	}
	if s.Writes != 0 {
		t.Fatal("unarmed write reached the router")
	}
	r.EnableWrites()
	if !r.WritesEnabled() {
		t.Fatal("writes not armed")
	}
	if _, err := r.Request(context.Background(), be900.Forms["2g"].Path, write); err != nil {
		t.Fatal(err)
	}
	if s.Writes != 1 {
		t.Fatalf("writes = %d", s.Writes)
	}
}

func TestSyntheticFormsDecode(t *testing.T) {
	raw, err := os.ReadFile("testdata/be900-synthetic-forms.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Forms  map[string]any
		Logout bool
	}
	if json.Unmarshal(raw, &fixture) != nil || !fixture.Logout || len(fixture.Forms) == 0 {
		t.Fatal("invalid synthetic fixture")
	}
	s := be900test.New(t)
	s.Recorded = fixture.Forms
	r := login(t, s)
	ctx := context.Background()

	clients, err := r.Clients(ctx)
	if err != nil || len(clients) == 0 {
		t.Fatal("synthetic clients:", err)
	}
	wifi, err := r.WiFi(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mlo, ok := wifi["mlo"].(map[string]any)
	if !ok || mlo["selected_bands"] == nil {
		t.Fatal("synthetic MLO not decoded")
	}
	status, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal([]any{status, wifi, clients})
	if strings.Contains(string(encoded), be900test.Secret) {
		t.Fatal("synthetic fixture secret leaked")
	}
	if s.Writes != 0 || s.Logins != 1 {
		t.Fatal("synthetic reads mutated or retried")
	}
}

func TestEvidenceKeepsLogWhenUplinkFails(t *testing.T) {
	s := be900test.New(t)
	r := login(t, s)
	evidence, err := r.Evidence(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	log, ok := evidence["syslog"].(map[string]any)
	if !ok || log["state"] != "OK" {
		t.Fatalf("syslog = %#v", evidence["syslog"])
	}
	entries, ok := log["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("syslog entries = %#v", log["entries"])
	}
	if _, ok := evidence["internet"]; !ok {
		t.Fatal("internet state missing")
	}
}

func TestQuoteEscapesLikePython(t *testing.T) {
	if got := be900.Quote("ab/C+9=_.-~ "); got != "ab/C%2B9%3D_.-~%20" {
		t.Fatalf("Quote = %q", got)
	}
}

func TestOriginValidation(t *testing.T) {
	for _, host := range []string{"https://example.com", "http://10.0.0.1@evil.invalid", "http://127.0.0.1/path", "ftp://10.0.0.1"} {
		if _, err := be900.New(be900.Credentials{Host: host, Password: "x"}); err == nil {
			t.Fatalf("unsafe origin accepted: %s", host)
		}
	}
	if _, err := be900.New(be900.Credentials{Host: "http://10.0.0.1"}); err == nil {
		t.Fatal("missing password accepted")
	}
}
