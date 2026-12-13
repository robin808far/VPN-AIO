package controller

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func TestNodeJSONAliasesRejectedBeforeWrite(t *testing.T) {
	canonical := `{"id":"d8229940-1234-4234-9234-123456789abc","role":"relay","name":"Relay","endpoint":"https://relay.example.test","trustRef":"relay-ca","revision":1}`
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"canonical", canonical, 201},
		{"alias_alone", strings.Replace(canonical, `"name"`, `"Name"`, 1), 400},
		{"canonical_then_alias", strings.Replace(canonical, `"name":"Relay"`, `"name":"Relay","NAME":"Override"`, 1), 400},
		{"alias_then_canonical", strings.Replace(canonical, `"name":"Relay"`, `"NAME":"Override","name":"Relay"`, 1), 400},
		{"mixed_case_tag_alias", strings.Replace(canonical, `"trustRef"`, `"TrustRef"`, 1), 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeRepository{}
			h := &handler{options: Options{Role: contract.RoleController, Repository: repo}}
			req := httptest.NewRequest("POST", "/api/v1/nodes", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.createNode(w, req)
			wantWrites := 0
			if tc.want == 201 {
				wantWrites = 1
			}
			if w.Code != tc.want || repo.calls != wantWrites {
				t.Fatalf("status=%d want=%d repository calls=%d want=%d", w.Code, tc.want, repo.calls, wantWrites)
			}
		})
	}
}

func TestConfigJSONAliasesRejectedBeforeWrite(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"canonical", `{"schemaVersion":1,"revision":2,"maintenance":false}`, 200},
		{"alias_alone", `{"schemaVersion":1,"revision":2,"Maintenance":false}`, 400},
		{"canonical_then_alias", `{"schemaVersion":1,"revision":2,"maintenance":true,"MAINTENANCE":false}`, 400},
		{"alias_then_canonical", `{"schemaVersion":1,"revision":2,"MAINTENANCE":true,"maintenance":false}`, 400},
		{"schema_alias", `{"SchemaVersion":1,"revision":2,"maintenance":false}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := &fakeConfig{}
			h := &handler{options: Options{Config: config}}
			req := httptest.NewRequest("PUT", "/api/v1/config", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("If-Match", `"1"`)
			w := httptest.NewRecorder()
			h.setConfig(w, req)
			wantWrites := 0
			if tc.want == 200 {
				wantWrites = 1
			}
			if w.Code != tc.want || config.writes != wantWrites {
				t.Fatalf("status=%d want=%d config writes=%d want=%d", w.Code, tc.want, config.writes, wantWrites)
			}
		})
	}
}
