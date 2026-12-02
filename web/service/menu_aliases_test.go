package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMenuScriptAliasesAllCases(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "VPN-AIO")
	aliases := MenuScriptAliases(dest)
	if len(aliases) != 63 {
		t.Fatalf("got %d aliases, want 63 plus the canonical command", len(aliases))
	}
	seen := map[string]bool{dest: true}
	for _, alias := range aliases {
		if seen[alias] || !strings.EqualFold(filepath.Base(alias), "VPN-AIO") || filepath.Dir(alias) != filepath.Dir(dest) {
			t.Fatalf("invalid or repeated alias: %q", alias)
		}
		seen[alias] = true
	}
	for _, name := range []string{"vpn-aio", "Vpn-Aio", "vPn-aIO", "VPN-AIO"} {
		if !seen[filepath.Join(filepath.Dir(dest), name)] {
			t.Errorf("missing command spelling: %s", name)
		}
	}
	if got := MenuScriptAliases(filepath.Join(t.TempDir(), "custom-menu")); len(got) != 0 {
		t.Fatalf("custom install path must not create aliases: %v", got)
	}
}

func TestEnsureMenuScriptAliases(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("case-sensitive Linux filesystem and symlinks required")
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, "VPN-AIO")
	if err := os.WriteFile(dest, []byte("old menu"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := EnsureMenuScriptAliases(dest); err != nil {
			t.Fatal(err)
		}
	}
	// Match the real updater's temp-file + rename: all aliases must follow it.
	next := filepath.Join(dir, "next-menu")
	if err := os.WriteFile(next, []byte("new menu"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, dest); err != nil {
		t.Fatal(err)
	}
	for _, alias := range MenuScriptAliases(dest) {
		content, err := os.ReadFile(alias)
		if err != nil || string(content) != "new menu" {
			t.Fatalf("alias did not follow atomic refresh: %s, %q, %v", alias, content, err)
		}
	}
	// Repair a missing alias even when the embedded script itself is current.
	lower := filepath.Join(dir, "vpn-aio")
	if err := os.Remove(lower); err != nil {
		t.Fatal(err)
	}
	if err := EnsureMenuScriptAliases(dest); err != nil {
		t.Fatal(err)
	}
	// An operator-owned file and an unrelated symlink must survive intact.
	if err := os.Remove(lower); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lower, []byte("operator file"), 0o755); err != nil {
		t.Fatal(err)
	}
	mixed := filepath.Join(dir, "Vpn-Aio")
	if err := os.Remove(mixed); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("unrelated-tool", mixed); err != nil {
		t.Fatal(err)
	}
	if err := EnsureMenuScriptAliases(dest); err == nil {
		t.Fatal("expected a collision error")
	}
	if got, _ := os.ReadFile(lower); string(got) != "operator file" {
		t.Fatal("operator-owned file was overwritten")
	}
	if got, _ := os.Readlink(mixed); got != "unrelated-tool" {
		t.Fatal("unrelated symlink was overwritten")
	}
}
