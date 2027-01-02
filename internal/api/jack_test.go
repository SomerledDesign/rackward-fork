package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Bestbow35/rackward/internal/model"
	"github.com/Bestbow35/rackward/internal/store"
)

func TestMapWallJackAPI(t *testing.T) {
	st, _ := labStore(t)
	u := apiServer(t, Deps{Data: st, Auth: AuthConfig{Mode: AuthNone}}).URL

	for _, bad := range []string{
		`{"name": "office 1", "kind": "jack", "ports": 9}`,
		`{"name": "office 1", "kind": "jack", "mgmt_ip": "10.0.0.8"}`,
	} {
		if resp, body := do(t, nil, "POST", u+"/api/devices", bad); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST %s: %d %s", bad, resp.StatusCode, body)
		}
	}

	resp, body := do(t, nil, "POST", u+"/api/devices", `{"name": "office 1", "kind": "jack"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add jack: %d %s", resp.StatusCode, body)
	}
	id := decode[struct{ ID string }](t, body).ID
	_, body = do(t, nil, "GET", u+"/api/devices/"+id, "")
	det := decode[DeviceDetail](t, body)
	if det.Kind != model.KindJack || det.MgmtIP != "" || det.Status != model.StatusUp || len(det.Interfaces) != 1 || det.CanAddPort {
		t.Fatalf("jack detail: %s", body)
	}
	if resp, body := do(t, nil, "PUT", u+"/api/devices/"+id, `{"manual": {"name": "office 1", "kind": "jack", "ports": 2}}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("add a port: %d %s", resp.StatusCode, body)
	}
	_, body = do(t, nil, "GET", u+"/api/devices/"+id, "")
	if det := decode[DeviceDetail](t, body); len(det.Interfaces) != 2 {
		t.Fatalf("jack after adding a port: %s", body)
	}

	resp, body = do(t, nil, "POST", u+"/api/devices", `{"name": "sw-desk-01", "kind": "unmanaged", "ports": 8}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add switch: %d %s", resp.StatusCode, body)
	}
	sw := decode[struct{ ID string }](t, body).ID
	resp, body = do(t, nil, "POST", u+"/api/links", `{"a": {"device_id": "`+sw+`", "interface": "Port3"}, "b": {"device_id": "`+id+`", "interface": "Port1"}}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("cable: %d %s", resp.StatusCode, body)
	}
	_, body = do(t, nil, "GET", u+"/api/topology", "")
	topo := decode[Topology](t, body)
	found := false
	for _, n := range topo.Nodes {
		if n.ID == id && n.Kind == model.KindJack {
			found = true
		}
	}
	if !found {
		t.Fatalf("jack missing from the map: %s", body)
	}

	f, err := st.AddFloor(t.Context(), "Ground", 10, 8)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddFloorItem(t.Context(), store.FloorItem{FloorID: f, Kind: "jack", Label: "office 1", Ports: 1, X: 1, Y: 1}); err != nil {
		t.Fatal(err)
	}
	_, body = do(t, nil, "GET", u+"/api/devices/"+id, "")
	det = decode[DeviceDetail](t, body)
	if det.FloorJack == nil || det.FloorJack.Label != "office 1" || det.FloorJack.Floor != "Ground" {
		t.Fatalf("floor jack link: %s", body)
	}

	resp, body = do(t, nil, "POST", u+"/api/devices", `{"name": "sw-bench-01", "kind": "unmanaged", "ports": 8}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add bench: %d %s", resp.StatusCode, body)
	}
	bench := decode[struct{ ID string }](t, body).ID
	resp, body = do(t, nil, "POST", u+"/api/devices", `{"name": "sw-store-01", "kind": "unmanaged", "ports": 5}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add store: %d %s", resp.StatusCode, body)
	}
	storeSw := decode[struct{ ID string }](t, body).ID
	resp, body = do(t, nil, "POST", u+"/api/links", `{"a": {"device_id": "`+bench+`", "interface": "Port1"}, "b": {"device_id": "`+storeSw+`", "interface": "Port1"}}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("switch cable: %d %s", resp.StatusCode, body)
	}
	named := decode[struct{ ID string }](t, body).ID
	if resp, body := do(t, nil, "PUT", u+"/api/links/"+named+"/name", `{"name": "Workroom 1"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("name switch cable: %d %s", resp.StatusCode, body)
	}
	_, body = do(t, nil, "GET", u+"/api/topology", "")
	if !strings.Contains(body, `"name":"Workroom 1"`) {
		t.Fatalf("cable name missing: %s", body)
	}

	resp, body = do(t, nil, "POST", u+"/api/devices", `{"name": "office plate", "kind": "jack", "ports": 4}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add plate: %d %s", resp.StatusCode, body)
	}
	plate := decode[struct{ ID string }](t, body).ID
	_, body = do(t, nil, "GET", u+"/api/devices/"+plate, "")
	if det := decode[DeviceDetail](t, body); len(det.Interfaces) != 4 {
		t.Fatalf("plate ports: %s", body)
	}
	for i, swPort := range []string{"Port4", "Port5", "Port6"} {
		jackPort := "Port" + string(rune('1'+i))
		resp, body = do(t, nil, "POST", u+"/api/links", `{"a": {"device_id": "`+sw+`", "interface": "`+swPort+`"}, "b": {"device_id": "`+plate+`", "interface": "`+jackPort+`"}}`)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("outlet %s: %d %s", jackPort, resp.StatusCode, body)
		}
		lid := decode[struct{ ID string }](t, body).ID
		if resp, body := do(t, nil, "PUT", u+"/api/links/"+lid+"/name", `{"name": "outlet `+jackPort+`"}`); resp.StatusCode != http.StatusOK {
			t.Fatalf("name %s: %d %s", jackPort, resp.StatusCode, body)
		}
	}
	_, body = do(t, nil, "GET", u+"/api/topology", "")
	topo = decode[Topology](t, body)
	namedOutlets := 0
	for _, l := range topo.Links {
		if strings.HasPrefix(l.Name, "outlet Port") {
			namedOutlets++
		}
	}
	if namedOutlets != 3 {
		t.Fatalf("named outlets: %d %s", namedOutlets, body)
	}
}
