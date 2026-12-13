package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestCLICommandsAndInvalidConfig(t *testing.T) {
	var out, errout bytes.Buffer
	if code := Run(context.Background(), []string{"version"}, &out, &errout); code != 0 || !strings.Contains(out.String(), "smartdns") {
		t.Fatalf("version: %d %s %s", code, &out, &errout)
	}
	out.Reset()
	errout.Reset()
	if code := Run(context.Background(), []string{"config", "validate", "--file", "missing.json"}, &out, &errout); code == 0 || out.Len() != 0 {
		t.Fatal("invalid config succeeded")
	}
}

func TestCLILifecycleCannotMutateAHost(t *testing.T) {
	for _, command := range []string{"install", "start", "stop", "restart", "update", "uninstall"} {
		var out, errout bytes.Buffer
		if code := Run(context.Background(), []string{command}, &out, &errout); code != 3 || !strings.Contains(errout.String(), "lifecycle_unavailable") {
			t.Fatalf("%s: %d %s", command, code, &errout)
		}
	}
}
