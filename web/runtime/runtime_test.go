package runtime

import (
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"
)

func TestRuntimeForUsesLocalWithoutRemoteNodes(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "runtime.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}

	rt, err := RuntimeFor(nil)
	if err != nil {
		t.Fatalf("RuntimeFor(nil): %v", err)
	}
	if _, ok := rt.(*Local); !ok {
		t.Fatalf("RuntimeFor(nil) returned %T, want *Local", rt)
	}
	// An explicitly selected, missing node remains a strict remote lookup error.
	if _, err := RuntimeFor(intPointer(42)); err != service.ErrNodeNotFound {
		t.Fatalf("RuntimeFor(missing node) error = %v, want ErrNodeNotFound", err)
	}
}

func TestRuntimeForSelectsRegisteredRemoteNode(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "runtime.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	node := &model.Node{Name: "remote", Scheme: "http", Address: "127.0.0.1", Enabled: true, Token: "test-token"}
	if err := database.GetDB().Create(node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}
	local, err := RuntimeFor(nil)
	if err != nil {
		t.Fatalf("RuntimeFor(nil) with registered nodes: %v", err)
	}
	if _, ok := local.(*Local); !ok {
		t.Fatalf("RuntimeFor(nil) with registered nodes returned %T, want *Local", local)
	}

	rt, err := RuntimeFor(&node.Id)
	if err != nil {
		t.Fatalf("RuntimeFor(registered node): %v", err)
	}
	if remote, ok := rt.(*Remote); !ok || remote.node.Id != node.Id {
		t.Fatalf("RuntimeFor(registered node) returned %T, want Remote for id %d", rt, node.Id)
	}
	if err := database.GetDB().Delete(node).Error; err != nil {
		t.Fatalf("delete node: %v", err)
	}
	if _, err := RuntimeFor(&node.Id); err != service.ErrNodeNotFound {
		t.Fatalf("RuntimeFor(deleted node) error = %v, want ErrNodeNotFound", err)
	}
}

func intPointer(value int) *int { return &value }
