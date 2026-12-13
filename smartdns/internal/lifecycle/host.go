package lifecycle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

const hostDocumentLimit = 64 << 10

var ErrHostUnavailable = errors.New("host_unavailable")
var ErrHostPlatform = errors.New("host_unavailable: native Linux required")

// HostInventory is an operator-owned immutable v1 launch contract. It contains
// paths and trusted pins, never key material, shell commands, units or PIDs.
type HostInventory struct {
	Format           int              `json:"format"`
	ScopeRoot        string           `json:"scopeRoot"`
	JournalDir       string           `json:"journalDir"`
	Executable       string           `json:"executable"`
	ExecutableSHA256 string           `json:"executableSHA256"`
	Credentials      HostCredentials  `json:"credentials"`
	Targets          []HostTarget     `json:"targets"`
	Artifact         *ArtifactReceipt `json:"artifact,omitempty"`
	StartTimeoutMS   int              `json:"startTimeoutMS,omitempty"`
	StopTimeoutMS    int              `json:"stopTimeoutMS,omitempty"`
	KillTimeoutMS    int              `json:"killTimeoutMS,omitempty"`
}

type HostCredentials struct {
	CertFile string `json:"certFile"`
	KeyFile  string `json:"keyFile"`
	CAFile   string `json:"caFile"`
}

type HostTarget struct {
	ID            string        `json:"id"`
	Role          contract.Role `json:"role"`
	BootstrapFile string        `json:"bootstrapFile"`
}

type HostRequest struct {
	Format          int    `json:"format"`
	InventorySHA256 string `json:"inventorySHA256"`
	Action          string `json:"action"`
	TargetID        string `json:"targetId"`
	RequestID       string `json:"requestId"`
}

// HostResult is an observation of this owner's retained child handles. A stopped
// child has control=stopped; unknown is never promoted to a successful operation.
type HostResult struct {
	Format          int             `json:"format"`
	InventorySHA256 string          `json:"inventorySHA256"`
	TargetID        string          `json:"targetId"`
	Role            contract.Role   `json:"role"`
	Runtime         string          `json:"runtime"`
	Health          contract.Health `json:"health"`
	ObservedAt      time.Time       `json:"observedAt"`
	OperationID     string          `json:"operationId"`
	Action          string          `json:"action"`
	State           string          `json:"state"`
	Error           string          `json:"error"`
}

func DecodeHostInventory(r io.Reader) (HostInventory, error) {
	var inventory HostInventory
	body, err := io.ReadAll(io.LimitReader(r, hostDocumentLimit+1))
	if err != nil || len(body) > hostDocumentLimit {
		return inventory, ErrHostUnavailable
	}
	if err := contract.DecodeJSON(bytes.NewReader(body), &inventory); err != nil {
		return inventory, ErrHostUnavailable
	}
	if err := inventory.validate(); err != nil {
		return HostInventory{}, err
	}
	return inventory, nil
}

func (i HostInventory) validate() error {
	pin, err := hex.DecodeString(i.ExecutableSHA256)
	if i.Format != 1 || !artifactCleanPath(i.ScopeRoot) || !artifactCleanPath(i.Executable) ||
		i.JournalDir != filepath.Join(i.ScopeRoot, "journal") || err != nil || len(pin) != sha256.Size ||
		strings.ToLower(i.ExecutableSHA256) != i.ExecutableSHA256 || len(i.Targets) != 1 {
		return ErrHostUnavailable
	}
	for _, p := range []string{i.Credentials.CertFile, i.Credentials.KeyFile, i.Credentials.CAFile} {
		if !artifactChild(i.ScopeRoot, p) || artifactWithin(i.JournalDir, p) {
			return ErrHostUnavailable
		}
	}
	for _, d := range []struct{ value, maximum int }{{i.StartTimeoutMS, 30000}, {i.StopTimeoutMS, 10000}, {i.KillTimeoutMS, 5000}} {
		if d.value < 0 || d.value > d.maximum {
			return ErrHostUnavailable
		}
	}
	seen := make(map[string]bool)
	files := make(map[string]bool)
	for _, target := range i.Targets {
		if !contract.ValidID(target.ID) || !target.Role.Valid() || seen[target.ID] || files[target.BootstrapFile] ||
			!artifactChild(i.ScopeRoot, target.BootstrapFile) || artifactWithin(i.JournalDir, target.BootstrapFile) {
			return ErrHostUnavailable
		}
		seen[target.ID], files[target.BootstrapFile] = true, true
	}
	return nil
}

func (i HostInventory) digest() string {
	body, _ := json.Marshal(i)
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:])
}

func (i HostInventory) target(id string) (Target, bool) {
	for _, t := range i.Targets {
		if t.ID == id {
			return Target{ID: t.ID, Role: t.Role, Owned: true, Local: true}, true
		}
	}
	return Target{}, false
}

func hostMutation(action string) bool {
	return action == "start" || action == "stop" || action == "restart"
}

func (i HostInventory) requestValid(r HostRequest) bool {
	_, exists := i.target(r.TargetID)
	return r.Format == 1 && r.InventorySHA256 == i.digest() && exists &&
		((hostMutation(r.Action) && contract.ValidID(r.RequestID)) ||
			((r.Action == "status" || r.Action == "health") && r.RequestID == ""))
}

func (i HostInventory) resultValid(request HostRequest, r HostResult) bool {
	t, ok := i.target(request.TargetID)
	if !ok || r.Format != 1 || r.InventorySHA256 != i.digest() || r.TargetID != t.ID || r.Role != t.Role ||
		r.Action != request.Action || r.ObservedAt.IsZero() || r.Health.Data != "not_available" {
		return false
	}
	if r.Runtime == "running" && r.Health.Control != "ready" || r.Runtime == "stopped" && r.Health.Control != "stopped" ||
		r.Runtime == "unknown" && r.Health.Control != "unknown" || r.Runtime != "running" && r.Runtime != "stopped" && r.Runtime != "unknown" {
		return false
	}
	switch r.Error {
	case "", "operation_unconfirmed", "deadline_exceeded", "cancelled", "observation_unavailable":
	default:
		return false
	}
	if !hostMutation(request.Action) {
		return r.State == "observed" && r.OperationID == ""
	}
	if r.State == "rejected" {
		return r.OperationID == "" && r.Error != ""
	}
	return contract.ValidID(r.OperationID) && (r.State == "succeeded" || r.State == "unknown" && r.Error != "")
}

// ServeHost explicitly owns ProcessManager+Broker until ctx is cancelled. It
// never starts a daemon at bootstrap, adopts a process, or replays an operation.
func ServeHost(ctx context.Context, file string, ready func()) error {
	return serveHost(ctx, file, ready)
}

// CallHost contacts an already-running owner only. Missing/stale endpoints never
// trigger ServeHost, journal opening, recovery, local execution or retries.
func CallHost(ctx context.Context, file, action, targetID, requestID string) (HostResult, error) {
	return callHost(ctx, file, action, targetID, requestID)
}
