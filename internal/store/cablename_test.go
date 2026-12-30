package store

import (
	"context"
	"testing"

	"github.com/Bestbow35/rackward/internal/config"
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

func TestApplyCableSeedsByOneEnd(t *testing.T) {
	// Seed matching is covered with a live demo-like state in the API test;
	// here a seed with no inventory is a no-op.
	s := open(t)
	if err := s.ApplyCableSeeds(context.Background(), []config.Cable{{Device: "sw-core-01", Port: "Port 3", Name: "Workroom 1"}}); err != nil {
		t.Fatal(err)
	}
}
