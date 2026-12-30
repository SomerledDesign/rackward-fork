package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Bestbow35/rackward/internal/config"
	"github.com/Bestbow35/rackward/internal/diff"
	"github.com/Bestbow35/rackward/internal/model"
)

// MaxCableName is the longest name a cable between two switches may have.
const MaxCableName = 40

// CableEnd is one end of a named cable: a device and its port.
type CableEnd struct {
	Device string
	Port   string
}

// CableNameKey is the order-independent key of a cable's two ends.
func CableNameKey(a, b CableEnd) (CableEnd, CableEnd) {
	ak, bk := a.Device+"|"+a.Port, b.Device+"|"+b.Port
	if bk < ak {
		return b, a
	}
	return a, b
}

func cableKey(a, b CableEnd) string {
	a, b = CableNameKey(a, b)
	return a.Device + "|" + a.Port + "|" + b.Device + "|" + b.Port
}

// CableNames returns every stored name, keyed by cableKey. Empty names
// (cleared by the user) are included so a seed does not put them back.
func (s *Store) CableNames(ctx context.Context) (map[string]string, error) {
	out := map[string]string{}
	err := s.each(ctx, "cable_name", `SELECT a_device, a_port, b_device, b_port, name FROM cable_name`, func(rows *sql.Rows) error {
		var a, ap, b, bp, name string
		if err := rows.Scan(&a, &ap, &b, &bp, &name); err != nil {
			return err
		}
		out[cableKey(CableEnd{a, ap}, CableEnd{b, bp})] = name
		return nil
	})
	return out, err
}

// CableNameOf looks up the name of the cable between these ends. "" = none.
func CableNameOf(names map[string]string, a, b CableEnd) string {
	if names == nil {
		return ""
	}
	return names[cableKey(a, b)]
}

func cleanCableName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > MaxCableName {
		return "", invalid("a cable name is at most %d characters", MaxCableName)
	}
	return name, nil
}

// SetCableName stores the user's name for the cable between two ends.
// An empty name clears it. Discovery never calls this.
func (s *Store) SetCableName(ctx context.Context, a, b CableEnd, name string) error {
	name, err := cleanCableName(name)
	if err != nil {
		return err
	}
	if a.Device == "" || b.Device == "" || a.Device == b.Device {
		return invalid("a cable name needs two different devices")
	}
	a, b = CableNameKey(a, b)
	_, err = s.db.ExecContext(ctx, `INSERT INTO cable_name (a_device, a_port, b_device, b_port, name, held)
		VALUES (?, ?, ?, ?, ?, 1)
		ON CONFLICT (a_device, a_port, b_device, b_port) DO UPDATE SET name = excluded.name, held = 1`,
		a.Device, a.Port, b.Device, b.Port, name)
	if err != nil {
		return fmt.Errorf("store: cable name: %w", err)
	}
	return nil
}

// SeedCableName writes a name from config.yaml only when the user has never
// set or cleared that cable's name.
func (s *Store) SeedCableName(ctx context.Context, a, b CableEnd, name string) error {
	name, err := cleanCableName(name)
	if err != nil {
		return err
	}
	if name == "" || a.Device == "" || b.Device == "" || a.Device == b.Device {
		return nil
	}
	a, b = CableNameKey(a, b)
	_, err = s.db.ExecContext(ctx, `INSERT INTO cable_name (a_device, a_port, b_device, b_port, name, held)
		VALUES (?, ?, ?, ?, ?, 0)
		ON CONFLICT (a_device, a_port, b_device, b_port) DO UPDATE SET name = excluded.name
		WHERE cable_name.held = 0`,
		a.Device, a.Port, b.Device, b.Port, name)
	if err != nil {
		return fmt.Errorf("store: seed cable name: %w", err)
	}
	return nil
}

// ApplyCableSeeds names cables from config.yaml. A name the user set or
// cleared is left alone. Device is matched by the name the map shows, then
// by the source's name. Port is the interface name or its label.
func (s *Store) ApplyCableSeeds(ctx context.Context, seeds []config.Cable) error {
	if len(seeds) == 0 {
		return nil
	}
	st, err := s.LoadState(ctx)
	if err != nil {
		return err
	}
	byName := map[string]*diff.Device{}
	for i := range st.Devices {
		d := &st.Devices[i]
		if d.Name != "" {
			byName[strings.ToLower(d.Name)] = d
		}
		if d.ReportedName != "" {
			if _, ok := byName[strings.ToLower(d.ReportedName)]; !ok {
				byName[strings.ToLower(d.ReportedName)] = d
			}
		}
	}
	portOf := func(dev *diff.Device, port string) string {
		want := strings.ToLower(strings.TrimSpace(port))
		for _, iface := range st.Interfaces {
			if iface.DeviceID != dev.ID {
				continue
			}
			if strings.ToLower(iface.Name) == want || strings.ToLower(iface.Label) == want {
				return iface.Name
			}
		}
		return strings.TrimSpace(port)
	}
	find := func(devName, port string) (CableEnd, bool) {
		d := byName[strings.ToLower(strings.TrimSpace(devName))]
		if d == nil {
			return CableEnd{}, false
		}
		return CableEnd{Device: d.ID, Port: portOf(d, port)}, true
	}
	linkAt := func(end CableEnd) (CableEnd, CableEnd, bool) {
		var hit []diff.Link
		for _, l := range st.Links {
			if (l.A.DeviceID == end.Device && l.A.Interface == end.Port) || (l.B.DeviceID == end.Device && l.B.Interface == end.Port) {
				hit = append(hit, l)
			}
		}
		if len(hit) != 1 {
			return CableEnd{}, CableEnd{}, false
		}
		l := hit[0]
		return CableEnd{l.A.DeviceID, l.A.Interface}, CableEnd{l.B.DeviceID, l.B.Interface}, true
	}
	for _, seed := range seeds {
		var a, b CableEnd
		if seed.Device != "" {
			end, found := find(seed.Device, seed.Port)
			if !found {
				continue
			}
			var ok bool
			a, b, ok = linkAt(end)
			if !ok {
				continue
			}
		} else {
			var foundA, foundB bool
			a, foundA = find(seed.A.Device, seed.A.Port)
			b, foundB = find(seed.B.Device, seed.B.Port)
			if !foundA || !foundB {
				continue
			}
		}
		if !switchPair(st, a, b) {
			continue
		}
		if err := s.SeedCableName(ctx, a, b, seed.Name); err != nil {
			return err
		}
	}
	return nil
}

func switchPair(st *diff.State, a, b CableEnd) bool {
	var ka, kb model.DeviceKind
	for _, d := range st.Devices {
		if d.ID == a.Device {
			ka = d.Kind
		}
		if d.ID == b.Device {
			kb = d.Kind
		}
	}
	return ka == model.KindSwitch && kb == model.KindSwitch
}
