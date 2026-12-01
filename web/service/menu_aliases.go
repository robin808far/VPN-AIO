package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MenuScriptAliases returns every ASCII case spelling of VPN-AIO beside dest,
// except dest itself. A custom install-menu filename keeps its original behavior.
func MenuScriptAliases(dest string) []string {
	name := filepath.Base(dest)
	if !strings.EqualFold(name, "VPN-AIO") {
		return nil
	}
	names := []string{""}
	for _, c := range "vpn-aio" {
		next := make([]string, 0, len(names)*2)
		for _, prefix := range names {
			next = append(next, prefix+string(c))
			if c != '-' {
				next = append(next, prefix+strings.ToUpper(string(c)))
			}
		}
		names = next
	}
	aliases := make([]string, 0, len(names)-1)
	for _, alias := range names {
		if alias != name {
			aliases = append(aliases, filepath.Join(filepath.Dir(dest), alias))
		}
	}
	return aliases
}

// EnsureMenuScriptAliases uses relative links so atomic menu refreshes update
// every spelling together. Never replace an operator's file or unrelated link.
func EnsureMenuScriptAliases(dest string) error {
	want := filepath.Base(dest)
	var failures []string
	for _, alias := range MenuScriptAliases(dest) {
		if target, err := os.Readlink(alias); err == nil &&
			(target == want || target == dest) {
			continue
		}
		if err := os.Symlink(want, alias); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", alias, err))
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("menu aliases (existing files were preserved): %s", strings.Join(failures, "; "))
	}
	return nil
}
