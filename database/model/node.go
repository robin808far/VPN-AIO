package model

// ApiToken is a bearer token for machine-to-machine API access. The plaintext
// is shown once at creation; only its SHA-256 hash is stored. Scopes is a
// comma-separated list (currently "node-sync", "node-admin") checked per route.
type ApiToken struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Name       string `json:"name" gorm:"unique"`
	TokenHash  string `json:"-" gorm:"uniqueIndex;size:64"`
	Scopes     string `json:"scopes"`
	CreatedAt  int64  `json:"createdAt" gorm:"autoCreateTime"`
	LastUsedAt int64  `json:"lastUsedAt"`
}

// Node is a remote VPN-AIO panel registered on this master panel. The token is
// the remote panel's API token (scope node-admin there) presented as a Bearer
// credential on every call the master makes to it.
type Node struct {
	Id   int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	Name string `json:"name" form:"name" gorm:"unique"`
	// Guid is a stable identity independent of Id, generated once at
	// registration and never reassigned. Online/inbound-count attribution must
	// key off THIS, not Id: if a node is ever rebuilt/cloned from another
	// one's image, two rows could otherwise both claim the same counted
	// identity. Empty on a row created before this field existed; treated as
	// its own unambiguous identity keyed by Id until re-saved assigns one.
	Guid     string `json:"guid" gorm:"uniqueIndex"`
	Scheme   string `json:"scheme" form:"scheme" gorm:"default:http"`
	Address  string `json:"address" form:"address"`
	Port     int    `json:"port" form:"port"`
	BasePath string `json:"basePath" form:"basePath" gorm:"default:/"`
	// Token is encrypted at rest (util/crypto.EncryptNodeToken/DecryptNodeToken).
	// NodeService.Add/Update always encrypt before Save; every reader decrypts
	// through NodeService, never this field directly. A row written by the
	// older monitoring-only code holds plaintext here (no recognizable
	// prefix) and self-heals into encrypted form the next time it is saved.
	Token     string `json:"-" form:"token"`
	SyncMode  string `json:"syncMode" form:"syncMode" gorm:"default:all"`
	Enabled   bool   `json:"enabled" form:"enabled" gorm:"default:true"`
	Status    string `json:"status" form:"status" gorm:"default:unknown"`
	Version   string `json:"version" form:"version"`
	Inbounds  int    `json:"inbounds" form:"inbounds"`
	LastSeen  int64  `json:"lastSeen" form:"lastSeen"`
	// LatencyMs is the response time of the last successful Probe (the HTTP
	// round-trip to /nodeapi/status), in milliseconds. Left at its previous
	// value when a probe fails, so a transient blip doesn't blank out the last
	// known-good figure; the frontend treats an offline node's latency as
	// stale and shows "--" based on Status, not by relying on this being 0.
	LatencyMs int64 `json:"latencyMs" form:"latencyMs"`
	CreatedAt int64  `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt int64  `json:"updatedAt" gorm:"autoUpdateTime"`
}
