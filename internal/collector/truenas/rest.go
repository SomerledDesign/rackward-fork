package truenas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Bestbow35/rackward/internal/collector/httpx"
)

// REST fallback (decision 0005, restored here): TrueNAS before 25.04 has no
// JSON-RPC WebSocket API. The REST v2.0 endpoints return the same payloads
// as the matching middleware methods, so the parser is unchanged.
//
// Query methods are GET of the collection, with query-filters / query-options
// when the JSON-RPC call passed them. A few reads are POST of a method path.

type restRoute struct {
	httpMethod string
	path       string
	query      bool // encode JSON-RPC query params as REST query-filters / query-options
}

// restRoutes maps each allow-listed read to its REST v2.0 path.
// auth.login_with_api_key is handled separately: REST authenticates every
// request with the Bearer token.
var restRoutes = map[string]restRoute{
	"auth.me":                 {http.MethodGet, "/auth/me", false},
	"system.info":             {http.MethodGet, "/system/info", false},
	"interface.query":         {http.MethodGet, "/interface", true},
	"pool.query":              {http.MethodGet, "/pool", true},
	"boot.get_state":          {http.MethodGet, "/boot/get_state", false},
	"disk.query":              {http.MethodGet, "/disk", true},
	"disk.temperatures":       {http.MethodPost, "/disk/temperatures", false},
	"alert.list":              {http.MethodGet, "/alert/list", false},
	"replication.query":       {http.MethodGet, "/replication", true},
	"cloudsync.query":         {http.MethodGet, "/cloudsync", true},
	"rsynctask.query":         {http.MethodGet, "/rsynctask", true},
	"pool.snapshottask.query": {http.MethodGet, "/pool/snapshottask", true},
	"pool.dataset.query":      {http.MethodGet, "/pool/dataset", true},
	"update.status":           {http.MethodGet, "/update/status", false},
	"app.query":               {http.MethodGet, "/app", true},
	"docker.network.query":    {http.MethodGet, "/docker/network", true},
	"audit.query":             {http.MethodPost, "/audit/query", false},
}

// restPOST are the only REST writes (really reads) the fallback may send.
var restPOST = []string{
	"POST /api/v2.0/disk/temperatures",
	"POST /api/v2.0/audit/query",
}

// restConn is a REST v2.0 session. The API key is sent as Authorization:
// Bearer on every request, over HTTPS only.
type restConn struct {
	base string
	hc   *http.Client
}

func (r *restConn) Close() error { return nil }

func (r *restConn) Call(ctx context.Context, method string, params ...any) (json.RawMessage, error) {
	if !slices.Contains(readMethods, method) {
		return nil, fmt.Errorf("%w: %s", ErrNotRead, method)
	}
	if method == "auth.login_with_api_key" {
		// REST has no login call: prove the key with a cheap authenticated read.
		if _, err := r.do(ctx, http.MethodGet, "/system/info", nil); err != nil {
			return nil, err
		}
		return json.RawMessage("true"), nil
	}
	route, ok := restRoutes[method]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotRead, method)
	}
	path := route.path
	var body []byte
	if route.query {
		path += restQuery(params)
	} else if route.httpMethod == http.MethodPost && len(params) > 0 {
		b, err := json.Marshal(params[0])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", method, err)
		}
		body = b
	} else if route.httpMethod == http.MethodPost {
		body = []byte("{}")
	}
	b, err := r.do(ctx, route.httpMethod, path, body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	return b, nil
}

func (r *restConn) do(ctx context.Context, method, path string, body []byte) (json.RawMessage, error) {
	var rdr *bytes.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.base+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	b, _, err := httpx.Do(r.hc, req)
	if err != nil {
		var se *httpx.StatusError
		if errors.As(err, &se) && (se.Code == http.StatusUnauthorized || se.Code == http.StatusForbidden) {
			return nil, fmt.Errorf("API key refused over REST (TrueNAS 25.04+ rejects API keys on REST; use JSON-RPC): %w", err)
		}
		return nil, err
	}
	if !json.Valid(b) {
		return nil, fmt.Errorf("%s %s: response is not JSON", method, path)
	}
	return json.RawMessage(b), nil
}

// restQuery turns JSON-RPC query params ([filters, options]) into the REST
// query string TrueNAS v2.0 expects.
func restQuery(params []any) string {
	if len(params) == 0 {
		return ""
	}
	q := url.Values{}
	if params[0] != nil {
		if b, err := json.Marshal(params[0]); err == nil && string(b) != "[]" && string(b) != "null" {
			q.Set("query-filters", string(b))
		}
	}
	if len(params) > 1 && params[1] != nil {
		if b, err := json.Marshal(params[1]); err == nil && string(b) != "{}" && string(b) != "null" {
			q.Set("query-options", string(b))
		}
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

// restAvailable reports whether the host answers the anonymous REST ping.
// Used only when /api/versions is missing (pre-25.04). The API key is not sent.
func (c *Collector) restAvailable(ctx context.Context) bool {
	b, err := httpx.Get(ctx, c.hc, strings.TrimRight(c.base.String(), "/")+"/api/v2.0/core/ping")
	if err != nil {
		return false
	}
	s := strings.TrimSpace(string(b))
	return s == `"pong"` || s == "pong"
}
