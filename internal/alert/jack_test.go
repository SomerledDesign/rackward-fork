package alert

import (
	"testing"
	"time"

	"github.com/Bestbow35/rackward/internal/diff"
	"github.com/Bestbow35/rackward/internal/model"
)

func TestWallJackNeverRaisesReachability(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	dev := func(id string, kind model.DeviceKind) diff.Device {
		return diff.Device{Device: model.Device{ID: id, Kind: kind, Name: id, Status: model.StatusUp, Source: "manual"},
			Present: true, FirstSeen: now, LastSeen: now}
	}
	st := &diff.State{
		Devices: []diff.Device{dev("gw-01", model.KindRouter), dev("sw-core-01", model.KindSwitch), dev("office-1", model.KindJack)},
		Interfaces: []model.Interface{
			{DeviceID: "gw-01", Name: "Port 1", OperUp: true},
			{DeviceID: "sw-core-01", Name: "Port1", OperUp: true},
			{DeviceID: "sw-core-01", Name: "Port8", OperUp: false},
			{DeviceID: "office-1", Name: "Port1", Kind: model.IfRJ45},
		},
	}
	link := func(a, ai, b, bi string) diff.Link {
		ea, eb := model.Endpoint{DeviceID: a, Interface: ai}, model.Endpoint{DeviceID: b, Interface: bi}
		return diff.Link{Link: model.Link{A: ea, B: eb, Source: model.LinkManual}, ID: diff.LinkID(ea, eb),
			Status: diff.LinkUp, FirstSeen: now, LastSeen: now}
	}
	st.Links = []diff.Link{
		link("gw-01", "Port 1", "sw-core-01", "Port1"),
		link("sw-core-01", "Port8", "office-1", "Port1"),
	}
	g := NewGraph(st, nil, nil, now)
	if f := g.Check(DeviceKey("office-1")); f.Down {
		t.Fatalf("wall jack reachability: %+v", f)
	}
}
