package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

const artifactRequestID = "a8229940-1234-4234-9234-123456789abc"

func artifactRequestJSON(t *testing.T, version, digest string) Request {
	t.Helper()
	var r Request
	body := `{"targetId":"` + artifactRequestID + `","action":"install","artifact":{"version":"` + version + `","sha256":"` + digest + `"}}`
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func artifactRequestTarget() Target {
	return Target{ID: artifactRequestID, Role: contract.RoleRelay, Owned: true, Local: true}
}

type artifactRequestManager struct {
	legacy, effects, validations int
	reject                       bool
	fail                         bool
	observeFail                  bool
}

func (m *artifactRequestManager) Validate(Target, Action) error { return nil }
func (m *artifactRequestManager) Execute(context.Context, Target, Action) error {
	m.legacy++
	return nil
}
func (m *artifactRequestManager) Observe(context.Context, Target) (string, error) {
	if m.observeFail {
		return "unknown", errors.New("artifact receipt unavailable")
	}
	return "installed", nil
}
func (m *artifactRequestManager) ValidateRequest(_ Target, r Request) error {
	m.validations++
	body, _ := json.Marshal(r)
	if m.reject || !strings.Contains(string(body), `"artifact":`) {
		return errors.New("untrusted artifact request")
	}
	return nil
}
func (m *artifactRequestManager) ExecuteRequest(context.Context, Target, Request) error {
	m.effects++
	if m.fail {
		return errors.New("partial artifact effect")
	}
	return nil
}

func TestArtifactRequestRequiresAwareManagerBeforeJournal(t *testing.T) {
	m, j := &fakeManager{}, &memoryJournal{}
	target := artifactRequestTarget()
	b := fixtureBroker(j, m, map[string]Target{target.ID: target})
	_, err := b.Run(t.Context(), "artifact-key-123456", "operator", artifactRequestJSON(t, "v1", strings.Repeat("a", 64)))
	if err == nil || j.key != "" || m.calls != 0 {
		t.Fatalf("artifact fell through to legacy manager: err=%v journal=%q effects=%d", err, j.key, m.calls)
	}
}

func TestArtifactRequestValidationPrecedesJournal(t *testing.T) {
	m, j := &artifactRequestManager{reject: true}, &memoryJournal{}
	target := artifactRequestTarget()
	b := fixtureBroker(j, m, map[string]Target{target.ID: target})
	_, err := b.Run(t.Context(), "artifact-key-123456", "operator", artifactRequestJSON(t, "v1", strings.Repeat("a", 64)))
	if err == nil || j.key != "" || m.effects != 0 || m.legacy != 0 || m.validations != 1 {
		t.Fatalf("untrusted pin journaled/executed: err=%v journal=%q manager=%+v", err, j.key, m)
	}
}

func TestArtifactRequestBodyMismatchDoesNotReplay(t *testing.T) {
	for _, change := range []struct{ version, digest string }{{"v2", strings.Repeat("a", 64)}, {"v1", strings.Repeat("b", 64)}} {
		t.Run(change.version+change.digest[:1], func(t *testing.T) {
			m, j := &artifactRequestManager{}, &memoryJournal{}
			target := artifactRequestTarget()
			b := fixtureBroker(j, m, map[string]Target{target.ID: target})
			r := artifactRequestJSON(t, "v1", strings.Repeat("a", 64))
			first, err := b.Run(t.Context(), "artifact-key-123456", "operator", r)
			if err != nil || first.State != "succeeded" {
				t.Fatalf("first request: %+v %v", first, err)
			}
			same, err := b.Run(t.Context(), "artifact-key-123456", "operator", r)
			if err != nil || same.ID != first.ID {
				t.Fatalf("duplicate: %+v %v", same, err)
			}
			_, err = b.Run(t.Context(), "artifact-key-123456", "operator", artifactRequestJSON(t, change.version, change.digest))
			if err == nil || m.effects != 1 || m.legacy != 0 {
				t.Fatalf("body mismatch lost or legacy fallback used: err=%v manager=%+v", err, m)
			}
		})
	}
}

func TestArtifactRequestEffectErrorIsUnknownAndReturned(t *testing.T) {
	m := &artifactRequestManager{fail: true}
	target := artifactRequestTarget()
	b := fixtureBroker(&memoryJournal{}, m, map[string]Target{target.ID: target})
	op, err := b.Run(t.Context(), "artifact-key-123456", "operator", artifactRequestJSON(t, "v1", strings.Repeat("a", 64)))
	if err == nil || op.State != "unknown" || m.effects != 1 || m.legacy != 0 {
		t.Fatalf("partial effect reported success: %+v err=%v manager=%+v", op, err, m)
	}
}

func TestArtifactRequestAbsentPreservesLegacyDigest(t *testing.T) {
	target := artifactRequestTarget()
	j := &memoryJournal{}
	b := fixtureBroker(j, &fakeManager{}, map[string]Target{target.ID: target})
	op, err := b.Run(t.Context(), "legacy-key-12345678", "operator", Request{TargetID: target.ID, Action: Stop})
	body := `{"targetId":"` + target.ID + `","action":"stop"}`
	digest := sha256.Sum256([]byte(body))
	if err != nil || op.BodyDigest != hex.EncodeToString(digest[:]) {
		t.Fatalf("legacy body digest changed: %+v %v", op, err)
	}
}

func TestArtifactRequestObservationErrorIsReturned(t *testing.T) {
	m := &artifactRequestManager{observeFail: true}
	target := artifactRequestTarget()
	b := fixtureBroker(&memoryJournal{}, m, map[string]Target{target.ID: target})
	op, err := b.Run(t.Context(), "artifact-key-123456", "operator", artifactRequestJSON(t, "v1", strings.Repeat("a", 64)))
	if err == nil || op.State != "unknown" || m.effects != 1 {
		t.Fatalf("missing receipt error lost: %+v %v", op, err)
	}
}

type artifactCopyManager struct {
	artifactRequestManager
	caller *ArtifactRequest
	pin    ArtifactRequest
	got    ArtifactRequest
}

func (m *artifactCopyManager) ValidateRequest(_ Target, r Request) error {
	*m.caller = ArtifactRequest{Version: "caller-mutated", SHA256: strings.Repeat("b", 64)}
	if r.Artifact == nil || *r.Artifact != m.pin {
		return errors.New("caller mutation changed validated request")
	}
	*r.Artifact = ArtifactRequest{Version: "validator-mutated", SHA256: strings.Repeat("c", 64)}
	return nil
}

func (m *artifactCopyManager) ExecuteRequest(_ context.Context, _ Target, r Request) error {
	m.got = *r.Artifact
	return nil
}

func TestArtifactRequestCopiedBeforeValidationAndDigest(t *testing.T) {
	r := artifactRequestJSON(t, "v1", strings.Repeat("a", 64))
	body, _ := json.Marshal(r)
	digest := sha256.Sum256(body)
	m := &artifactCopyManager{caller: r.Artifact, pin: *r.Artifact}
	target := artifactRequestTarget()
	b := fixtureBroker(&memoryJournal{}, m, map[string]Target{target.ID: target})
	op, err := b.Run(t.Context(), "artifact-key-123456", "operator", r)
	if err != nil || m.got != m.pin || op.BodyDigest != hex.EncodeToString(digest[:]) {
		t.Fatalf("validation/hash/effect pins drifted: %+v %+v %v", op, m, err)
	}
}
