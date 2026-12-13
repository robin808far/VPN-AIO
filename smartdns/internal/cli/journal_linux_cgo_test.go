//go:build linux && cgo

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

func TestNativeCLIReadsBrokerJournalWithoutRecovery(t *testing.T) {
	dir := t.TempDir()
	j, err := store.OpenJournal(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	op := contract.Operation{ID: "a8229940-1234-4234-9234-123456789abc", TargetID: "b8229940-1234-4234-9234-123456789abc", Actor: "local:operator", Action: "stop", State: "queued", BodyDigest: strings.Repeat("a", 64), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if _, _, err := j.AcceptOperation(t.Context(), "native-cli-readback-key", op); err != nil {
		j.Close()
		t.Fatal(err)
	}
	args := []string{"journal", "get", "--dir", dir, "--id", op.ID}
	var out, stderr bytes.Buffer
	if code := Run(context.Background(), args, &out, &stderr); code != 3 || out.Len() != 0 {
		j.Close()
		t.Fatalf("readback shared a live owner: %d %s %s", code, &out, &stderr)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(context.Background(), args, &out, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("existing broker readback: %d %s %s", code, &out, &stderr)
	}
	var got contract.Operation
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.ID != op.ID || got.State != "queued" {
		t.Fatalf("pending operation recovered or lost: %+v %v", got, err)
	}
}
