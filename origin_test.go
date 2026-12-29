package be900

import (
	"context"
	"errors"
	"net"
	"testing"
)

// stubLookup replaces the host resolver for the duration of a test.
func stubLookup(t *testing.T, ips ...string) {
	t.Helper()
	orig := lookupHost
	lookupHost = func(_ context.Context, _ string) ([]net.IP, error) {
		out := make([]net.IP, 0, len(ips))
		for _, s := range ips {
			ip := net.ParseIP(s)
			if ip == nil {
				return nil, errors.New("stub: bad IP in fixture")
			}
			out = append(out, ip)
		}
		return out, nil
	}
	t.Cleanup(func() { lookupHost = orig })
}

func stubLookupFail(t *testing.T) {
	t.Helper()
	orig := lookupHost
	lookupHost = func(_ context.Context, _ string) ([]net.IP, error) {
		return nil, errors.New("stub: no such host")
	}
	t.Cleanup(func() { lookupHost = orig })
}

func TestVerifyOriginIPLiterals(t *testing.T) {
	if err := VerifyOrigin("https://192.168.0.1"); err != nil {
		t.Errorf("private IP origin refused: %v", err)
	}
	if err := VerifyOrigin("http://127.0.0.1:8080/"); err != nil {
		t.Errorf("loopback IP origin refused: %v", err)
	}
	if err := VerifyOrigin("https://8.8.8.8"); err == nil {
		t.Error("public IP origin accepted")
	}
}

func TestVerifyOriginHostname(t *testing.T) {
	stubLookup(t, "192.168.0.1")
	if err := VerifyOrigin("https://tplinkwifi.net"); err != nil {
		t.Errorf("hostname resolving to private IP refused: %v", err)
	}

	stubLookup(t, "10.0.0.1", "192.168.1.1")
	if err := VerifyOrigin("https://router.lan"); err != nil {
		t.Errorf("hostname resolving to multiple private IPs refused: %v", err)
	}

	stubLookup(t, "192.168.0.1", "8.8.8.8")
	if err := VerifyOrigin("https://rebind.example"); err == nil {
		t.Error("hostname with a mixed public answer accepted")
	}

	stubLookup(t, "93.184.216.34")
	if err := VerifyOrigin("https://example.com"); err == nil {
		t.Error("hostname resolving to a public IP accepted")
	}

	stubLookup(t, "192.168.0.1", "::")
	if err := VerifyOrigin("https://tplinkwifi.net"); err != nil {
		t.Errorf("hostname with an unspecified AAAA answer refused: %v", err)
	}

	stubLookupFail(t)
	if err := VerifyOrigin("https://missing.lan"); err == nil {
		t.Error("unresolvable hostname accepted")
	}
}

func TestPrivateDialRefusesNonPrivate(t *testing.T) {
	stubLookup(t, "8.8.8.8")
	_, err := pinnedPrivateDial(context.Background(), "tcp", "example.com:443")
	if err == nil {
		t.Fatal("dial to a public-resolving hostname succeeded")
	}
}

func TestPrivateDialPinsPrivate(t *testing.T) {
	// 127.0.0.1 port 1 is closed: the dial must fail with a transport error,
	// not with the non-private refusal. This proves pinning was attempted.
	stubLookup(t, "127.0.0.1")
	_, err := pinnedPrivateDial(context.Background(), "tcp", "localhost.test:1")
	if err == nil {
		t.Fatal("dial to closed port unexpectedly succeeded")
	}
	if errors.Is(err, errNonPrivateDial) {
		t.Fatalf("private hostname was refused as non-private: %v", err)
	}
}
