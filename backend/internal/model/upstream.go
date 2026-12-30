package model

import "npm/internal/types"

type UpstreamServer struct {
	Address     string `json:"address"`
	Port        int    `json:"port"`
	MaxFails    int    `json:"max_fails"`
	FailTimeout int    `json:"fail_timeout"`
	Backup      bool   `json:"backup"`
}

// UpstreamService preserves the v2 fork's UUIDs and JSON stored in text
// columns. GORM's JSON serializer decodes servers without changing their
// on-disk representation.
type UpstreamService struct {
	ID             string            `gorm:"primaryKey;column:id" json:"id"`
	Name           string            `gorm:"column:name" json:"name"`
	Scheme         string            `gorm:"column:scheme" json:"scheme"`
	ZoneKB         int               `gorm:"column:zone_kb" json:"zone_kb"`
	ConnectTimeout int               `gorm:"column:connect_timeout" json:"connect_timeout"`
	RetryOn        types.JSONStrings `gorm:"column:retry_on;type:text" json:"retry_on"`
	Servers        []UpstreamServer  `gorm:"column:servers;serializer:json;type:text" json:"servers"`
}

// TableName is exported.
func (UpstreamService) TableName() string { return "upstream_service" }

// UpstreamSummary is the only service information returned with a
// visible proxy host, including to non-admin users. Backend addresses remain
// available exclusively through the admin-only upstream service API.
type UpstreamSummary struct {
	ID   string `gorm:"primaryKey;column:id" json:"id"`
	Name string `gorm:"column:name" json:"name"`
}

// TableName is exported.
func (UpstreamSummary) TableName() string { return "upstream_service" }
