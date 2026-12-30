package api

import (
	"net/http"
	"testing"

	"github.com/Bestbow35/rackward/internal/model"
)

func TestNameCableBetweenAnySwitches(t *testing.T) {
	st, state := labStore(t)
	srv := apiServer(t, Deps{Data: st, Auth: AuthConfig{Mode: AuthNone}})
	u := srv.URL

	var sw, swPort, host, hostPort string
	for _, d := range state.Devices {
		if d.Kind == model.KindSwitch && sw == "" {
			sw = d.ID
		}
		if d.Kind == model.KindServer && !d.IsGuest() && host == "" {
			host = d.ID
		}
	}
	for _, i := range state.Interfaces {
		if i.DeviceID == sw && i.Kind.IsPhysical() && swPort == "" {
			swPort = i.Name
		}
		if i.DeviceID == host && i.Kind.IsPhysical() && hostPort == "" {
			hostPort = i.Name
		}
	}
	if sw == "" || swPort == "" || host == "" || hostPort == "" {
		t.Fatal("the lab has no switch port or server port")
	}

	resp, body := do(t, nil, "POST", u+"/api/devices", `{"name": "sw-bench-01", "kind": "unmanaged", "ports": 8}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add bench: %d %s", resp.StatusCode, body)
	}
	bench := decode[struct{ ID string }](t, body).ID
	resp, body = do(t, nil, "POST", u+"/api/devices", `{"name": "sw-storage-01", "kind": "unmanaged", "ports": 5}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add nas switch: %d %s", resp.StatusCode, body)
	}
	nas := decode[struct{ ID string }](t, body).ID
	resp, body = do(t, nil, "POST", u+"/api/devices", `{"name": "sw-spare-01", "kind": "unmanaged"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add sw-spare-01: %d %s", resp.StatusCode, body)
	}
	spare := decode[struct{ ID string }](t, body).ID

	link := func(body string) string {
		t.Helper()
		resp, out := do(t, nil, "POST", u+"/api/links", body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("add cable: %d %s", resp.StatusCode, out)
		}
		return decode[struct{ ID string }](t, out).ID
	}
	managed := link(`{"a": {"device_id": "` + sw + `", "interface": "` + swPort + `"}, "b": {"device_id": "` + bench + `", "interface": "Port1"}}`)
	unmanaged := link(`{"a": {"device_id": "` + bench + `", "interface": "Port3"}, "b": {"device_id": "` + nas + `", "interface": "Port1"}}`)
	missing := link(`{"a": {"device_id": "` + sw + `"}, "b": {"device_id": "` + spare + `"}}`)
	other := link(`{"a": {"device_id": "` + host + `", "interface": "` + hostPort + `"}, "b": {"device_id": "` + nas + `", "interface": "Port2"}}`)

	name := func(id, n string) (int, string) {
		t.Helper()
		resp, out := do(t, nil, "PUT", u+"/api/links/"+id+"/name", `{"name": "`+n+`"}`)
		return resp.StatusCode, out
	}
	if code, out := name(managed, "bench link"); code != 200 {
		t.Fatalf("managed to unmanaged: %d %s", code, out)
	}
	if code, out := name(unmanaged, "storage link"); code != 200 {
		t.Fatalf("unmanaged to unmanaged: %d %s", code, out)
	}
	if code, out := name(missing, "spare link"); code != 200 {
		t.Fatalf("missing far port: %d %s", code, out)
	}
	if code, _ := name(other, "no"); code != http.StatusBadRequest {
		t.Fatalf("cable to a non-switch: %d", code)
	}

	_, body = do(t, nil, "GET", u+"/api/topology", "")
	topo := decode[Topology](t, body)
	got := map[string]string{}
	for _, l := range topo.Links {
		got[l.ID] = l.Name
	}
	if got[managed] != "bench link" || got[unmanaged] != "storage link" || got[missing] != "spare link" {
		t.Fatalf("topology names: %+v", got)
	}
}
