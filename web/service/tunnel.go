package service

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"

	"gorm.io/gorm"
)

// Tunnel kinds are contracts, not engine names. They stay stable if the
// implementation behind a path changes.
const (
	TunnelKindL2          = "l2"
	TunnelKindL3          = "l3"
	TunnelKindPortForward = "port-forward"

	TunnelDirectionDirect  = "direct"
	TunnelDirectionReverse = "reverse"

	TunnelRoleTunnelOnly  = "tunnel-only"
	TunnelRoleFullPanel   = "full-panel"
	TunnelRoleUnspecified = "unspecified"

	TunnelPortTCP = "tcp"
	TunnelPortUDP = "udp"
)

var (
	ErrTunnelGroupNotFound   = errors.New("tunnel group not found")
	ErrTunnelPathNotFound    = errors.New("tunnel path not found")
	ErrTunnelMappingNotFound = errors.New("tunnel port mapping not found")
)

// TunnelGroupInput is the safe, engine-independent group write contract.
type TunnelGroupInput struct {
	Name        string `json:"name" form:"name"`
	Role        string `json:"role" form:"role"`
	PeerName    string `json:"peerName" form:"peerName"`
	PeerAddress string `json:"peerAddress" form:"peerAddress"`
	PeerPort    int    `json:"peerPort" form:"peerPort"`
	Enabled     bool   `json:"enabled" form:"enabled"`
}

// TunnelPathInput contains only public path semantics. EngineKey is available
// to trusted internal callers but is never accepted by the panel controller.
type TunnelPathInput struct {
	GroupId     int    `json:"groupId" form:"groupId"`
	Name        string `json:"name" form:"name"`
	Kind        string `json:"kind" form:"kind"`
	Protocol    string `json:"protocol" form:"protocol"`
	Direction   string `json:"direction" form:"direction"`
	Carrier     string `json:"carrier" form:"carrier"`
	EngineKey   string `json:"-" form:"-"`
	Revision    int64  `json:"revision" form:"revision"`
	Enabled     bool   `json:"enabled" form:"enabled"`
	Primary     bool   `json:"primary" form:"primary"`
	BackupOrder int    `json:"backupOrder" form:"backupOrder"`
}

// TunnelPortMappingInput is deliberately separate from TunnelPathInput. A
// mapping cannot accidentally acquire L2/L3 fields or be interpreted as an
// interface configuration.
type TunnelPortMappingInput struct {
	PathId        int    `json:"pathId" form:"pathId"`
	Protocol      string `json:"protocol" form:"protocol"`
	ListenAddress string `json:"listenAddress" form:"listenAddress"`
	ListenPort    int    `json:"listenPort" form:"listenPort"`
	TargetAddress string `json:"targetAddress" form:"targetAddress"`
	TargetPort    int    `json:"targetPort" form:"targetPort"`
	PreserveIP    bool   `json:"preserveIP" form:"preserveIP"`
	Enabled       bool   `json:"enabled" form:"enabled"`
}

// TunnelService owns the persistent tunnel contract. It intentionally does not
// call iproute, nftables, systemd or a tunnel engine. Runtime reconciliation is
// a later phase and must consume this validated state through an ownership-aware
// adapter.
type TunnelService struct{}

func tunnelDB() (*gorm.DB, error) {
	db := database.GetDB()
	if db == nil {
		return nil, errors.New("database is not initialized")
	}
	return db, nil
}

func normalizeTunnelGroupInput(in TunnelGroupInput) (TunnelGroupInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Role = strings.ToLower(strings.TrimSpace(in.Role))
	in.PeerName = strings.TrimSpace(in.PeerName)
	in.PeerAddress = strings.TrimSpace(in.PeerAddress)
	if in.Role == "" {
		in.Role = TunnelRoleUnspecified
	}
	if in.Name == "" {
		return in, errors.New("tunnel group name is required")
	}
	if len([]rune(in.Name)) > 100 {
		return in, errors.New("tunnel group name is too long")
	}
	if len([]rune(in.PeerName)) > 100 || len(in.PeerAddress) > 253 {
		return in, errors.New("peer name or address is too long")
	}
	if in.PeerAddress != "" {
		normalizedAddress, err := normalizeTunnelHost(in.PeerAddress, false)
		if err != nil {
			return in, fmt.Errorf("invalid peer address: %w", err)
		}
		in.PeerAddress = normalizedAddress
	}
	if in.PeerPort < 0 || in.PeerPort > 65535 {
		return in, errors.New("peer port must be between 1 and 65535 when set")
	}
	if strings.ContainsAny(in.PeerAddress, "/\\@?# \t\r\n") || strings.Contains(in.PeerAddress, "://") {
		return in, errors.New("peer address must be a host name or IP address, without a URL or port")
	}
	switch in.Role {
	case TunnelRoleTunnelOnly, TunnelRoleFullPanel, TunnelRoleUnspecified:
	default:
		return in, fmt.Errorf("unsupported tunnel role %q", in.Role)
	}
	return in, nil
}

func normalizeTunnelPathInput(in TunnelPathInput) (TunnelPathInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	in.Protocol = strings.TrimSpace(in.Protocol)
	in.Direction = strings.ToLower(strings.TrimSpace(in.Direction))
	in.Carrier = strings.TrimSpace(in.Carrier)
	if in.Name == "" {
		return in, errors.New("tunnel path name is required")
	}
	if len([]rune(in.Name)) > 100 {
		return in, errors.New("tunnel path name is too long")
	}
	if in.GroupId <= 0 {
		return in, errors.New("tunnel group id is required")
	}
	switch in.Kind {
	case TunnelKindL2, TunnelKindL3, TunnelKindPortForward:
	default:
		return in, fmt.Errorf("unsupported tunnel kind %q", in.Kind)
	}
	if in.Protocol == "" || len([]rune(in.Protocol)) > 64 {
		return in, errors.New("tunnel protocol is required and must be at most 64 characters")
	}
	switch in.Direction {
	case TunnelDirectionDirect, TunnelDirectionReverse:
	default:
		return in, fmt.Errorf("unsupported tunnel direction %q", in.Direction)
	}
	if in.Carrier == "" || len([]rune(in.Carrier)) > 64 {
		return in, errors.New("tunnel carrier is required and must be at most 64 characters")
	}
	if in.BackupOrder < 0 {
		return in, errors.New("backup order cannot be negative")
	}
	if in.Revision < 0 {
		return in, errors.New("revision cannot be negative")
	}
	return in, nil
}

func normalizeTunnelMappingInput(in TunnelPortMappingInput) (TunnelPortMappingInput, error) {
	in.Protocol = strings.ToLower(strings.TrimSpace(in.Protocol))
	in.ListenAddress = strings.TrimSpace(in.ListenAddress)
	in.TargetAddress = strings.TrimSpace(in.TargetAddress)
	if in.PathId <= 0 {
		return in, errors.New("tunnel path id is required")
	}
	if in.Protocol != TunnelPortTCP && in.Protocol != TunnelPortUDP {
		return in, fmt.Errorf("unsupported port protocol %q", in.Protocol)
	}
	if in.ListenPort < 1 || in.ListenPort > 65535 {
		return in, errors.New("listen port must be between 1 and 65535")
	}
	if in.ListenAddress != "" {
		listenIP := parseTunnelIP(in.ListenAddress)
		if listenIP == nil {
			return in, errors.New("listen address must be an IP address")
		}
		in.ListenAddress = listenIP.String()
	}
	var err error
	in.TargetAddress, err = normalizeTunnelHost(in.TargetAddress, false)
	if err != nil {
		return in, fmt.Errorf("invalid target address: %w", err)
	}
	if in.TargetPort < 1 || in.TargetPort > 65535 {
		return in, errors.New("target port must be between 1 and 65535")
	}
	return in, nil
}

// normalizeTunnelHost accepts an IP literal or DNS hostname without a scheme,
// port, path, userinfo, or whitespace. Runtime adapters must resolve it only
// after their own preflight and must not treat it as a URL.
func normalizeTunnelHost(host string, allowEmpty bool) (string, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		if allowEmpty {
			return "", nil
		}
		return "", errors.New("host is required")
	}
	if ip := parseTunnelIP(host); ip != nil {
		return ip.String(), nil
	}
	if strings.ContainsAny(host, "/\\@?#:% \t\r\n[]{}") || strings.Contains(host, "://") {
		return "", errors.New("expected a hostname or IP address without a URL or port")
	}
	if len(host) > 253 || strings.HasSuffix(host, ".") {
		return "", errors.New("hostname is too long or has a trailing dot")
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", errors.New("hostname has an invalid label")
		}
		for _, r := range label {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-') {
				return "", errors.New("hostname must use ASCII letters, digits, and hyphens")
			}
		}
	}
	return host, nil
}

func parseTunnelIP(value string) net.IP {
	if strings.HasPrefix(value, "[") || strings.HasSuffix(value, "]") {
		if len(value) < 3 || value[0] != '[' || value[len(value)-1] != ']' {
			return nil
		}
		value = value[1 : len(value)-1]
	}
	return net.ParseIP(value)
}

// ListGroups returns the complete public tree. EngineKey is excluded by the
// model's JSON contract even though the runtime adapter can read it internally.
func (s *TunnelService) ListGroups() ([]*model.TunnelGroup, error) {
	db, err := tunnelDB()
	if err != nil {
		return nil, err
	}
	groups := make([]*model.TunnelGroup, 0)
	err = db.Preload("Paths.Mappings").Order("id asc").Find(&groups).Error
	return groups, err
}

func (s *TunnelService) GetGroup(id int) (*model.TunnelGroup, error) {
	db, err := tunnelDB()
	if err != nil {
		return nil, err
	}
	group := &model.TunnelGroup{}
	err = db.Preload("Paths.Mappings").First(group, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTunnelGroupNotFound
	}
	return group, err
}

func (s *TunnelService) CreateGroup(in TunnelGroupInput) (*model.TunnelGroup, error) {
	var err error
	in, err = normalizeTunnelGroupInput(in)
	if err != nil {
		return nil, err
	}
	db, err := tunnelDB()
	if err != nil {
		return nil, err
	}
	group := &model.TunnelGroup{Name: in.Name, Role: in.Role, PeerName: in.PeerName, PeerAddress: in.PeerAddress, PeerPort: in.PeerPort, Enabled: in.Enabled}
	if err := db.Create(group).Error; err != nil {
		return nil, err
	}
	return group, nil
}

func (s *TunnelService) UpdateGroup(id int, in TunnelGroupInput) (*model.TunnelGroup, error) {
	if id <= 0 {
		return nil, ErrTunnelGroupNotFound
	}
	var err error
	in, err = normalizeTunnelGroupInput(in)
	if err != nil {
		return nil, err
	}
	db, err := tunnelDB()
	if err != nil {
		return nil, err
	}
	group := &model.TunnelGroup{}
	if err := db.First(group, id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTunnelGroupNotFound
	} else if err != nil {
		return nil, err
	}
	group.Name, group.Role = in.Name, in.Role
	group.PeerName, group.PeerAddress, group.PeerPort, group.Enabled = in.PeerName, in.PeerAddress, in.PeerPort, in.Enabled
	if err := db.Save(group).Error; err != nil {
		return nil, err
	}
	return group, nil
}

// DeleteGroup removes only database contract rows. It does not touch host
// interfaces or firewall state because no runtime owner has been claimed yet.
func (s *TunnelService) DeleteGroup(id int) error {
	if id <= 0 {
		return ErrTunnelGroupNotFound
	}
	db, err := tunnelDB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var paths []model.TunnelPath
		if err := tx.Where("group_id = ?", id).Find(&paths).Error; err != nil {
			return err
		}
		for _, path := range paths {
			if err := tx.Where("path_id = ?", path.Id).Delete(&model.TunnelPortMapping{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("group_id = ?", id).Delete(&model.TunnelPath{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&model.TunnelGroup{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrTunnelGroupNotFound
		}
		return nil
	})
}

func (s *TunnelService) CreatePath(in TunnelPathInput) (*model.TunnelPath, error) {
	var err error
	in, err = normalizeTunnelPathInput(in)
	if err != nil {
		return nil, err
	}
	db, err := tunnelDB()
	if err != nil {
		return nil, err
	}
	path := &model.TunnelPath{}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&model.TunnelGroup{}, in.GroupId).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTunnelGroupNotFound
		} else if err != nil {
			return err
		}
		var duplicate int64
		if err := tx.Model(&model.TunnelPath{}).Where("group_id = ? AND name = ?", in.GroupId, in.Name).Count(&duplicate).Error; err != nil {
			return err
		}
		if duplicate > 0 {
			return fmt.Errorf("tunnel path %q already exists in this group", in.Name)
		}
		var count int64
		if err := tx.Model(&model.TunnelPath{}).Where("group_id = ?", in.GroupId).Count(&count).Error; err != nil {
			return err
		}
		var primaryCount int64
		if err := tx.Model(&model.TunnelPath{}).Where("group_id = ? AND is_primary = ?", in.GroupId, true).Count(&primaryCount).Error; err != nil {
			return err
		}
		primary := in.Primary || count == 0 || primaryCount == 0
		if primary {
			if err := tx.Model(&model.TunnelPath{}).Where("group_id = ? AND is_primary = ?", in.GroupId, true).Updates(map[string]any{"is_primary": false, "revision": gorm.Expr("revision + 1")}).Error; err != nil {
				return err
			}
		}
		path = &model.TunnelPath{
			GroupId: in.GroupId, Name: in.Name, Kind: in.Kind, Protocol: in.Protocol,
			Direction: in.Direction, Carrier: in.Carrier, EngineKey: in.EngineKey,
			Enabled: in.Enabled, Primary: primary, BackupOrder: in.BackupOrder, Revision: 1,
		}
		return tx.Create(path).Error
	})
	if err != nil {
		return nil, err
	}
	return path, nil
}

func (s *TunnelService) UpdatePath(id int, in TunnelPathInput) (*model.TunnelPath, error) {
	if id <= 0 {
		return nil, ErrTunnelPathNotFound
	}
	var err error
	in, err = normalizeTunnelPathInput(in)
	if err != nil {
		return nil, err
	}
	if in.Revision < 1 {
		return nil, errors.New("a current path revision is required")
	}
	db, err := tunnelDB()
	if err != nil {
		return nil, err
	}
	path := &model.TunnelPath{}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(path, id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTunnelPathNotFound
		} else if err != nil {
			return err
		}
		if path.GroupId != in.GroupId {
			return errors.New("a tunnel path cannot be moved between groups")
		}
		var duplicate int64
		if err := tx.Model(&model.TunnelPath{}).Where("group_id = ? AND name = ? AND id <> ?", in.GroupId, in.Name, id).Count(&duplicate).Error; err != nil {
			return err
		}
		if duplicate > 0 {
			return fmt.Errorf("tunnel path %q already exists in this group", in.Name)
		}
		if path.Revision != in.Revision {
			return fmt.Errorf("stale tunnel path revision: current is %d", path.Revision)
		}
		if path.Primary && !in.Primary {
			return errors.New("the primary path must be replaced before it is demoted")
		}
		if path.Kind != in.Kind {
			var mappings int64
			if err := tx.Model(&model.TunnelPortMapping{}).Where("path_id = ?", id).Count(&mappings).Error; err != nil {
				return err
			}
			if mappings > 0 {
				return errors.New("a path with port mappings cannot change kind")
			}
		}
		if in.Primary {
			if err := tx.Model(&model.TunnelPath{}).Where("group_id = ? AND id <> ? AND is_primary = ?", in.GroupId, id, true).Updates(map[string]any{"is_primary": false, "revision": gorm.Expr("revision + 1")}).Error; err != nil {
				return err
			}
		}
		if in.EngineKey == "" {
			// The engine identifier is not client-editable. Preserve it during a
			// public metadata update instead of accidentally clearing adapter state.
			in.EngineKey = path.EngineKey
		}
		path.Name, path.Kind, path.Protocol = in.Name, in.Kind, in.Protocol
		path.Direction, path.Carrier = in.Direction, in.Carrier
		path.EngineKey, path.Enabled, path.Primary, path.BackupOrder = in.EngineKey, in.Enabled, in.Primary, in.BackupOrder
		oldRevision := path.Revision
		path.Revision++
		result := tx.Model(&model.TunnelPath{}).Where("id = ? AND revision = ?", id, oldRevision).Updates(map[string]any{
			"name": path.Name, "kind": path.Kind, "protocol": path.Protocol,
			"direction": path.Direction, "carrier": path.Carrier, "engine_key": path.EngineKey,
			"enabled": path.Enabled, "is_primary": path.Primary, "backup_order": path.BackupOrder,
			"revision": path.Revision,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("tunnel path changed concurrently; reload before saving")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return path, nil
}

func (s *TunnelService) DeletePath(id int) error {
	if id <= 0 {
		return ErrTunnelPathNotFound
	}
	db, err := tunnelDB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		path := &model.TunnelPath{}
		if err := tx.First(path, id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTunnelPathNotFound
		} else if err != nil {
			return err
		}
		if err := tx.Where("path_id = ?", id).Delete(&model.TunnelPortMapping{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(path).Error; err != nil {
			return err
		}
		if path.Primary {
			fallback := &model.TunnelPath{}
			if err := tx.Where("group_id = ?", path.GroupId).Order("backup_order asc, id asc").First(fallback).Error; err == nil {
				return tx.Model(fallback).Updates(map[string]any{"is_primary": true, "revision": gorm.Expr("revision + 1")}).Error
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		return nil
	})
}

func (s *TunnelService) CreateMapping(in TunnelPortMappingInput) (*model.TunnelPortMapping, error) {
	var err error
	in, err = normalizeTunnelMappingInput(in)
	if err != nil {
		return nil, err
	}
	db, err := tunnelDB()
	if err != nil {
		return nil, err
	}
	mapping := &model.TunnelPortMapping{}
	err = db.Transaction(func(tx *gorm.DB) error {
		path := &model.TunnelPath{}
		if err := tx.First(path, in.PathId).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTunnelPathNotFound
		} else if err != nil {
			return err
		}
		if path.Kind != TunnelKindPortForward {
			return errors.New("port mappings are only valid on port-forward paths")
		}
		var duplicate int64
		if err := tx.Model(&model.TunnelPortMapping{}).Where("path_id = ? AND protocol = ? AND listen_address = ? AND listen_port = ?", in.PathId, in.Protocol, in.ListenAddress, in.ListenPort).Count(&duplicate).Error; err != nil {
			return err
		}
		if duplicate > 0 {
			return errors.New("this listen protocol and port already exists on the path")
		}
		mapping = &model.TunnelPortMapping{PathId: in.PathId, Protocol: in.Protocol, ListenAddress: in.ListenAddress, ListenPort: in.ListenPort, TargetAddress: in.TargetAddress, TargetPort: in.TargetPort, PreserveIP: in.PreserveIP, Enabled: in.Enabled}
		return tx.Create(mapping).Error
	})
	if err != nil {
		return nil, err
	}
	return mapping, nil
}

func (s *TunnelService) UpdateMapping(id int, in TunnelPortMappingInput) (*model.TunnelPortMapping, error) {
	if id <= 0 {
		return nil, ErrTunnelMappingNotFound
	}
	var err error
	in, err = normalizeTunnelMappingInput(in)
	if err != nil {
		return nil, err
	}
	db, err := tunnelDB()
	if err != nil {
		return nil, err
	}
	mapping := &model.TunnelPortMapping{}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(mapping, id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTunnelMappingNotFound
		} else if err != nil {
			return err
		}
		path := &model.TunnelPath{}
		if err := tx.First(path, in.PathId).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTunnelPathNotFound
		} else if err != nil {
			return err
		}
		if path.Kind != TunnelKindPortForward {
			return errors.New("port mappings are only valid on port-forward paths")
		}
		var duplicate int64
		if err := tx.Model(&model.TunnelPortMapping{}).Where("path_id = ? AND protocol = ? AND listen_address = ? AND listen_port = ? AND id <> ?", in.PathId, in.Protocol, in.ListenAddress, in.ListenPort, id).Count(&duplicate).Error; err != nil {
			return err
		}
		if duplicate > 0 {
			return errors.New("this listen protocol and port already exists on the path")
		}
		mapping.PathId, mapping.Protocol = in.PathId, in.Protocol
		mapping.ListenAddress, mapping.ListenPort = in.ListenAddress, in.ListenPort
		mapping.TargetAddress, mapping.TargetPort = in.TargetAddress, in.TargetPort
		mapping.PreserveIP, mapping.Enabled = in.PreserveIP, in.Enabled
		return tx.Save(mapping).Error
	})
	if err != nil {
		return nil, err
	}
	return mapping, nil
}

func (s *TunnelService) DeleteMapping(id int) error {
	if id <= 0 {
		return ErrTunnelMappingNotFound
	}
	db, err := tunnelDB()
	if err != nil {
		return err
	}
	res := db.Delete(&model.TunnelPortMapping{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrTunnelMappingNotFound
	}
	return nil
}
