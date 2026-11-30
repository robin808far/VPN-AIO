package model

// TunnelGroup is the durable, engine-independent identity of one relationship
// between this panel and a remote tunnel peer. It deliberately contains no
// credentials or host-side state: those belong to the secure enrollment and
// runtime layers that will be added after the contract is qualified.
type TunnelGroup struct {
	Id          int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Name        string `json:"name" gorm:"uniqueIndex;not null"`
	Role        string `json:"role" gorm:"not null;default:unspecified"`
	PeerName    string `json:"peerName" gorm:"not null;default:''"`
	PeerAddress string `json:"peerAddress" gorm:"not null;default:''"`
	PeerPort    int    `json:"peerPort" gorm:"not null;default:0"`
	// No GORM default: false is a real, explicit disabled state.
	Enabled bool `json:"enabled" gorm:"not null"`

	Paths []TunnelPath `json:"paths,omitempty" gorm:"foreignKey:GroupId"`

	CreatedAt int64 `json:"createdAt" gorm:"autoCreateTime:milli"`
	UpdatedAt int64 `json:"updatedAt" gorm:"autoUpdateTime:milli"`
}

// TableName pins the public schema name so future Go renames cannot orphan the
// tunnel state or silently create a second table.
func (TunnelGroup) TableName() string { return "tunnel_groups" }

// TunnelPath is one independently configurable data path in a group. EngineKey
// is internal-only and is intentionally excluded from JSON: repository/engine
// identifiers must not leak into the panel's public API or UI.
type TunnelPath struct {
	Id      int `json:"id" gorm:"primaryKey;autoIncrement"`
	GroupId int `json:"groupId" gorm:"index;not null;uniqueIndex:idx_tunnel_group_primary,priority:1,where:is_primary = 1;uniqueIndex:idx_tunnel_path_name,priority:1"`

	Name      string `json:"name" gorm:"not null;uniqueIndex:idx_tunnel_path_name,priority:2"`
	Kind      string `json:"kind" gorm:"not null"`
	Protocol  string `json:"protocol" gorm:"not null"`
	Direction string `json:"direction" gorm:"not null"`
	Carrier   string `json:"carrier" gorm:"not null"`
	EngineKey string `json:"-" gorm:"column:engine_key"`

	Enabled     bool  `json:"enabled" gorm:"not null"`
	Primary     bool  `json:"primary" gorm:"column:is_primary;not null;default:false"`
	BackupOrder int   `json:"backupOrder" gorm:"not null;default:0"`
	Revision    int64 `json:"revision" gorm:"not null;default:1"`

	Mappings []TunnelPortMapping `json:"mappings,omitempty" gorm:"foreignKey:PathId"`

	CreatedAt int64 `json:"createdAt" gorm:"autoCreateTime:milli"`
	UpdatedAt int64 `json:"updatedAt" gorm:"autoUpdateTime:milli"`
}

// TableName pins the path table name.
func (TunnelPath) TableName() string { return "tunnel_paths" }

// TunnelPortMapping describes an L4 mapping carried by a path. It is separate
// from L2/L3 paths because a port mapping has no interface, route or inner
// address semantics. Rate limits are intentionally not represented here until
// the selected engine has a proven enforcement adapter.
type TunnelPortMapping struct {
	Id     int `json:"id" gorm:"primaryKey;autoIncrement"`
	PathId int `json:"pathId" gorm:"index;not null;uniqueIndex:idx_tunnel_mapping_endpoint,priority:1"`

	Protocol      string `json:"protocol" gorm:"not null;uniqueIndex:idx_tunnel_mapping_endpoint,priority:2"`
	ListenAddress string `json:"listenAddress" gorm:"not null;default:'';uniqueIndex:idx_tunnel_mapping_endpoint,priority:3"`
	ListenPort    int    `json:"listenPort" gorm:"not null;uniqueIndex:idx_tunnel_mapping_endpoint,priority:4"`
	TargetAddress string `json:"targetAddress" gorm:"not null"`
	TargetPort    int    `json:"targetPort" gorm:"not null"`
	PreserveIP    bool   `json:"preserveIP" gorm:"not null;default:false"`
	Enabled       bool   `json:"enabled" gorm:"not null"`

	CreatedAt int64 `json:"createdAt" gorm:"autoCreateTime:milli"`
	UpdatedAt int64 `json:"updatedAt" gorm:"autoUpdateTime:milli"`
}

// TableName pins the port-mapping table name.
func (TunnelPortMapping) TableName() string { return "tunnel_port_mappings" }
