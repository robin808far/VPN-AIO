package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestHostCLIUsageIsExplicitAndRedacted(t *testing.T) {
	for _, args := range [][]string{
		{"host"}, {"host", "start"}, {"host", "status"},
		{"host", "serve", "--file", "PRIVATE-CREDENTIAL", "--target", "bad"},
		{"host", "restart", "--file", "PRIVATE-CREDENTIAL", "--target", statusTargetID},
		{"host", "status", "--file", "PRIVATE-CREDENTIAL", "--target", statusTargetID, "--pid", "123"},
	} {
		var out, errout bytes.Buffer
		if code := Run(context.Background(), args, &out, &errout); code != 2 || out.Len() != 0 ||
			!strings.Contains(errout.String(), "host requires") || strings.Contains(errout.String(), "PRIVATE-CREDENTIAL") {
			t.Fatalf("invalid host invocation: code=%d out=%q err=%q", code, &out, &errout)
		}
	}
}

func TestHostCLIUnavailableDoesNotFallback(t *testing.T) {
	for _, action := range []string{"start", "stop", "restart", "status", "health"} {
		args := []string{"host", action, "--file", "missing-private-inventory", "--target", statusTargetID}
		if action == "start" || action == "stop" || action == "restart" {
			args = append(args, "--request-id", statusClientID)
		}
		var out, errout bytes.Buffer
		code := Run(context.Background(), args, &out, &errout)
		if (code != 1 && code != 3) || out.Len() != 0 || !strings.Contains(errout.String(), "host_unavailable") {
			t.Fatalf("%s: code=%d out=%q err=%q", action, code, &out, &errout)
		}
	}
}
