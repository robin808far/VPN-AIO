package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/robin808far/VPN-AIO/smartdns/internal/cli"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
)

func TestBuildWithoutPanelOrTunnel(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(mod, []byte("replace ")) || bytes.Contains(mod, []byte("3x-ui")) {
		t.Fatal("root module dependency")
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			value, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if strings.Contains(value, "tunnel") || strings.Contains(value, "frp") || strings.Contains(value, "gost") || strings.Contains(value, "3x-ui") {
				t.Errorf("forbidden import %s in %s", value, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStatusAndCLIContract(t *testing.T) {
	for _, role := range []contract.Role{contract.RoleController, contract.RoleRelay, contract.RoleExit} {
		b, err := json.Marshal(contract.FoundationStatus(role, "test"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(b, []byte(`"data":"not_available"`)) || bytes.Contains(b, []byte(`"forwarding":true`)) {
			t.Fatalf("false data health: %s", b)
		}
	}
	var out, errout bytes.Buffer
	if cli.Run(context.Background(), []string{"version"}, &out, &errout) != 0 {
		t.Fatal(errout.String())
	}
}
