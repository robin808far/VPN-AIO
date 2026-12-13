package cli

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/config"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
)

const statusTimeout = 5 * time.Second

func remoteStatus(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	// Flag errors can contain operator-supplied paths or values.
	flags.SetOutput(io.Discard)
	file := flags.String("file", "", "target bootstrap configuration")
	certFile := flags.String("client-cert", "", "Controller client certificate")
	keyFile := flags.String("client-key", "", "Controller client private key")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *file == "" ||
		!statusAbsolutePath(*certFile) || !statusAbsolutePath(*keyFile) {
		fmt.Fprintln(stderr, "status requires --file FILE --client-cert ABSOLUTE_CERT --client-key ABSOLUTE_KEY")
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	fail := func() int {
		fmt.Fprintln(stderr, "status_unavailable: verified remote management status could not be obtained")
		return 1
	}
	if ctx.Err() != nil {
		return fail()
	}
	cfg, err := config.Load(*file)
	if err != nil {
		return fail()
	}
	info, err := os.Lstat(*keyFile)
	if err != nil || !info.Mode().IsRegular() {
		return fail()
	}
	// Windows FileMode permission bits do not describe ACL protection. Preserve
	// the existing Unix private-key convention where those bits are meaningful.
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return fail()
	}
	cert, err := tls.LoadX509KeyPair(*certFile, *keyFile)
	if err != nil || len(cert.Certificate) == 0 {
		return fail()
	}
	roots := x509.NewCertPool()
	ca, err := os.ReadFile(cfg.CAFile)
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		return fail()
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return fail()
	}
	clientID, err := identity.FromCertificate(leaf)
	if err != nil || clientID.Role != contract.RoleController {
		return fail()
	}
	allowed := false
	for _, peer := range cfg.AllowedPeers {
		if peer == clientID.NodeID {
			allowed = true
			break
		}
	}
	if !allowed || identity.Verify(leaf, roots, clientID, time.Now()) != nil {
		return fail()
	}
	tlsConfig, err := identity.ClientTLS(cert, roots, identity.Identity{NodeID: cfg.NodeID, Role: cfg.Role})
	if err != nil || ctx.Err() != nil {
		return fail()
	}
	transport := &http.Transport{
		Proxy: nil, TLSClientConfig: tlsConfig, DisableKeepAlives: true,
		TLSHandshakeTimeout: statusTimeout, ResponseHeaderTimeout: statusTimeout,
		MaxResponseHeaderBytes: 16 << 10,
		DialContext:            (&net.Dialer{Timeout: statusTimeout}).DialContext,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: statusTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+cfg.Listen+"/api/v1/status", nil)
	if err != nil {
		return fail()
	}
	response, err := client.Do(request)
	if err != nil {
		return fail()
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fail()
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, contract.MaxJSONBytes+1))
	if err != nil || len(body) > contract.MaxJSONBytes {
		return fail()
	}
	var status contract.Status
	if contract.DecodeJSON(bytes.NewReader(body), &status) != nil || !statusComplete(body) ||
		status.APIMajor != 1 || status.SchemaVersion != 1 || status.Role != cfg.Role ||
		!statusVersionValid(status.Version) || status.ObservedAt.IsZero() ||
		status.Installation != "installed" || status.Runtime != "running" ||
		status.Health.Control != "ready" || status.Health.Data != "not_available" ||
		!status.Capabilities.Management || (status.Capabilities.NodeInventory && cfg.Role != contract.RoleController) ||
		status.Capabilities.Forwarding || status.Capabilities.RemoteLifecycle || ctx.Err() != nil {
		return fail()
	}
	// Nothing reaches stdout until TLS, the complete body and every field have
	// passed validation. These are remote claims, not host-installation or DNS tests.
	if err := json.NewEncoder(stdout).Encode(status); err != nil {
		return fail()
	}
	return 0
}

func statusAbsolutePath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path
}

func statusVersionValid(version string) bool {
	if len(version) == 0 || len(version) > 128 {
		return false
	}
	for _, char := range version {
		if char < '!' || char > '~' {
			return false
		}
	}
	return true
}

func statusComplete(body []byte) bool {
	// DecodeJSON rejects unknown/duplicate/aliased keys and incorrect values, but
	// Go's scalar zero values alone cannot distinguish omitted/null false fields.
	fields := statusFields(body, "apiMajor", "schemaVersion", "role", "version", "installation", "runtime", "observedAt", "health", "capabilities")
	return fields != nil && statusFields(fields["health"], "control", "data") != nil &&
		statusFields(fields["capabilities"], "management", "nodeInventory", "forwarding", "remoteLifecycle") != nil
}

func statusFields(body []byte, names ...string) map[string]json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || len(fields) != len(names) {
		return nil
	}
	for _, name := range names {
		value := bytes.TrimSpace(fields[name])
		if len(value) == 0 || bytes.Equal(value, []byte("null")) {
			return nil
		}
	}
	return fields
}
