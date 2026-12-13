package contract

import (
	"bytes"
	"testing"
)

func TestNodeIdentityAndEndpointValidation(t *testing.T) {
	valid := Node{ID: "a8229940-1234-4234-9234-123456789abc", Role: RoleRelay, Name: "Relay", Endpoint: "https://relay.example.test:8443", TrustRef: "relay-ca", Revision: 1}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Node){
		func(n *Node) { n.ID = "../exit" },
		func(n *Node) { n.Role = "tunnel" },
		func(n *Node) { n.Endpoint = "http://relay.example.test" },
		func(n *Node) { n.Endpoint = "https://user:pass@example.test" },
		func(n *Node) { n.Endpoint = "https://example.test/path" },
		func(n *Node) { n.TrustRef = "../key" },
		func(n *Node) { n.Revision = 1 << 53 },
		func(n *Node) { n.Endpoint = "https://relay.example.test:0" },
		func(n *Node) { n.Endpoint = "https://relay.example.test#" },
	} {
		n := valid
		mutate(&n)
		if n.Validate() == nil {
			t.Fatalf("invalid node admitted: %+v", n)
		}
	}
}

func TestStrictJSONRejectsUnknownDuplicateTrailingAndOversize(t *testing.T) {
	for _, raw := range []string{`{"name":"a","extra":true}`, `{"name":"a","name":"b"}`, `{"name":"a"} {}`, `null`} {
		var out struct {
			Name string `json:"name"`
		}
		if DecodeJSON(bytes.NewBufferString(raw), &out) == nil {
			t.Fatalf("admitted %s", raw)
		}
	}
	var out struct {
		Name string `json:"name"`
	}
	if DecodeJSON(bytes.NewReader(bytes.Repeat([]byte(" "), MaxJSONBytes+1)), &out) == nil {
		t.Fatal("unbounded JSON")
	}
	if err := DecodeJSON(bytes.NewBufferString(`{"name":"a"}`), &out); err != nil || out.Name != "a" {
		t.Fatalf("valid JSON: %v", err)
	}
}

func TestStatusContractDoesNotAdvertiseDataPlane(t *testing.T) {
	s := FoundationStatus(RoleExit, "0.0.0-dev")
	if s.Health.Data != "not_available" || s.Capabilities.Forwarding || s.APIMajor != 1 || s.Role != RoleExit {
		t.Fatalf("incorrect foundation status: %+v", s)
	}
}
