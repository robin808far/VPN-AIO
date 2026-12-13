package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJournalReadbackRequiresExistingJournal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	var out, stderr bytes.Buffer
	code := Run(context.Background(), []string{"journal", "get", "--dir", dir, "--id", "a8229940-1234-4234-9234-123456789abc"}, &out, &stderr)
	if code != 3 || out.Len() != 0 || !strings.Contains(stderr.String(), "journal_unavailable") {
		t.Fatalf("journal readback: code=%d stdout=%s stderr=%s", code, &out, &stderr)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("readback created or touched an absent journal: %v", err)
	}
}

func TestJournalReadbackValidatesArguments(t *testing.T) {
	for _, args := range [][]string{
		{"journal", "get"},
		{"journal", "get", "--dir", "relative", "--id", "a8229940-1234-4234-9234-123456789abc"},
		{"journal", "get", "--dir", t.TempDir(), "--id", "unknown"},
		{"journal", "get", "--dir", t.TempDir(), "--id", "a8229940-1234-4234-9234-123456789abc", "extra"},
	} {
		var out, stderr bytes.Buffer
		if code := Run(context.Background(), args, &out, &stderr); code != 2 || out.Len() != 0 {
			t.Fatalf("args %q: code=%d stdout=%s stderr=%s", args, code, &out, &stderr)
		}
	}
}
