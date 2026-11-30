package model

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestIsHysteria(t *testing.T) {
	cases := []struct {
		in   Protocol
		want bool
	}{
		{Hysteria, true},
		{Hysteria2, true},
		{VLESS, false},
		{Shadowsocks, false},
		{Protocol(""), false},
		{Protocol("hysteria3"), false},
	}
	for _, c := range cases {
		if got := IsHysteria(c.in); got != c.want {
			t.Errorf("IsHysteria(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestTunnelSchemaIndexesProtectContractUniqueness(t *testing.T) {
	parsed, err := schema.Parse(&TunnelPath{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	indexes := parsed.ParseIndexes()
	var primary, pathName bool
	for _, idx := range indexes {
		switch idx.Name {
		case "idx_tunnel_group_primary":
			primary = idx.Class == "UNIQUE" && idx.Where == "is_primary = 1" && len(idx.Fields) == 1 && idx.Fields[0].Field.DBName == "group_id"
		case "idx_tunnel_path_name":
			pathName = idx.Class == "UNIQUE" && len(idx.Fields) == 2 &&
				idx.Fields[0].Field.DBName == "group_id" && idx.Fields[1].Field.DBName == "name"
		}
	}
	if !primary {
		t.Error("tunnel path schema must have a unique partial index for the single primary path")
	}
	if !pathName {
		t.Error("tunnel path names must be unique within their group")
	}

	mappingSchema, err := schema.Parse(&TunnelPortMapping{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	var endpoint bool
	for _, idx := range mappingSchema.ParseIndexes() {
		if idx.Name == "idx_tunnel_mapping_endpoint" {
			endpoint = idx.Class == "UNIQUE" && len(idx.Fields) == 4 &&
				idx.Fields[0].Field.DBName == "path_id" &&
				idx.Fields[1].Field.DBName == "protocol" &&
				idx.Fields[2].Field.DBName == "listen_address" &&
				idx.Fields[3].Field.DBName == "listen_port"
		}
	}
	if !endpoint {
		t.Error("port mapping listen endpoints must be unique per path, protocol, address and port")
	}
}
