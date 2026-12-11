package be900_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	be900 "github.com/dmitriy1ebedev/be900-go"
	"github.com/dmitriy1ebedev/be900-go/be900test"
)

type guard struct {
	mu     sync.Mutex
	locked bool
}

func (g *guard) Lock() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.locked {
		return errBusy
	}
	g.locked = true
	return nil
}
func (g *guard) Unlock() {
	g.mu.Lock()
	g.locked = false
	g.mu.Unlock()
}
func (g *guard) held() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.locked
}

var errBusy = &guardError{}

type guardError struct{}

func (*guardError) Error() string { return "guard busy" }

func TestGuardSerializesAndReleases(t *testing.T) {
	s := be900test.New(t)
	g := &guard{}
	r, err := be900.New(be900.Credentials{Host: s.URL, Password: be900test.Password}, be900.WithGuard(g))
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !g.held() {
		t.Fatal("login did not hold the guard")
	}
	second, _ := be900.New(be900.Credentials{Host: s.URL, Password: be900test.Password}, be900.WithGuard(g))
	if err = second.Login(context.Background()); err == nil {
		t.Fatal("parallel login allowed")
	}
	if s.Logins != 1 {
		t.Fatal("parallel login reached the router")
	}
	if err = r.Logout(context.Background()); err != nil {
		t.Fatal(err)
	}
	if g.held() {
		t.Fatal("logout did not release the guard")
	}
}

func TestFailedLoginReleasesGuardAndDoesNotRetry(t *testing.T) {
	s := be900test.New(t)
	g := &guard{}
	r, err := be900.New(be900.Credentials{Host: s.URL, Password: "wrong-password"}, be900.WithGuard(g))
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Login(context.Background()); err == nil {
		t.Fatal("wrong password accepted")
	}
	if !strings.Contains(err.Error(), "403") {
		t.Fatalf("unexpected error: %v", err)
	}
	if s.Logins != 1 {
		t.Fatalf("login retried: %d", s.Logins)
	}
	if g.held() {
		t.Fatal("failed login kept the guard")
	}
}

func TestBackupAndRestoreProtocol(t *testing.T) {
	s := be900test.New(t)
	r := login(t, s)
	ctx := context.Background()

	backup, err := r.Backup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(backup), "BE900TEST-CONFIG:6:") {
		t.Fatalf("unexpected native backup: %.20q", backup)
	}
	if s.Writes != 0 {
		t.Fatal("backup counted as a write")
	}
	if err = r.Restore(ctx, backup); err == nil || !strings.Contains(err.Error(), "production restore disabled") {
		t.Fatalf("restore before arming: %v", err)
	}
	s.Channel = "11"
	r.EnableWrites()
	if err = r.Restore(ctx, backup); err != nil {
		t.Fatal(err)
	}
	if s.Writes != 1 || s.Channel != "6" {
		t.Fatalf("restore writes=%d channel=%q", s.Writes, s.Channel)
	}
}
