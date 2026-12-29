package be900_test

import (
	"context"
	"strings"
	"testing"

	be900 "github.com/dmitriy1ebedev/be900-go"
	"github.com/dmitriy1ebedev/be900-go/be900test"
)

func TestDHCPReservationsList(t *testing.T) {
	s := be900test.New(t)
	s.Tables = map[string][]any{"reservation": {
		map[string]any{"mac": "E8-FE-BE-3A-57-BD", "ip": "192.168.0.179", "hostname": "phone", "enable": "on"},
		map[string]any{"mac": "11-22-33-44-55-66", "ip": "192.168.0.50", "hostname": "tablet", "enable": "off"},
	}}
	r := login(t, s)
	defer r.Logout(context.Background())

	got, err := r.DHCPReservations(context.Background())
	if err != nil {
		t.Fatalf("DHCPReservations: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].MAC != "E8-FE-BE-3A-57-BD" || got[0].IP != "192.168.0.179" || !got[0].Enable {
		t.Errorf("row 0 = %+v", got[0])
	}
	if got[1].Enable {
		t.Errorf("row 1 enable = true, want false")
	}
}

func TestAddDHCPReservationGated(t *testing.T) {
	s := be900test.New(t)
	r := login(t, s)
	defer r.Logout(context.Background())

	err := r.AddDHCPReservation(context.Background(), be900.DHCPReservation{
		MAC: "bc:89:c1:dd:33:ea", IP: "192.168.0.186", Hostname: "server", Enable: true,
	})
	if err == nil || !strings.Contains(err.Error(), "writes disabled") {
		t.Fatalf("unarmed add err = %v, want writes-disabled gate", err)
	}
	if len(s.Tables["reservation"]) != 0 {
		t.Fatal("unarmed add touched the table")
	}
}

func TestAddDHCPReservationWritesNormalized(t *testing.T) {
	s := be900test.New(t)
	s.Tables = map[string][]any{}
	r := login(t, s)
	r.EnableWrites()
	defer r.Logout(context.Background())

	err := r.AddDHCPReservation(context.Background(), be900.DHCPReservation{
		MAC: "bc-89-c1-dd-33-ea", IP: "192.168.0.186", Hostname: "server", Enable: true,
	})
	if err != nil {
		t.Fatalf("armed add: %v", err)
	}
	got, err := r.DHCPReservations(context.Background())
	if err != nil {
		t.Fatalf("readback: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	row := got[0]
	if row.MAC != "BC-89-C1-DD-33-EA" || row.IP != "192.168.0.186" || row.Hostname != "server" || !row.Enable {
		t.Errorf("row = %+v", row)
	}
}

func TestAddDHCPReservationValidation(t *testing.T) {
	s := be900test.New(t)
	s.Tables = map[string][]any{}
	r := login(t, s)
	r.EnableWrites()
	defer r.Logout(context.Background())

	bad := []be900.DHCPReservation{
		{MAC: "bc:89:c1:dd:33", IP: "192.168.0.186", Hostname: "server", Enable: true},
		{MAC: "bc:89:c1:dd:33:ea:gg", IP: "192.168.0.186", Hostname: "server", Enable: true},
		{MAC: "bc:89:c1:dd:33:ea", IP: "8.8.8.8", Hostname: "server", Enable: true},
		{MAC: "bc:89:c1:dd:33:ea", IP: "not-an-ip", Hostname: "server", Enable: true},
		{MAC: "bc:89:c1:dd:33:ea", IP: "192.168.0.186", Hostname: "", Enable: true},
		{MAC: "bc:89:c1:dd:33:ea", IP: "192.168.0.186", Hostname: "se rver", Enable: true},
	}
	for i, rec := range bad {
		if err := r.AddDHCPReservation(context.Background(), rec); err == nil {
			t.Errorf("case %d (%+v): accepted invalid reservation", i, rec)
		}
	}
	if len(s.Tables["reservation"]) != 0 {
		t.Fatal("invalid reservations reached the twin table")
	}
}

func TestRemoveDHCPReservationByIndex(t *testing.T) {
	s := be900test.New(t)
	s.Tables = map[string][]any{"reservation": {
		map[string]any{"mac": "AA-AA-AA-AA-AA-AA", "ip": "192.168.0.10", "hostname": "keep", "enable": "on"},
		map[string]any{"mac": "BB-BB-BB-BB-BB-BB", "ip": "192.168.0.11", "hostname": "drop", "enable": "on"},
	}}
	r := login(t, s)
	r.EnableWrites()
	defer r.Logout(context.Background())

	if err := r.RemoveDHCPReservation(context.Background(), 1); err != nil {
		t.Fatalf("remove: %v", err)
	}
	got, err := r.DHCPReservations(context.Background())
	if err != nil {
		t.Fatalf("readback: %v", err)
	}
	if len(got) != 1 || got[0].Hostname != "keep" {
		t.Fatalf("rows = %+v, want only 'keep'", got)
	}
}
