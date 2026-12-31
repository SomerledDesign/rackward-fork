package diff

import (
	"testing"

	"github.com/Bestbow35/rackward/internal/model"
)

func filesystemOf(st *State, deviceID string) []HealthItem {
	var out []HealthItem
	for _, h := range st.Health {
		if h.DeviceID == deviceID && h.Kind == model.HealthFilesystem {
			out = append(out, h)
		}
	}
	return out
}

func otherHealth(st *State, deviceID string) int {
	n := 0
	for _, h := range st.Health {
		if h.DeviceID == deviceID && h.Kind != model.HealthFilesystem {
			n++
		}
	}
	return n
}

func unseenVM(t *testing.T, st *State) string {
	t.Helper()
	for _, h := range st.Health {
		if h.Kind == model.HealthFilesystem && h.Status == model.HealthUnknown {
			return h.DeviceID
		}
	}
	t.Fatal("no VM whose disk usage is unknown")
	return ""
}

func deviceStatus(t *testing.T, st *State, id string) model.Status {
	t.Helper()
	for _, d := range st.Devices {
		if d.ID == id {
			return d.Status
		}
	}
	t.Fatalf("no device %s", id)
	return ""
}

// A guest whose disk usage is not applicable gets no filesystem health item (decision 0177).
// Everything else about it stays; with the setting off, the unknown item is recorded again.
func TestGuestDiskNotApplicable(t *testing.T) {
	w := newWorld(t)
	want(t, w.cycle(lab(t)), model.EventBaseline)
	vm := unseenVM(t, w.state)
	if n := len(filesystemOf(w.state, vm)); n != 1 {
		t.Fatalf("before: %d filesystem items", n)
	}
	other := otherHealth(w.state, vm)
	status := deviceStatus(t, w.state, vm)
	total := len(w.state.Health)
	backups := len(w.state.BackupStates)

	w.state.DiskNA = map[string]bool{vm: true}
	want(t, w.cycle(lab(t)))
	if fs := filesystemOf(w.state, vm); len(fs) != 0 {
		t.Errorf("on: filesystem items %+v", fs)
	}
	if otherHealth(w.state, vm) != other {
		t.Errorf("on: other health of the guest changed")
	}
	if deviceStatus(t, w.state, vm) != status {
		t.Errorf("on: guest status %s, want %s", deviceStatus(t, w.state, vm), status)
	}
	if len(w.state.BackupStates) != backups {
		t.Errorf("on: backups changed")
	}
	if len(w.state.Health) != total-1 {
		t.Errorf("on: %d health items, want %d", len(w.state.Health), total-1)
	}

	// A cycle that doesn't read health still records none.
	quiet := lab(t)
	quiet["proxmox"].Health, quiet["proxmox"].HealthRead = nil, nil
	want(t, w.cycle(quiet))
	if fs := filesystemOf(w.state, vm); len(fs) != 0 {
		t.Errorf("kept between reads: %+v", fs)
	}

	w.state.DiskNA = nil
	want(t, w.cycle(lab(t)))
	fs := filesystemOf(w.state, vm)
	if len(fs) != 1 || fs[0].Status != model.HealthUnknown {
		t.Errorf("off: %+v", fs)
	}
}
