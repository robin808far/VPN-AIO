package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

// ArtifactPin is supplied by a trusted fixture operator. It is never inferred
// from the source being installed or accepted from an untrusted request.
type ArtifactPin struct {
	SourceFile    string
	Version       string
	SHA256        string
	APIMajor      int
	SchemaVersion int
}

type ArtifactTarget struct {
	Target   Target
	StateDir string
}

// ArtifactOptions is an immutable private Linux fixture inventory. All source
// and state paths are pre-existing children of ScopeRoot. No host install,
// archive extraction, downloads, process execution or schema migration occurs.
type ArtifactOptions struct {
	ScopeRoot string
	Pins      map[string]ArtifactPin // keyed by exact version
	Targets   map[string]ArtifactTarget
	MaxBytes  int64 // zero defaults to 256 MiB; larger values are rejected
}

// ArtifactReceipt describes only activation in the private fixture. Active is
// not runtime readiness or an operational/production installation claim.
type ArtifactReceipt struct {
	Format        int           `json:"format"`
	TargetID      string        `json:"targetId"`
	Role          contract.Role `json:"role"`
	ScopeRoot     string        `json:"scopeRoot"`
	StateDir      string        `json:"stateDir"`
	UID           uint32        `json:"uid"`
	Version       string        `json:"version"`
	SHA256        string        `json:"sha256"`
	APIMajor      int           `json:"apiMajor"`
	SchemaVersion int           `json:"schemaVersion"`
	Path          string        `json:"path"`
	Bytes         int64         `json:"bytes"`
	Active        bool          `json:"active"`
}

var ErrArtifactUnavailable = errors.New("lifecycle_unavailable: private artifact fixtures require Linux")

type artifactBackend interface {
	validate(Target, Action) error
	validateRequest(Target, Request) error
	execute(context.Context, Target, Request) error
	observe(context.Context, Target) (string, error)
	activated(context.Context, Target) (string, ArtifactReceipt, error)
	shutdown(context.Context) error
}

type ArtifactManager struct{ backend artifactBackend }

const artifactMaxBytes int64 = 256 << 20
const artifactDirectory = ".smartdns-artifacts"

// Validate checks the portable contract only. Construction additionally checks
// actual Linux file ownership, path components, content pins and runtime locks.
func (o ArtifactOptions) Validate() error {
	if !artifactCleanPath(o.ScopeRoot) || o.MaxBytes < 0 || o.MaxBytes > artifactMaxBytes || len(o.Pins) == 0 || len(o.Pins) > 100 || len(o.Targets) == 0 || len(o.Targets) > 100 {
		return errors.New("invalid bounded artifact fixture inventory")
	}
	managed := filepath.Join(o.ScopeRoot, artifactDirectory)
	for version, p := range o.Pins {
		pin, err := hex.DecodeString(p.SHA256)
		if version != p.Version || !contract.ValidReference(version) || len(version) > 64 || err != nil || len(pin) != sha256.Size || strings.ToLower(p.SHA256) != p.SHA256 || p.APIMajor != 1 || p.SchemaVersion != 1 || !artifactChild(o.ScopeRoot, p.SourceFile) || artifactWithin(managed, p.SourceFile) {
			return errors.New("exact local source/version/SHA256/API1/schema1 pin required")
		}
	}
	for id, a := range o.Targets {
		if id != a.Target.ID || !contract.ValidID(id) || !a.Target.Role.Valid() || !a.Target.Local || !a.Target.Owned || !artifactChild(o.ScopeRoot, a.StateDir) || artifactWithin(managed, a.StateDir) || artifactWithin(a.StateDir, managed) {
			return errors.New("invalid or unowned artifact state inventory")
		}
		for otherID, other := range o.Targets {
			if id != otherID && (artifactWithin(a.StateDir, other.StateDir) || artifactWithin(other.StateDir, a.StateDir)) {
				return errors.New("artifact targets require distinct nonoverlapping runtime states")
			}
		}
		for _, pin := range o.Pins {
			if artifactWithin(a.StateDir, pin.SourceFile) {
				return errors.New("artifact sources must be separate from runtime states")
			}
		}
	}
	return nil
}

func artifactCleanPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path
}

func artifactWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func artifactChild(root, path string) bool {
	return artifactCleanPath(path) && path != root && artifactWithin(root, path)
}

func NewArtifactManager(o ArtifactOptions) (*ArtifactManager, error) {
	b, err := newArtifactBackend(o)
	if err != nil {
		return nil, err
	}
	return &ArtifactManager{backend: b}, nil
}

func (m *ArtifactManager) Validate(t Target, a Action) error {
	if m == nil || m.backend == nil {
		return ErrArtifactUnavailable
	}
	return m.backend.validate(t, a)
}

func (m *ArtifactManager) ValidateRequest(t Target, r Request) error {
	if m == nil || m.backend == nil {
		return ErrArtifactUnavailable
	}
	return m.backend.validateRequest(t, r)
}

// Execute cannot guess an artifact. Use Broker.Run with Request.Artifact or
// ExecuteRequest so the exact trusted pin is validated before every effect.
func (m *ArtifactManager) Execute(context.Context, Target, Action) error {
	return errors.New("artifact request pin required")
}

func (m *ArtifactManager) ExecuteRequest(ctx context.Context, t Target, r Request) error {
	if m == nil || m.backend == nil {
		return ErrArtifactUnavailable
	}
	return m.backend.execute(ctx, t, r)
}

func (m *ArtifactManager) Observe(ctx context.Context, t Target) (string, error) {
	if m == nil || m.backend == nil {
		return "unknown", ErrArtifactUnavailable
	}
	return m.backend.observe(ctx, t)
}

// ActivatedArtifact rechecks the receipt and the actual staged bytes against
// the trusted inventory. Shutdown releases runtime ownership before another
// manager can start the returned artifact using its own matching digest pin.
func (m *ArtifactManager) ActivatedArtifact(ctx context.Context, t Target) (string, ArtifactReceipt, error) {
	if m == nil || m.backend == nil {
		return "", ArtifactReceipt{}, ErrArtifactUnavailable
	}
	return m.backend.activated(ctx, t)
}

// Shutdown releases lifetime scope/runtime locks only after in-flight calls
// finish. A cancelled shutdown retains ownership and may be retried.
func (m *ArtifactManager) Shutdown(ctx context.Context) error {
	if m == nil || m.backend == nil {
		return ErrArtifactUnavailable
	}
	return m.backend.shutdown(ctx)
}
