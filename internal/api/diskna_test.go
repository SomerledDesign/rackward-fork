package api

import (
	"context"
	"strings"
	"testing"

	"github.com/Bestbow35/rackward/internal/model"
)

// TestDiskNAOverTheAPI: which guests' disk usage is not applicable (decision 0177).
func TestDiskNAOverTheAPI(t *testing.T) {
	st, state := labStore(t)
	ctx := context.Background()
	guest, host := "", ""
	for _, d := range state.Devices {
		if d.IsGuest() && guest == "" {
			for _, h := range state.Health {
				if h.DeviceID == d.ID && h.Kind == model.HealthFilesystem && h.Status == model.HealthUnknown {
					guest = d.ID
				}
			}
		}
		if !d.IsGuest() && host == "" {
			host = d.ID
		}
	}
	if guest == "" || host == "" {
		t.Fatal("the recorded lab has no unseen VM")
	}
	srv := apiServer(t, Deps{Data: st, Auth: AuthConfig{Mode: AuthNone}})
	put := func(path, body string, want int) {
		t.Helper()
		if resp, got := do(t, nil, "PUT", srv.URL+path, body); resp.StatusCode != want {
			t.Fatalf("%s %s: %d, want %d: %s", path, body, resp.StatusCode, want, got)
		}
	}

	const path = "/api/guests/disk-na"
	put(path, `{"devices":[],"na":true}`, 400)
	put(path, `{"devices":["`+host+`"],"na":true}`, 404)
	put(path, `{"devices":["`+guest+`"],"na":true}`, 204)
	if _, b := do(t, nil, "GET", srv.URL+"/api/devices/"+guest, ""); !strings.Contains(b, `"disk_na":true`) {
		t.Errorf("guest: %s", b)
	}
	_, body := do(t, nil, "GET", srv.URL+"/api/health", "")
	list := decode[HealthList](t, body)
	for _, h := range list.Items {
		if h.DeviceID == guest && h.Kind == model.HealthFilesystem {
			t.Errorf("health still lists the guest's disk usage: %+v", h)
		}
	}
	if list.Counts.Unknown != 1 {
		t.Errorf("unknown %d, want 1", list.Counts.Unknown)
	}

	put(path, `{"devices":["`+guest+`"],"na":false}`, 204)
	if _, b := do(t, nil, "GET", srv.URL+"/api/devices/"+guest, ""); strings.Contains(b, "disk_na") {
		t.Errorf("guest after: %s", b)
	}

	now, err := st.LoadState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if now.DiskNA[guest] {
		t.Error("the setting stayed on")
	}
}
