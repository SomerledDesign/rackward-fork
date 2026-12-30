package api

import (
	"context"
	"net/http"

	"github.com/Bestbow35/rackward/internal/model"
	"github.com/Bestbow35/rackward/internal/store"
)

// putCableName handles PUT /api/links/{id}/name {"name": "…"}. "" clears it.
// Only a cable between two switches can be named. Nothing is written to a switch.
func (s *server) putCableName(w http.ResponseWriter, r *http.Request) {
	cn, ok := s.data.(interface {
		SetCableName(context.Context, store.CableEnd, store.CableEnd, string) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "this store can't save cable names")
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decodeStrict(w, r, &in) {
		return
	}
	ix, ctx, cancel, ok := s.load(w, r)
	if !ok {
		return
	}
	defer cancel()
	id := r.PathValue("id")
	var found bool
	var a, b store.CableEnd
	for i := range ix.st.Links {
		l := &ix.st.Links[i]
		if l.ID != id {
			continue
		}
		da, db := ix.devices[l.A.DeviceID], ix.devices[l.B.DeviceID]
		if da == nil || db == nil || da.Kind != model.KindSwitch || db.Kind != model.KindSwitch {
			writeError(w, http.StatusBadRequest, "only a cable between two switches can be named")
			return
		}
		a = store.CableEnd{Device: l.A.DeviceID, Port: l.A.Interface}
		b = store.CableEnd{Device: l.B.DeviceID, Port: l.B.Interface}
		found = true
		break
	}
	if !found {
		writeError(w, http.StatusNotFound, "no such cable")
		return
	}
	if err := cn.SetCableName(ctx, a, b, in.Name); err != nil {
		s.manualError(w, "name the cable", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "name": in.Name})
}
