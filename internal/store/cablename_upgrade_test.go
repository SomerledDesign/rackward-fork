package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// A live database from the v1.26.0 cable-names build (78008ea) is schema 82
// plus cable_name, created at startup. Upgrading applies official 83, 84 and
// 85 and 86 and keeps the names.
func TestUpgradeFromCableNamesV126(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "rackward.db")
	unzipFixture(t, filepath.Join(releaseFixtures, "v1.26.0.db.gz"), path)
	if v, err := SchemaOf(ctx, path); err != nil || v != 82 {
		t.Fatalf("fixture schema %d %v, want 82", v, err)
	}
	before := rowCounts(t, path)

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(cableNameTable); err != nil {
		t.Fatal(err)
	}
	ends := fixtureSwitchEnds(t, db)
	a, b := CableNameKey(ends[0], ends[1])
	if _, err := db.Exec(`INSERT INTO cable_name (a_device, a_port, b_device, b_port, name, held) VALUES (?, ?, ?, ?, ?, 1)`,
		a.Device, a.Port, b.Device, b.Port, "Workroom 1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(ctx, path, quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if s.SchemaVersion() != LatestSchema() || LatestSchema() != 86 {
		t.Fatalf("schema %d, latest %d, want 86", s.SchemaVersion(), LatestSchema())
	}
	names, err := s.CableNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if CableNameOf(names, ends[0], ends[1]) != "Workroom 1" {
		t.Fatal("the cable name from the v1.26.0 cable-names database was lost")
	}
	var disks int
	if err := s.DB().QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'guest_disk_na'`).Scan(&disks); err != nil || disks != 1 {
		t.Fatalf("guest_disk_na: %d %v", disks, err)
	}
	inner, err := s.hasColumn(ctx, "service_hint", "inner_port")
	if err != nil || !inner {
		t.Fatalf("official 00083 missing: %v %v", inner, err)
	}
	acked, err := s.hasColumn(ctx, "incident", "acked_at")
	if err != nil || !acked {
		t.Fatalf("official 00084 missing: %v %v", acked, err)
	}
	var devices, links, cables int
	if err := s.DB().QueryRow(`SELECT count(*) FROM device`).Scan(&devices); err != nil {
		t.Fatal(err)
	}
	if err := s.DB().QueryRow(`SELECT count(*) FROM link`).Scan(&links); err != nil {
		t.Fatal(err)
	}
	if err := s.DB().QueryRow(`SELECT count(*) FROM cable_name`).Scan(&cables); err != nil {
		t.Fatal(err)
	}
	if devices != before["device"] || links != before["link"] || cables != 1 {
		t.Fatalf("rows after upgrade: devices %d→%d links %d→%d cable_name %d",
			before["device"], devices, before["link"], links, cables)
	}
}

// An earlier v1.26.0 backport recorded cable names as schema 83. That number is
// released, official 83–85 run, and the names stay.
func TestUpgradeFromForkCableSchema83(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "rackward.db")
	unzipFixture(t, filepath.Join(releaseFixtures, "v1.26.0.db.gz"), path)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(cableNameTable); err != nil {
		t.Fatal(err)
	}
	ends := fixtureSwitchEnds(t, db)
	a, b := CableNameKey(ends[0], ends[1])
	if _, err := db.Exec(`INSERT INTO cable_name (a_device, a_port, b_device, b_port, name, held) VALUES (?, ?, ?, ?, ?, 1)`,
		a.Device, a.Port, b.Device, b.Port, "Workroom 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (83, 1)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(ctx, path, quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if s.SchemaVersion() != 86 {
		t.Fatalf("schema %d, want 86", s.SchemaVersion())
	}
	names, err := s.CableNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if CableNameOf(names, ends[0], ends[1]) != "Workroom 1" {
		t.Fatal("releasing fork schema 83 lost the cable name")
	}
	inner, err := s.hasColumn(ctx, "service_hint", "inner_port")
	if err != nil || !inner {
		t.Fatalf("official 00083 did not run after releasing fork 83: %v %v", inner, err)
	}
}

func fixtureSwitchEnds(t *testing.T, db *sql.DB) [2]CableEnd {
	t.Helper()
	rows, err := db.Query(`SELECT l.a_device_id, l.a_interface, l.b_device_id, l.b_interface
		FROM link l
		JOIN device a ON a.id = l.a_device_id
		JOIN device b ON b.id = l.b_device_id
		WHERE a.kind = 'switch' AND b.kind = 'switch'
		LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		t.Fatal("the fixture has no cable between two switches")
	}
	var a, ap, b, bp string
	if err := rows.Scan(&a, &ap, &b, &bp); err != nil {
		t.Fatal(err)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return [2]CableEnd{{a, ap}, {b, bp}}
}
