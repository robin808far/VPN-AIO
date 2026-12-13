package controller

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

type fakeConfig struct{ writes int }

func (f *fakeConfig) GetConfig(context.Context) (store.ConfigRevision, error) {
	return store.ConfigRevision{SchemaVersion: 1, Revision: 1, Maintenance: true}, nil
}
func (f *fakeConfig) SetConfig(context.Context, store.ConfigRevision, uint64) error {
	f.writes++
	return nil
}

func TestConfigRequiresExplicitMaintenanceAndCanonicalETag(t *testing.T) {
	c := &fakeConfig{}
	h := &handler{options: Options{Config: c}}
	for _, tc := range []struct {
		body, match string
		want        int
	}{
		{`{"schemaVersion":1,"revision":2}`, `"1"`, 422},
		{`{"schemaVersion":1,"revision":2,"maintenance":null}`, `"1"`, 422},
		{`{"schemaVersion":1,"revision":2,"maintenance":false}`, `""1""`, 412},
		{`{"schemaVersion":1,"revision":2,"maintenance":false}`, `"01"`, 412},
		{`{"schemaVersion":1,"revision":2,"maintenance":false}`, `"1"`, 200},
	} {
		r := httptest.NewRequest("PUT", "/api/v1/config", strings.NewReader(tc.body))
		r.Header.Set("If-Match", tc.match)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.setConfig(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s %s: %d want %d", tc.body, tc.match, w.Code, tc.want)
		}
	}
	if c.writes != 1 {
		t.Fatalf("invalid config writes: %d", c.writes)
	}
}
