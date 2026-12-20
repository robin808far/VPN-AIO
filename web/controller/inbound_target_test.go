package controller

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/database/model"
)

func TestClearEmptyInboundNodeID(t *testing.T) {
	tests := []struct {
		name      string
		form      url.Values
		wantNil   bool
		wantValue int
	}{
		{
			name:    "empty local selector is local",
			form:    url.Values{"nodeId": {""}},
			wantNil: true,
		},
		{
			name:      "valid explicit node stays remote",
			form:      url.Values{"nodeId": {"17"}},
			wantValue: 17,
		},
		{
			name:      "invalid numeric node stays explicit for strict lookup",
			form:      url.Values{"nodeId": {"0"}},
			wantValue: 0,
		},
		{
			name:    "absent local field remains local",
			form:    url.Values{},
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := tt.form.Encode()
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(form))
			ctx.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if err := ctx.Request.ParseForm(); err != nil {
				t.Fatalf("ParseForm: %v", err)
			}
			inbound := &model.Inbound{}
			if err := ctx.ShouldBind(inbound); err != nil {
				t.Fatalf("ShouldBind: %v", err)
			}
			clearEmptyInboundNodeID(inbound, ctx.Request.PostForm)
			if (inbound.NodeID == nil) != tt.wantNil {
				t.Fatalf("NodeID nil=%v, want %v", inbound.NodeID == nil, tt.wantNil)
			}
			if !tt.wantNil && *inbound.NodeID != tt.wantValue {
				t.Fatalf("NodeID=%d, want %d", *inbound.NodeID, tt.wantValue)
			}
		})
	}
}
