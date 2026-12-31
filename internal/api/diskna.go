package api

import (
	"context"
	"net/http"
	"slices"
)

// maxDiskNA is how many guests one request may speak of.
const maxDiskNA = 500

// PUT /api/guests/disk-na {devices, na}: disk usage of these VMs and containers is not applicable, or is again
// (decision 0177). While it is, no filesystem health item is recorded for them.
func (s *server) putDiskNA(w http.ResponseWriter, r *http.Request) {
	fd, ok := s.data.(interface {
		SetDiskNA(ctx context.Context, devices []string, na bool) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "nothing to save this in")
		return
	}
	var b struct {
		Devices []string `json:"devices"`
		NA      bool     `json:"na"`
	}
	if !decodeStrict(w, r, &b) {
		return
	}
	if len(b.Devices) == 0 || len(b.Devices) > maxDiskNA {
		writeError(w, http.StatusBadRequest, "devices: 1 to 500 VMs or containers")
		return
	}
	ix, ctx, cancel, ok := s.load(w, r)
	if !ok {
		return
	}
	defer cancel()
	if i := slices.IndexFunc(b.Devices, func(id string) bool { d := ix.devices[id]; return d == nil || !d.IsGuest() }); i >= 0 {
		writeError(w, http.StatusNotFound, "no such VM or container: "+b.Devices[i])
		return
	}
	if err := fd.SetDiskNA(ctx, b.Devices, b.NA); err != nil {
		s.manualError(w, "save the choice", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
