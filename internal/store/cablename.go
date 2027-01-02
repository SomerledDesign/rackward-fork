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

// cableNameTable is created at startup, outside the numbered migrations, so a
// fork build never takes a schema number an official release will use
// (decision 0178). CREATE TABLE IF NOT EXISTS is safe to run on every start.
const cableNameTable = `
CREATE TABLE IF NOT EXISTS cable_name (
    a_device TEXT NOT NULL,
    a_port   TEXT NOT NULL DEFAULT '',
    b_device TEXT NOT NULL,
    b_port   TEXT NOT NULL DEFAULT '',
    name     TEXT NOT NULL DEFAULT '' CHECK (length(name) <= 40),
    held     INTEGER NOT NULL DEFAULT 0 CHECK (held IN (0, 1)),
    PRIMARY KEY (a_device, a_port, b_device, b_port)
)`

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

// ensureCableNames creates the cable-name table if it is missing. Official
// releases ignore the extra table; the schema version stays what goose recorded.
func (s *Store) ensureCableNames(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, cableNameTable); err != nil {
		return fmt.Errorf("store: cable names: %w", err)
	}
	return nil
}

// releaseForkCableSchema undoes schema numbers an earlier build of this fork
// recorded for cable names (83 on a v1.26.0 backport, 85 on v1.29.0). Those
// numbers belong to official migrations. The cable_name table and its rows stay.
func (s *Store) releaseForkCableSchema(ctx context.Context) error {
	var tables int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'cable_name'`).Scan(&tables); err != nil {
		return fmt.Errorf("store: cable names: %w", err)
	}
	if tables == 0 {
		return nil
	}
	var ver sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&ver)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil
		}
		return fmt.Errorf("store: cable names: %w", err)
	}
	from := ver.Int64
	inner, err := s.hasColumn(ctx, "service_hint", "inner_port")
	if err != nil {
		return err
	}
	// A newer official database is left alone: only a schema number this fork
	// itself recorded for cable names is released.
	var newer int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'zz_newer'`).Scan(&newer); err != nil {
		return fmt.Errorf("store: cable names: %w", err)
	}
	if newer > 0 {
		return nil
	}
	// An earlier v1.26.0 backport recorded cable names as 83, without official 00083.
	if from == 83 && !inner {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM goose_db_version WHERE version_id = 83`); err != nil {
			return fmt.Errorf("store: cable names: %w", err)
		}
		return nil
	}
	// An earlier v1.29.0 build recorded cable names as 85, after official 83 and 84.
	// Current 85 is guest_disk_na: release the fork number only when that table is missing.
	if from == 85 && inner {
		var disks int
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'guest_disk_na'`).Scan(&disks); err != nil {
			return fmt.Errorf("store: cable names: %w", err)
		}
		acked, err := s.hasColumn(ctx, "incident", "acked_at")
		if err != nil {
			return err
		}
		if disks == 0 && acked {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM goose_db_version WHERE version_id = 85`); err != nil {
				return fmt.Errorf("store: cable names: %w", err)
			}
		}
	}
	return nil
}

func (s *Store) hasColumn(ctx context.Context, table, column string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('`+table+`') WHERE name = ?`, column).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("store: cable names: %w", err)
	}
	return n > 0, nil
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
			if end.Port == "" {
				if l.A.DeviceID == end.Device || l.B.DeviceID == end.Device {
					hit = append(hit, l)
				}
				continue
			}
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
		if !nameablePair(st, a, b) {
			continue
		}
		if err := s.SeedCableName(ctx, a, b, seed.Name); err != nil {
			return err
		}
	}
	return nil
}

// SwitchKind is a managed switch, an unmanaged one, or one added by hand.
func SwitchKind(k model.DeviceKind) bool {
	return k == model.KindSwitch || k == model.KindUnmanaged
}

// NameableKind is a switch, or a wall jack whose outlets are each their own run.
func NameableKind(k model.DeviceKind) bool {
	return SwitchKind(k) || k == model.KindJack
}

func nameablePair(st *diff.State, a, b CableEnd) bool {
	var ka, kb model.DeviceKind
	for _, d := range st.Devices {
		if d.ID == a.Device {
			ka = d.Kind
		}
		if d.ID == b.Device {
			kb = d.Kind
		}
	}
	return NameablePair(ka, kb)
}

// NameablePair: both ends are switches, or at least one end is a wall jack.
func NameablePair(ka, kb model.DeviceKind) bool {
	if SwitchKind(ka) && SwitchKind(kb) {
		return true
	}
	return ka == model.KindJack || kb == model.KindJack
}
