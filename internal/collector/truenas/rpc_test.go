package truenas

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Bestbow35/rackward/internal/collector"
	"github.com/Bestbow35/rackward/internal/config"
)

func TestRefuseHTTP(t *testing.T) {
	_, err := New(config.TrueNAS{Common: config.Common{Name: "nas", URL: "http://10.0.0.20"}, APIKey: "key"}, nil)
	if !errors.Is(err, ErrUnencrypted) {
		t.Fatalf("http URL: %v", err)
	}
	_, err = ReadRPC(context.Background(), "http://10.0.0.20", "key", nil, "system.info")
	if !errors.Is(err, ErrUnencrypted) {
		t.Fatalf("ReadRPC http: %v", err)
	}
	if _, err := dial(context.Background(), "ws://10.0.0.20/api/current", nil); !errors.Is(err, ErrUnencrypted) {
		t.Fatalf("ws dial: %v", err)
	}
}

func TestTLSVerifyDefault(t *testing.T) {
	srv, _ := fakeNAS(t, load(t))
	defer srv.Close()
	c, err := New(config.TrueNAS{Common: config.Common{Name: "nas", URL: srv.URL}, APIKey: "key"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Collect(context.Background()); err == nil {
		t.Fatal("self-signed certificate must fail verification by default")
	}
}

func TestCAFile(t *testing.T) {
	srv, _ := fakeNAS(t, load(t))
	defer srv.Close()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(ca, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := New(config.TrueNAS{Common: config.Common{Name: "nas", URL: srv.URL, CAFile: ca}, APIKey: "key"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := c.Collect(context.Background())
	if err != nil || len(snap.Interfaces) != 6 {
		t.Fatalf("collect with ca_file: %v (%+v)", err, snap)
	}
}

func TestCallIDAndNotifications(t *testing.T) {
	up := websocket.Upgrader{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close() }()
		for {
			var req struct {
				ID     int64  `json:"id"`
				Method string `json:"method"`
			}
			if ws.ReadJSON(&req) != nil {
				return
			}
			_ = ws.WriteJSON(map[string]any{"jsonrpc": "2.0", "method": "collection_update", "params": []any{}})
			_ = ws.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": req.ID + 99, "result": "stale"})
			_ = ws.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": true})
		}
	}))
	defer srv.Close()
	u := "wss" + strings.TrimPrefix(srv.URL, "https") + "/api/current"
	conn, err := dial(context.Background(), u, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // test server
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	got, err := conn.Call(context.Background(), "auth.login_with_api_key", "key")
	if err != nil || string(got) != "true" {
		t.Fatalf("call: %s %v", got, err)
	}
}

func TestCallTimeout(t *testing.T) {
	up := websocket.Upgrader{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close() }()
		time.Sleep(2 * time.Second)
	}))
	defer srv.Close()
	u := "wss" + strings.TrimPrefix(srv.URL, "https") + "/api/current"
	conn, err := dial(context.Background(), u, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // test server
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = conn.Call(ctx, "system.info")
	if err == nil {
		t.Fatal("expected timeout")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("timeout took %s", time.Since(start))
	}
}

func TestReconnectOnce(t *testing.T) {
	raw := load(t)
	var n atomic.Int32
	up := websocket.Upgrader{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/versions" {
			_, _ = w.Write([]byte(`["v25.10.2"]`))
			return
		}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close() }()
		drop := n.Add(1) == 1
		authed := false
		for {
			var req struct {
				ID     int64  `json:"id"`
				Method string `json:"method"`
				Params []any  `json:"params"`
			}
			if ws.ReadJSON(&req) != nil {
				return
			}
			if drop && req.Method == "system.info" {
				_ = ws.Close()
				return
			}
			var result any
			switch req.Method {
			case "auth.login_with_api_key":
				authed = true
				result = true
			case "auth.me":
				result = map[string]any{"privilege": map[string]any{"roles": []string{"READONLY_ADMIN"}}}
			case "system.info":
				result = json.RawMessage(raw[FileSystemInfo])
			case "interface.query":
				result = json.RawMessage(raw[FileInterfaces])
			default:
				result = json.RawMessage(`[]`)
			}
			if !authed && req.Method != "auth.login_with_api_key" {
				_ = ws.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32001, "message": "Not authenticated"}})
				continue
			}
			_ = ws.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
		}
	}))
	defer srv.Close()
	c, err := New(config.TrueNAS{Common: config.Common{Name: "nas", URL: srv.URL, Insecure: true}, APIKey: "key"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := c.Collect(context.Background())
	if err != nil || len(snap.Interfaces) != 6 {
		t.Fatalf("reconnect collect: %v (%+v)", err, snap)
	}
	if n.Load() < 2 {
		t.Fatalf("connections = %d, want a redial", n.Load())
	}
}

func TestRESTFallbackAuto(t *testing.T) {
	raw := load(t)
	srv := fakeREST(t, raw, "key")
	defer srv.Close()
	c, err := New(config.TrueNAS{Common: config.Common{Name: "nas", URL: srv.URL, Insecure: true}, APIKey: "key", API: "auto"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := c.Collect(collector.WithHealth(context.Background(), nil))
	if err != nil || len(snap.Health) != 30 || snap.Devices[0].OSVersion != "25.10.3" {
		t.Fatalf("REST collect: %v health=%d", err, len(snap.Health))
	}
}

func TestRESTRefusesWrite(t *testing.T) {
	r := &restConn{}
	if _, err := r.Call(context.Background(), "pool.scrub.run", "Home"); !errors.Is(err, ErrNotRead) {
		t.Fatalf("write: %v", err)
	}
}

func fakeREST(t *testing.T, raw collector.Raw, key string) *httptest.Server {
	t.Helper()
	byPath := map[string]string{
		"/api/v2.0/system/info":       FileSystemInfo,
		"/api/v2.0/interface":         FileInterfaces,
		"/api/v2.0/pool":              FilePools,
		"/api/v2.0/boot/get_state":    FileBootPool,
		"/api/v2.0/disk":              FileDisks,
		"/api/v2.0/alert/list":        FileAlerts,
		"/api/v2.0/pool/dataset":      FileDatasets,
		"/api/v2.0/replication":       FileReplication,
		"/api/v2.0/cloudsync":         FileCloudSync,
		"/api/v2.0/rsynctask":         FileRsync,
		"/api/v2.0/pool/snapshottask": FileSnapTasks,
		"/api/v2.0/update/status":     FileUpdate,
		"/api/v2.0/app":               FileApps,
	}
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/versions" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/api/v2.0/core/ping" {
			_, _ = w.Write([]byte(`"pong"`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		switch {
		case r.URL.Path == "/api/v2.0/auth/me":
			_, _ = w.Write([]byte(`{"pw_name":"rackward","privilege":{"roles":["READONLY_ADMIN"]}}`))
		case r.URL.Path == "/api/v2.0/disk/temperatures" && r.Method == http.MethodPost:
			_, _ = w.Write(raw[FileTemps])
		case r.URL.Path == "/api/v2.0/docker/network":
			_, _ = w.Write([]byte(`[]`))
		default:
			file, ok := byPath[r.URL.Path]
			if !ok {
				http.NotFound(w, r)
				return
			}
			body := raw[file]
			if len(body) == 0 {
				body = []byte(`[]`)
			}
			_, _ = w.Write(body)
		}
	}))
}
