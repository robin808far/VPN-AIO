// Package controller exposes only management API v1, never a DNS/relay listener.
package controller

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/identity"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

type Repository interface {
	ListNodes(context.Context, int) ([]contract.Node, error)
	CreateNode(context.Context, contract.Node) error
	GetNode(context.Context, string) (contract.Node, error)
	UpdateNode(context.Context, contract.Node, uint64) error
}
type ConfigStore interface {
	GetConfig(context.Context) (store.ConfigRevision, error)
	SetConfig(context.Context, store.ConfigRevision, uint64) error
}
type JobStore interface {
	GetOperation(context.Context, string) (contract.Operation, error)
}

// PeerCredentials checks the current persisted credential at request admission.
// The exact ErrNotFound sentinel permits an already verified, allowlisted bootstrap identity;
// ErrPeerDenied denies it, and every other error makes management unavailable.
type PeerCredentials interface {
	AuthorizePeer(context.Context, *x509.Certificate) error
}

type Options struct {
	Role            contract.Role
	Version         string
	AllowedPeers    []string
	Repository      Repository
	Config          ConfigStore
	Jobs            JobStore
	PeerCredentials PeerCredentials
}

type handler struct {
	options Options
	peers   map[string]bool
	mux     *http.ServeMux
}

func New(o Options) http.Handler {
	h := &handler{options: o, peers: map[string]bool{}, mux: http.NewServeMux()}
	for _, peer := range o.AllowedPeers {
		if contract.ValidID(peer) {
			h.peers[peer] = true
		}
	}
	h.mux.HandleFunc("GET /api/v1/status", h.status)
	h.mux.HandleFunc("GET /api/v1/capabilities", h.capabilities)
	h.mux.HandleFunc("GET /api/v1/nodes", h.listNodes)
	h.mux.HandleFunc("POST /api/v1/nodes", h.createNode)
	h.mux.HandleFunc("GET /api/v1/nodes/{id}", h.getNode)
	h.mux.HandleFunc("PUT /api/v1/nodes/{id}", h.updateNode)
	h.mux.HandleFunc("GET /api/v1/config", h.getConfig)
	h.mux.HandleFunc("PUT /api/v1/config", h.setConfig)
	h.mux.HandleFunc("GET /api/v1/jobs/{id}", h.getJob)
	return h
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path == "/healthz" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]string{"control": "alive", "data": "not_available"})
		return
	}
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 || !currentVerifiedChain(r.TLS.VerifiedChains, time.Now()) {
		h.fail(w, http.StatusUnauthorized, "identity_required", "verified client identity required")
		return
	}
	id, err := identity.FromCertificate(r.TLS.PeerCertificates[0])
	if err != nil || id.Role != contract.RoleController || !h.peers[id.NodeID] {
		h.fail(w, http.StatusForbidden, "scope_denied", "client identity is outside management scope")
		return
	}
	// A nil registry retains the original bootstrap-only Options contract.
	// Production callers must supply their store even before the first enrollment.
	if h.options.PeerCredentials != nil {
		err = h.options.PeerCredentials.AuthorizePeer(r.Context(), r.TLS.PeerCertificates[0])
		switch {
		case errors.Is(err, store.ErrPeerDenied):
			h.fail(w, http.StatusForbidden, "scope_denied", "client identity is outside management scope")
			return
		case err != nil && err != store.ErrNotFound:
			h.fail(w, http.StatusServiceUnavailable, "storage_unavailable", "credential verification unavailable")
			return
		}
	}
	if !h.options.Role.Valid() {
		h.fail(w, http.StatusServiceUnavailable, "not_ready", "management is unavailable")
		return
	}
	h.mux.ServeHTTP(w, r)
}

// TLS verifies chains at handshake time. Keep-alive requests must still have
// one complete verified chain within its validity interval, including the root.
func currentVerifiedChain(chains [][]*x509.Certificate, now time.Time) bool {
	for _, chain := range chains {
		if len(chain) == 0 {
			continue
		}
		current := true
		for _, cert := range chain {
			if cert == nil || now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
				current = false
				break
			}
		}
		if current {
			return true
		}
	}
	return false
}

func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	s := contract.FoundationStatus(h.options.Role, h.options.Version)
	s.Capabilities.NodeInventory = h.options.Role == contract.RoleController && h.options.Repository != nil
	writeJSON(w, http.StatusOK, s)
}
func (h *handler) capabilities(w http.ResponseWriter, r *http.Request) {
	s := contract.FoundationStatus(h.options.Role, h.options.Version)
	s.Capabilities.NodeInventory = h.options.Role == contract.RoleController && h.options.Repository != nil
	writeJSON(w, http.StatusOK, s.Capabilities)
}
func (h *handler) inventory(w http.ResponseWriter) bool {
	if h.options.Role != contract.RoleController || h.options.Repository == nil {
		h.fail(w, http.StatusServiceUnavailable, "inventory_unavailable", "node inventory is unavailable on this role")
		return false
	}
	return true
}
func (h *handler) listNodes(w http.ResponseWriter, r *http.Request) {
	if !h.inventory(w) {
		return
	}
	limit := 100
	if value := r.URL.Query().Get("limit"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 100 {
			h.fail(w, 400, "invalid_limit", "limit must be between 1 and 100")
			return
		}
		limit = n
	}
	nodes, err := h.options.Repository.ListNodes(r.Context(), limit)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, 200, nodes)
}
func (h *handler) createNode(w http.ResponseWriter, r *http.Request) {
	if !h.inventory(w) {
		return
	}
	var n contract.Node
	if !h.decode(w, r, &n) {
		return
	}
	if n.Validate() != nil || n.Revision != 1 {
		h.fail(w, 422, "invalid_node", "invalid node or initial revision")
		return
	}
	if err := h.options.Repository.CreateNode(r.Context(), n); err != nil {
		h.storeError(w, err)
		return
	}
	w.Header().Set("ETag", `"1"`)
	writeJSON(w, http.StatusCreated, n)
}
func (h *handler) getNode(w http.ResponseWriter, r *http.Request) {
	if !h.inventory(w) {
		return
	}
	id := r.PathValue("id")
	if !contract.ValidID(id) {
		h.fail(w, 404, "not_found", "node not found")
		return
	}
	n, err := h.options.Repository.GetNode(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	w.Header().Set("ETag", etag(n.Revision))
	writeJSON(w, 200, n)
}
func (h *handler) updateNode(w http.ResponseWriter, r *http.Request) {
	if !h.inventory(w) {
		return
	}
	rev, ok := h.precondition(w, r)
	if !ok {
		return
	}
	var n contract.Node
	if !h.decode(w, r, &n) {
		return
	}
	if n.ID != r.PathValue("id") || n.Validate() != nil || rev >= 1<<53-1 || n.Revision != rev+1 {
		h.fail(w, 422, "invalid_node", "invalid node identity or next revision")
		return
	}
	if err := h.options.Repository.UpdateNode(r.Context(), n, rev); err != nil {
		if errors.Is(err, store.ErrConflict) {
			h.fail(w, 412, "revision_conflict", "node revision changed")
		} else {
			h.storeError(w, err)
		}
		return
	}
	w.Header().Set("ETag", etag(n.Revision))
	writeJSON(w, 200, n)
}
func (h *handler) getConfig(w http.ResponseWriter, r *http.Request) {
	if h.options.Config == nil {
		h.fail(w, 503, "config_unavailable", "configuration unavailable")
		return
	}
	c, err := h.options.Config.GetConfig(r.Context())
	if err != nil {
		h.storeError(w, err)
		return
	}
	w.Header().Set("ETag", etag(c.Revision))
	writeJSON(w, 200, c)
}
func (h *handler) setConfig(w http.ResponseWriter, r *http.Request) {
	if h.options.Config == nil {
		h.fail(w, 503, "config_unavailable", "configuration unavailable")
		return
	}
	rev, ok := h.precondition(w, r)
	if !ok {
		return
	}
	var input struct {
		SchemaVersion int    `json:"schemaVersion"`
		Revision      uint64 `json:"revision"`
		Maintenance   *bool  `json:"maintenance"`
	}
	if !h.decode(w, r, &input) {
		return
	}
	if input.SchemaVersion != 1 || rev >= 1<<53-1 || input.Revision != rev+1 || input.Maintenance == nil {
		h.fail(w, 422, "invalid_config", "invalid schema or next revision")
		return
	}
	c := store.ConfigRevision{SchemaVersion: input.SchemaVersion, Revision: input.Revision, Maintenance: *input.Maintenance}
	if err := h.options.Config.SetConfig(r.Context(), c, rev); err != nil {
		if errors.Is(err, store.ErrConflict) {
			h.fail(w, 412, "revision_conflict", "configuration revision changed")
		} else {
			h.storeError(w, err)
		}
		return
	}
	w.Header().Set("ETag", etag(c.Revision))
	writeJSON(w, 200, c)
}
func (h *handler) getJob(w http.ResponseWriter, r *http.Request) {
	if h.options.Jobs == nil {
		h.fail(w, 503, "jobs_unavailable", "operation journal unavailable")
		return
	}
	id := r.PathValue("id")
	if !contract.ValidID(id) {
		h.fail(w, 404, "not_found", "operation not found")
		return
	}
	op, err := h.options.Jobs.GetOperation(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, 200, op)
}
func (h *handler) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		h.fail(w, 415, "content_type", "application/json required")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, contract.MaxJSONBytes)
	if err := contract.DecodeJSON(r.Body, dst); err != nil {
		h.fail(w, 400, "invalid_json", "invalid or oversized JSON object")
		return false
	}
	return true
}
func (h *handler) precondition(w http.ResponseWriter, r *http.Request) (uint64, bool) {
	value := r.Header.Get("If-Match")
	if value == "" {
		h.fail(w, 428, "precondition_required", "If-Match required")
		return 0, false
	}
	if !strings.HasPrefix(value, `"`) || !strings.HasSuffix(value, `"`) {
		h.fail(w, 412, "revision_conflict", "invalid revision")
		return 0, false
	}
	n, err := strconv.ParseUint(strings.Trim(value, `"`), 10, 64)
	if err != nil || n == 0 || n > 1<<53-1 || value != etag(n) {
		h.fail(w, 412, "revision_conflict", "invalid revision")
		return 0, false
	}
	return n, true
}
func (h *handler) storeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		h.fail(w, 404, "not_found", "resource not found")
	case errors.Is(err, store.ErrConflict):
		h.fail(w, 409, "conflict", "resource conflict")
	default:
		h.fail(w, 503, "storage_unavailable", "storage operation unavailable")
	}
}
func (h *handler) fail(w http.ResponseWriter, status int, code, message string) {
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		writeJSON(w, 503, contract.APIError{Code: "unavailable", Message: "service unavailable"})
		return
	}
	writeJSON(w, status, contract.APIError{Code: code, Message: message, RequestID: hex.EncodeToString(id[:])})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func etag(rev uint64) string { return `"` + strconv.FormatUint(rev, 10) + `"` }
