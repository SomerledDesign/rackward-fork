package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Bestbow35/rackward/internal/model"
)

func TestMapWallJack(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if s.SchemaVersion() != 86 {
		t.Fatalf("schema %d, want 86", s.SchemaVersion())
	}

	for _, bad := range []ManualDevice{
		{Name: "office 1", Kind: model.KindJack, Ports: 9},
		{Name: "office 1", Kind: model.KindJack, Ports: -1},
		{Name: "office 1", Kind: model.KindJack, MgmtIP: "10.0.0.8"},
		{Name: "office 1", Kind: model.KindJack, Gear: "generic"},
	} {
		if _, err := s.AddManualDevice(ctx, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}

	id, err := s.AddManualDevice(ctx, ManualDevice{Name: "office 1", Kind: model.KindJack})
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.LoadState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var jack *struct {
		kind   model.DeviceKind
		status model.Status
		ip     string
		ports  int
	}
	for _, d := range st.Devices {
		if d.ID == id {
			jack = &struct {
				kind   model.DeviceKind
				status model.Status
				ip     string
				ports  int
			}{d.Kind, d.Status, d.MgmtIP, 0}
		}
	}
	if jack == nil || jack.kind != model.KindJack || jack.status != model.StatusUp || jack.ip != "" {
		t.Fatalf("stored jack: %+v", jack)
	}
	for _, i := range st.Interfaces {
		if i.DeviceID == id {
			jack.ports++
		}
	}
	if jack.ports != 1 {
		t.Fatalf("default ports %d, want 1", jack.ports)
	}
	if err := s.UpdateManualDevice(ctx, id, ManualDevice{Name: "office 1", Kind: model.KindJack, Ports: 3}); err != nil {
		t.Fatal(err)
	}
	st, _ = s.LoadState(ctx)
	grown := 0
	for _, i := range st.Interfaces {
		if i.DeviceID == id {
			grown++
		}
	}
	if grown != 3 {
		t.Fatalf("after adding ports: %d, want 3", grown)
	}

	sw, err := s.AddManualDevice(ctx, ManualDevice{Name: "sw-bench-01", Kind: model.KindUnmanaged, Ports: 8})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddManualLink(ctx, ManualLinkEnd{DeviceID: sw, Interface: "Port1"}, ManualLinkEnd{DeviceID: id, Interface: "Port1"}); err != nil {
		t.Fatal(err)
	}
	plate, err := s.AddManualDevice(ctx, ManualDevice{Name: "office plate", Kind: model.KindJack, Ports: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddManualDevice(ctx, ManualDevice{Name: "too many", Kind: model.KindJack, Ports: 8}); err != nil {
		t.Fatal(err)
	}
	for i, port := range []string{"Port2", "Port3", "Port4"} {
		if _, err := s.AddManualLink(ctx, ManualLinkEnd{DeviceID: sw, Interface: port}, ManualLinkEnd{DeviceID: plate, Interface: "Port" + string(rune('1'+i))}); err != nil {
			t.Fatalf("outlet %d: %v", i+1, err)
		}
	}
	ends := [][2]CableEnd{
		{CableEnd{sw, "Port2"}, CableEnd{plate, "Port1"}},
		{CableEnd{sw, "Port3"}, CableEnd{plate, "Port2"}},
		{CableEnd{sw, "Port4"}, CableEnd{plate, "Port3"}},
	}
	for i, e := range ends {
		if err := s.SetCableName(ctx, e[0], e[1], "run "+string(rune('A'+i))); err != nil {
			t.Fatal(err)
		}
	}
	names, err := s.CableNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if CableNameOf(names, ends[0][0], ends[0][1]) != "run A" || CableNameOf(names, ends[1][0], ends[1][1]) != "run B" || CableNameOf(names, ends[2][0], ends[2][1]) != "run C" {
		t.Fatalf("each outlet keeps its own name: %+v", names)
	}

	f, err := s.AddFloor(ctx, "Ground", 10, 8)
	if err != nil {
		t.Fatal(err)
	}
	fid, err := s.AddFloorItem(ctx, FloorItem{FloorID: f, Kind: "jack", Label: "office 1", Ports: 1, X: 1, Y: 1})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := s.FloorJackOf(ctx, id)
	if err != nil || ref == nil || ref.ID != fid || ref.Label != "office 1" || ref.Floor != "Ground" {
		t.Fatalf("link: %+v %v", ref, err)
	}

	other, err := s.AddManualDevice(ctx, ManualDevice{Name: "office 1", Kind: model.KindJack, Ports: 2})
	if err != nil {
		t.Fatal(err)
	}
	if ref, err := s.FloorJackOf(ctx, id); err != nil || ref != nil {
		t.Fatalf("ambiguous map names should unlink: %+v %v", ref, err)
	}
	if err := s.DeleteManualDevice(ctx, other); err != nil {
		t.Fatal(err)
	}
	if ref, err := s.FloorJackOf(ctx, id); err != nil || ref == nil || ref.ID != fid {
		t.Fatalf("unique again: %+v %v", ref, err)
	}

	if err := s.DeleteFloorItem(ctx, fid); err != nil {
		t.Fatal(err)
	}
	if ref, err := s.FloorJackOf(ctx, id); err != nil || ref != nil {
		t.Fatalf("floor jack gone: %+v %v", ref, err)
	}
	st, _ = s.LoadState(ctx)
	found := false
	for _, d := range st.Devices {
		if d.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatal("deleting the floor jack removed the map jack")
	}

	cycle(t, s, dumbLab(), time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC))
	st, _ = s.LoadState(ctx)
	kept := false
	for _, d := range st.Devices {
		if d.ID == id && d.Kind == model.KindJack {
			kept = true
		}
	}
	if !kept {
		t.Fatal("a cycle removed the map jack")
	}
}
