package lifecycle

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func artifactPortableOptions(t *testing.T) ArtifactOptions {
	t.Helper()
	root := t.TempDir()
	target := artifactRequestTarget()
	return ArtifactOptions{
		ScopeRoot: root,
		Pins:      map[string]ArtifactPin{"v1": {SourceFile: filepath.Join(root, "source-v1"), Version: "v1", SHA256: strings.Repeat("a", 64), APIMajor: 1, SchemaVersion: 1}},
		Targets:   map[string]ArtifactTarget{target.ID: {Target: target, StateDir: filepath.Join(root, "state")}},
		MaxBytes:  4096,
	}
}

func TestArtifactOptionsRequireExactTrustedInventory(t *testing.T) {
	if err := artifactPortableOptions(t).Validate(); err != nil {
		t.Fatalf("valid private inventory rejected: %v", err)
	}
	for name, mutate := range map[string]func(*ArtifactOptions){
		"relative scope":      func(o *ArtifactOptions) { o.ScopeRoot = "." },
		"empty inventory":     func(o *ArtifactOptions) { o.Targets = nil },
		"missing pins":        func(o *ArtifactOptions) { o.Pins = nil },
		"unbounded bytes":     func(o *ArtifactOptions) { o.MaxBytes = 1 << 40 },
		"negative bytes":      func(o *ArtifactOptions) { o.MaxBytes = -1 },
		"missing digest":      func(o *ArtifactOptions) { p := o.Pins["v1"]; p.SHA256 = ""; o.Pins["v1"] = p },
		"noncanonical digest": func(o *ArtifactOptions) { p := o.Pins["v1"]; p.SHA256 = strings.Repeat("A", 64); o.Pins["v1"] = p },
		"source outside scope": func(o *ArtifactOptions) {
			p := o.Pins["v1"]
			p.SourceFile = filepath.Join(filepath.Dir(o.ScopeRoot), "foreign")
			o.Pins["v1"] = p
		},
		"URL source": func(o *ArtifactOptions) {
			p := o.Pins["v1"]
			p.SourceFile = "https://example.invalid/binary"
			o.Pins["v1"] = p
		},
		"version path":        func(o *ArtifactOptions) { p := o.Pins["v1"]; p.Version = "../v1"; o.Pins["v1"] = p },
		"version alias":       func(o *ArtifactOptions) { p := o.Pins["v1"]; p.Version = "v2"; o.Pins["v1"] = p },
		"incompatible API":    func(o *ArtifactOptions) { p := o.Pins["v1"]; p.APIMajor = 2; o.Pins["v1"] = p },
		"incompatible schema": func(o *ArtifactOptions) { p := o.Pins["v1"]; p.SchemaVersion = 2; o.Pins["v1"] = p },
		"foreign target": func(o *ArtifactOptions) {
			p := o.Targets[artifactRequestID]
			p.Target.Owned = false
			o.Targets[artifactRequestID] = p
		},
		"remote target": func(o *ArtifactOptions) {
			p := o.Targets[artifactRequestID]
			p.Target.Local = false
			o.Targets[artifactRequestID] = p
		},
		"state outside scope": func(o *ArtifactOptions) {
			p := o.Targets[artifactRequestID]
			p.StateDir = filepath.Dir(o.ScopeRoot)
			o.Targets[artifactRequestID] = p
		},
		"state under managed files": func(o *ArtifactOptions) {
			p := o.Targets[artifactRequestID]
			p.StateDir = filepath.Join(o.ScopeRoot, ".smartdns-artifacts", "state")
			o.Targets[artifactRequestID] = p
		},
		"source under state": func(o *ArtifactOptions) {
			p := o.Pins["v1"]
			p.SourceFile = filepath.Join(o.Targets[artifactRequestID].StateDir, "source")
			o.Pins["v1"] = p
		},
		"state alias": func(o *ArtifactOptions) {
			p := o.Targets[artifactRequestID]
			p.Target.ID = "b8229940-1234-4234-9234-123456789abc"
			o.Targets[p.Target.ID] = p
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := artifactPortableOptions(t)
			mutate(&o)
			if err := o.Validate(); err == nil {
				t.Fatal("unsafe artifact inventory accepted")
			}
		})
	}
}

func TestArtifactManagerZeroValueFailsClosed(t *testing.T) {
	m := &ArtifactManager{}
	target := artifactRequestTarget()
	if m.Validate(target, Install) == nil || m.ValidateRequest(target, Request{TargetID: target.ID, Action: Install}) == nil || m.Execute(context.Background(), target, Install) == nil || m.ExecuteRequest(context.Background(), target, Request{TargetID: target.ID, Action: Install}) == nil {
		t.Fatal("zero value artifact manager admitted an effect")
	}
	if state, err := m.Observe(context.Background(), target); err == nil || state != "unknown" {
		t.Fatalf("zero value observation: %s %v", state, err)
	}
	if path, _, err := m.ActivatedArtifact(context.Background(), target); err == nil || path != "" {
		t.Fatalf("zero value artifact path: %q %v", path, err)
	}
}
