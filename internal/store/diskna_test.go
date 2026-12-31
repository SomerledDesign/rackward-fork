package store

import (
	"context"
	"testing"
	"time"

	"github.com/Bestbow35/rackward/internal/diff"
	"github.com/Bestbow35/rackward/internal/model"
)

func TestGuestDiskNotApplicablePersists(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	dev := func(id, parent string, kind model.GuestKind, status model.Status) diff.Device {
		return diff.Device{Device: model.Device{ID: id, Kind: model.KindOther, Name: id, ParentID: parent, GuestKind: kind, Status: status,
			Source: "proxmox"}, Present: true, FirstSeen: now, LastSeen: now}
	}
	fs := diff.HealthItem{Health: model.Health{DeviceID: "vm", Kind: model.HealthFilesystem, Name: "disks", Source: "proxmox",
		Status: model.HealthUnknown, Reasons: []string{"can't tell how full: the QEMU guest agent is off"}}, Since: now, ReadAt: now}
	host := diff.HealthItem{Health: model.Health{DeviceID: "pve", Kind: model.HealthDisk, Name: "sda", Source: "proxmox",
		Status: model.HealthOK}, Since: now, ReadAt: now}
	if _, err := s.SaveCycle(ctx, &diff.State{
		Devices: []diff.Device{dev("pve", "", "", model.StatusUp), dev("vm", "pve", model.GuestVM, model.StatusUp)},
		Health:  []diff.HealthItem{fs, host},
	}, nil, nil); err != nil {
		t.Fatal(err)
	}

	st, err := s.LoadState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.DiskNA["vm"] {
		t.Fatal("default is on")
	}

	if err := s.SetDiskNA(ctx, []string{"vm"}, true); err != nil {
		t.Fatal(err)
	}
	st, err = s.LoadState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !st.DiskNA["vm"] {
		t.Error("the setting was not stored")
	}
	for _, h := range st.Health {
		if h.DeviceID == "vm" && h.Kind == model.HealthFilesystem {
			t.Errorf("filesystem item still stored: %+v", h)
		}
	}
	if len(st.Health) != 1 || st.Health[0].DeviceID != "pve" {
		t.Errorf("other health: %+v", st.Health)
	}

	// A later cycle that still has the setting keeps it, and LoadState reads it back.
	st.Health = []diff.HealthItem{host}
	if _, err := s.SaveCycle(ctx, st, nil, nil); err != nil {
		t.Fatal(err)
	}
	st, err = s.LoadState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !st.DiskNA["vm"] {
		t.Error("the setting did not survive a cycle")
	}

	if err := s.SetDiskNA(ctx, []string{"vm"}, false); err != nil {
		t.Fatal(err)
	}
	st, err = s.LoadState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.DiskNA["vm"] {
		t.Error("the setting stayed on")
	}
	if err := s.SetDiskNA(ctx, []string{"no-such-guest"}, true); err == nil {
		t.Error("a guest that doesn't exist was accepted")
	}
}
