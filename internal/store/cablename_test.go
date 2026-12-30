package store

import (
	"context"
	"database/sql"
	"testing"

	"github.com/Bestbow35/rackward/internal/config"
	"github.com/Bestbow35/rackward/internal/model"
)

func TestCableNameSurvivesAndConfigDoesNotOverwrite(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a, b := CableEnd{"dev_sw1", "Port 3"}, CableEnd{"dev_sw2", "Port 1"}
	if err := s.SetCableName(ctx, a, b, "Workroom 1"); err != nil {
		t.Fatal(err)
	}
	// Either end finds the same cable.
	if err := s.SetCableName(ctx, b, a, "Workroom 1"); err != nil {
		t.Fatal(err)
	}
	names, err := s.CableNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := CableNameOf(names, a, b); got != "Workroom 1" {
		t.Fatalf("name = %q", got)
	}
	if err := s.SeedCableName(ctx, a, b, "from config"); err != nil {
		t.Fatal(err)
	}
	names, _ = s.CableNames(ctx)
	if got := CableNameOf(names, b, a); got != "Workroom 1" {
		t.Fatalf("config overwrote the user's name: %q", got)
	}
	if err := s.SetCableName(ctx, a, b, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SeedCableName(ctx, a, b, "from config"); err != nil {
		t.Fatal(err)
	}
	names, _ = s.CableNames(ctx)
	if got := CableNameOf(names, a, b); got != "" {
		t.Fatalf("cleared name came back: %q", got)
	}
	if err := s.SetCableName(ctx, a, b, string(make([]rune, 41))); err == nil {
		t.Fatal("a long name must be refused")
	}
}

func TestCableNameMovesStayWithThePorts(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	oldA, oldB := CableEnd{"dev_sw1", "Port 3"}, CableEnd{"dev_sw2", "Port 1"}
	newA, newB := CableEnd{"dev_sw1", "Port 4"}, CableEnd{"dev_sw2", "Port 1"}
	if err := s.SetCableName(ctx, oldA, oldB, "Workroom 1"); err != nil {
		t.Fatal(err)
	}
	names, _ := s.CableNames(ctx)
	if CableNameOf(names, newA, newB) != "" {
		t.Fatal("a moved cable must not take the old name")
	}
	if CableNameOf(names, oldA, oldB) != "Workroom 1" {
		t.Fatal("the name stays with the original ports")
	}
}

func TestCableNamesDoNotRaiseTheSchemaVersion(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/p.db"
	s, err := Open(ctx, path, quiet())
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion() != LatestSchema() {
		t.Fatalf("schema %d, want %d", s.SchemaVersion(), LatestSchema())
	}
	if err := s.SetCableName(ctx, CableEnd{"dev_sw1", "Port 3"}, CableEnd{"dev_sw2", "Port 1"}, "Workroom 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// Starting again is harmless and keeps the name.
	s, err = Open(ctx, path, quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if s.SchemaVersion() != LatestSchema() {
		t.Fatalf("schema after restart %d, want %d", s.SchemaVersion(), LatestSchema())
	}
	names, err := s.CableNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if CableNameOf(names, CableEnd{"dev_sw1", "Port 3"}, CableEnd{"dev_sw2", "Port 1"}) != "Workroom 1" {
		t.Fatal("the name was lost on restart")
	}
}

func TestEarlierForkSchemaNumberIsReleased(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/p.db"
	s, err := Open(ctx, path, quiet())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetCableName(ctx, CableEnd{"dev_sw1", "Port 3"}, CableEnd{"dev_sw2", "Port 1"}, "Workroom 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (85, 1)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path, quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if s.SchemaVersion() != LatestSchema() {
		t.Fatalf("schema %d, want %d", s.SchemaVersion(), LatestSchema())
	}
	names, err := s.CableNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if CableNameOf(names, CableEnd{"dev_sw1", "Port 3"}, CableEnd{"dev_sw2", "Port 1"}) != "Workroom 1" {
		t.Fatal("releasing the fork schema number lost the name")
	}
}

func TestCableNamesOnAnySwitchEnds(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	managed, err := s.AddManualDevice(ctx, ManualDevice{Name: "Dumbledore", Kind: model.KindSwitch, Ports: 8})
	if err != nil {
		t.Fatal(err)
	}
	bench, err := s.AddManualDevice(ctx, ManualDevice{Name: "Electronics bench 8-port", Kind: model.KindUnmanaged, Ports: 8})
	if err != nil {
		t.Fatal(err)
	}
	nas, err := s.AddManualDevice(ctx, ManualDevice{Name: "NAS array 5-port", Kind: model.KindUnmanaged, Ports: 5})
	if err != nil {
		t.Fatal(err)
	}
	hiro, err := s.AddManualDevice(ctx, ManualDevice{Name: "Hiro", Kind: model.KindUnmanaged})
	if err != nil {
		t.Fatal(err)
	}
	server, err := s.AddManualDevice(ctx, ManualDevice{Name: "box", Kind: model.KindServer, Ports: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddManualLink(ctx, ManualLinkEnd{managed, "Port3"}, ManualLinkEnd{bench, "Port1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddManualLink(ctx, ManualLinkEnd{bench, "Port3"}, ManualLinkEnd{nas, "Port1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddManualLink(ctx, ManualLinkEnd{managed, "Port5"}, ManualLinkEnd{hiro, ""}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddManualLink(ctx, ManualLinkEnd{managed, "Port6"}, ManualLinkEnd{server, "Port1"}); err != nil {
		t.Fatal(err)
	}

	if err := s.ApplyCableSeeds(ctx, []config.Cable{
		{Device: "Dumbledore", Port: "Port3", Name: "Bench uplink"},
		{Device: "Electronics bench 8-port", Port: "Port3", Name: "NAS uplink"},
		{Device: "Dumbledore", Port: "Port5", Name: "Hiro"},
		{Device: "Dumbledore", Port: "Port6", Name: "not a switch"},
	}); err != nil {
		t.Fatal(err)
	}
	names, err := s.CableNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if CableNameOf(names, CableEnd{managed, "Port3"}, CableEnd{bench, "Port1"}) != "Bench uplink" {
		t.Fatal("managed to unmanaged was not named")
	}
	if CableNameOf(names, CableEnd{bench, "Port3"}, CableEnd{nas, "Port1"}) != "NAS uplink" {
		t.Fatal("unmanaged to unmanaged was not named")
	}
	if CableNameOf(names, CableEnd{managed, "Port5"}, CableEnd{hiro, ""}) != "Hiro" {
		t.Fatal("a cable with no far port was not named")
	}
	if CableNameOf(names, CableEnd{managed, "Port6"}, CableEnd{server, "Port1"}) != "" {
		t.Fatal("a cable to a non-switch was named")
	}

	// A rescan keeps the same ends, including the missing far port.
	st, err := s.LoadState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveCycle(ctx, st, nil, nil); err != nil {
		t.Fatal(err)
	}
	names, err = s.CableNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if CableNameOf(names, CableEnd{managed, "Port5"}, CableEnd{hiro, ""}) != "Hiro" {
		t.Fatal("the name was lost after a rescan")
	}
	if err := s.ApplyCableSeeds(ctx, []config.Cable{{Device: "Hiro", Name: "Hiro"}}); err != nil {
		t.Fatal(err)
	}
	names, _ = s.CableNames(ctx)
	if CableNameOf(names, CableEnd{managed, "Port5"}, CableEnd{hiro, ""}) != "Hiro" {
		t.Fatal("seeding by the end with no port failed")
	}
}

func TestApplyCableSeedsByOneEnd(t *testing.T) {
	// Seed matching is covered with a live demo-like state in the API test;
	// here a seed with no inventory is a no-op.
	s := open(t)
	if err := s.ApplyCableSeeds(context.Background(), []config.Cable{{Device: "sw-core-01", Port: "Port 3", Name: "Workroom 1"}}); err != nil {
		t.Fatal(err)
	}
}
