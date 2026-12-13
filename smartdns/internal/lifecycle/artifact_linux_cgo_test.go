//go:build linux && cgo

package lifecycle

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestArtifactFixtureSchemaFenceAndRetainedDatabase(t *testing.T) {
	o, target := artifactLinuxOptions(t)
	state := o.Targets[target.ID].StateDir
	s, err := store.OpenRuntime(t.Context(), state)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.BindIdentity(t.Context(), target.ID, target.Role); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	if err = m.ExecuteRequest(t.Context(), target, artifactLinuxRequest(o, target, Install, "v1")); err != nil {
		t.Fatal(err)
	}
	if err = m.ExecuteRequest(t.Context(), target, artifactLinuxRequest(o, target, Uninstall, "v1")); err != nil {
		t.Fatal(err)
	}
	if err = m.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(state, "smartdns.db")); err != nil {
		t.Fatalf("uninstall removed DB: %v", err)
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(state, "smartdns.db"))}
	u.RawQuery = "mode=rw"
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(t.Context(), "PRAGMA user_version=99"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if bad, err := NewArtifactManager(o); err == nil {
		bad.Shutdown(context.Background())
		t.Fatal("future schema accepted or migrated")
	}
}

func TestArtifactFixtureChangedSchemaRejectedBeforeJournal(t *testing.T) {
	o, target := artifactLinuxOptions(t)
	state := o.Targets[target.ID].StateDir
	s, err := store.OpenRuntime(t.Context(), state)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.BindIdentity(t.Context(), target.ID, target.Role); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	m, err := NewArtifactManager(o)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(state, "smartdns.db"))}
	u.RawQuery = "mode=rw"
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(t.Context(), "PRAGMA user_version=99"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	j := &memoryJournal{}
	b := fixtureBroker(j, m, map[string]Target{target.ID: target})
	if _, err = b.Run(t.Context(), "artifact-install-1234", "operator", artifactLinuxRequest(o, target, Install, "v1")); err == nil || j.key != "" {
		t.Fatalf("schema mismatch journaled/effected: %q %v", j.key, err)
	}
	if _, err = os.Stat(filepath.Join(o.ScopeRoot, ".smartdns-artifacts", target.ID, "receipt.json")); !os.IsNotExist(err) {
		t.Fatalf("schema mismatch activated: %v", err)
	}
}
