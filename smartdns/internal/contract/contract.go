// Package contract defines the independent SmartDNS management API v1.
package contract

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const MaxJSONBytes = 1 << 20

type Role string

const (
	RoleController Role = "controller"
	RoleRelay      Role = "relay"
	RoleExit       Role = "exit"
)

func (r Role) Valid() bool { return r == RoleController || r == RoleRelay || r == RoleExit }

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
var referencePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func ValidID(id string) bool { return uuidPattern.MatchString(id) }
func ValidReference(ref string) bool {
	return referencePattern.MatchString(ref) && ref != "." && ref != ".."
}

type Node struct {
	ID       string `json:"id"`
	Role     Role   `json:"role"`
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	TrustRef string `json:"trustRef"`
	Revision uint64 `json:"revision"`
}

func (n Node) Validate() error {
	if !ValidID(n.ID) || (n.Role != RoleRelay && n.Role != RoleExit) || strings.TrimSpace(n.Name) == "" || len(n.Name) > 128 || !ValidReference(n.TrustRef) || n.Revision == 0 || n.Revision > 1<<53-1 {
		return errors.New("invalid node identity, role, name, trust reference or revision")
	}
	return ValidateEndpoint(n.Endpoint)
}

func ValidateEndpoint(value string) error {
	u, err := url.Parse(value)
	if err != nil || len(value) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(value, "#") || u.Opaque != "" || (u.Path != "" && u.Path != "/") {
		return errors.New("management endpoint must be an HTTPS authority without credentials, query or path")
	}
	if u.Port() != "" {
		p, err := strconv.Atoi(u.Port())
		if err != nil || p < 1 || p > 65535 {
			return errors.New("invalid management port")
		}
	}
	return nil
}

type Capabilities struct {
	Management      bool `json:"management"`
	NodeInventory   bool `json:"nodeInventory"`
	Forwarding      bool `json:"forwarding"`
	RemoteLifecycle bool `json:"remoteLifecycle"`
}

type Health struct {
	Control string `json:"control"`
	Data    string `json:"data"`
}

type Status struct {
	APIMajor      int          `json:"apiMajor"`
	SchemaVersion int          `json:"schemaVersion"`
	Role          Role         `json:"role"`
	Version       string       `json:"version"`
	Installation  string       `json:"installation"`
	Runtime       string       `json:"runtime"`
	ObservedAt    time.Time    `json:"observedAt"`
	Health        Health       `json:"health"`
	Capabilities  Capabilities `json:"capabilities"`
}

func FoundationStatus(role Role, version string) Status {
	return Status{APIMajor: 1, SchemaVersion: 1, Role: role, Version: version, Installation: "installed", Runtime: "running", ObservedAt: time.Now().UTC(), Health: Health{Control: "ready", Data: "not_available"}, Capabilities: Capabilities{Management: true, NodeInventory: role == RoleController}}
}

type APIError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"requestId"`
}

type Operation struct {
	ID         string    `json:"operationId"`
	TargetID   string    `json:"targetId"`
	Actor      string    `json:"actor"`
	Action     string    `json:"action"`
	BodyDigest string    `json:"bodyDigest"`
	State      string    `json:"state"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}
