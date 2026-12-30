package store

import (
	"context"
	"database/sql"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCableNamesLeaveRoomForOfficialUpgrade(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "rackward.db")
	unzipFixture(t, filepath.Join(releaseFixtures, "v1.26.0.db.gz"), path)
	before := rowCounts(t, path)
	if before["device"] == 0 || before["link"] == 0 {
		t.Fatalf("the v1.26.0 fixture is missing data: %v", before)
	}

	// (d) and the backport start: schema stays 82, names can be written, a second start is harmless.
	s, err := Open(ctx, path, quiet())
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion() != 82 {
		t.Fatalf("backport schema %d, want 82", s.SchemaVersion())
	}
	ends := namedEnds(t, s)
	if err := s.SetCableName(ctx, ends[0], ends[1], "Workroom 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path, quiet())
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion() != 82 {
		t.Fatalf("schema after a second start %d, want 82", s.SchemaVersion())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// (c) stock v1.26.0 starts on that database and ignores the extra table.
	startBinary(t, buildCommit(t, "7df3afe63d909c035c6a3789db4e15e9280e5fe3"), path, 82)
	if v, err := SchemaOf(ctx, path); err != nil || v != 82 {
		t.Fatalf("schema after stock v1.26.0: %d %v", v, err)
	}

	// (a) official v1.29.0 then applies 00083 and 00084.
	startBinary(t, buildCommit(t, "4bbccd02020a724ffcc187f11b9401bb4918362d"), path, 84)
	assertOfficialColumns(t, path)
	assertRowsKept(t, before, path)
	if v, err := SchemaOf(ctx, path); err != nil || v != 84 {
		t.Fatalf("schema after official upgrade: %d %v", v, err)
	}

	// (b) the same path with this fork's v1.29.0 build: names survive.
	path2 := filepath.Join(t.TempDir(), "rackward.db")
	unzipFixture(t, filepath.Join(releaseFixtures, "v1.26.0.db.gz"), path2)
	before2 := rowCounts(t, path2)
	s, err = Open(ctx, path2, quiet())
	if err != nil {
		t.Fatal(err)
	}
	ends = namedEnds(t, s)
	if err := s.SetCableName(ctx, ends[0], ends[1], "Workroom 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	startBinary(t, pr2Binary(t), path2, 84)
	assertOfficialColumns(t, path2)
	assertRowsKept(t, before2, path2)
	if v, err := SchemaOf(ctx, path2); err != nil || v != 84 {
		t.Fatalf("schema after the PR #2 build: %d %v", v, err)
	}
	db, err := sql.Open("sqlite", "file:"+path2+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var name string
	a, b := CableNameKey(ends[0], ends[1])
	if err := db.QueryRow(`SELECT name FROM cable_name WHERE a_device = ? AND a_port = ? AND b_device = ? AND b_port = ?`, a.Device, a.Port, b.Device, b.Port).Scan(&name); err != nil || name != "Workroom 1" {
		t.Fatalf("cable name after the PR #2 build: %q %v", name, err)
	}
}

func namedEnds(t *testing.T, s *Store) [2]CableEnd {
	t.Helper()
	st, err := s.LoadState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	kind := map[string]string{}
	for _, d := range st.Devices {
		kind[d.ID] = string(d.Kind)
	}
	for _, l := range st.Links {
		if kind[l.A.DeviceID] == "switch" && kind[l.B.DeviceID] == "switch" {
			return [2]CableEnd{{l.A.DeviceID, l.A.Interface}, {l.B.DeviceID, l.B.Interface}}
		}
	}
	t.Fatal("the fixture has no cable between two switches")
	return [2]CableEnd{}
}

func assertOfficialColumns(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, c := range [][2]string{{"service_hint", "inner_port"}, {"incident", "acked_at"}, {"incident", "warning"}, {"alert_rule", "remind_s"}} {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('`+c[0]+`') WHERE name = ?`, c[1]).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s.%s missing after the official upgrade: %v", c[0], c[1], err)
		}
	}
}

func assertRowsKept(t *testing.T, before map[string]int, path string) {
	t.Helper()
	after := rowCounts(t, path)
	for table, n := range before {
		if after[table] < n {
			t.Errorf("table %s: %d rows before, %d after", table, n, after[table])
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func buildCommit(t *testing.T, commit string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	root := repoRoot(t)
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "--detach", src, commit).CombinedOutput(); err != nil {
		t.Fatalf("worktree %s: %v\n%s", commit, err, out)
	}
	t.Cleanup(func() {
		_ = exec.Command("git", "-C", root, "worktree", "remove", "--force", src).Run()
	})
	if err := os.MkdirAll(filepath.Join(src, "web", "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "web", "dist", "index.html"), []byte("<!doctype html><title>test</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "rackward")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/rackward")
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", commit, err, out)
	}
	return bin
}

func pr2Binary(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("RACKWARD_PR2"); bin != "" {
		return bin
	}
	// The PR #2 tree sits beside this worktree when both are checked out.
	src := "/workspace"
	if _, err := os.Stat(filepath.Join(src, "internal/store/cablename.go")); err != nil {
		t.Fatal("PR #2 tree not found at /workspace")
	}
	bin := filepath.Join(t.TempDir(), "rackward-pr2")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/rackward")
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build PR #2: %v\n%s", err, out)
	}
	return bin
}

func startBinary(t *testing.T, bin, db string, wantSchema int64) {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	body := "server:\n  listen: \"127.0.0.1:18080\"\n  auth: none\nstorage:\n  path: " + db + "\n"
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "serve", "-config", cfg)
	var log strings.Builder
	cmd.Stdout = &log
	cmd.Stderr = &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
			_ = cmd.Wait()
			t.Fatalf("%s exited:\n%s", bin, log.String())
		}
		// serve listens, then opens the database, then starts the first cycle.
		conn, err := net.DialTimeout("tcp", "127.0.0.1:18080", 200*time.Millisecond)
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		_ = conn.Close()
		opened := time.Now().Add(3 * time.Second)
		for time.Now().Before(opened) {
			if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
				_ = cmd.Wait()
				t.Fatalf("%s exited after listening:\n%s", bin, log.String())
			}
			if v, err := SchemaOf(context.Background(), db); err == nil && v == wantSchema {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				if strings.Contains(log.String(), "newer version") || strings.Contains(log.String(), "migration failed") {
					t.Fatalf("%s refused the database:\n%s", bin, log.String())
				}
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("%s listened but schema did not become %d:\n%s", bin, wantSchema, log.String())
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	t.Fatalf("%s did not start:\n%s", bin, log.String())
}
