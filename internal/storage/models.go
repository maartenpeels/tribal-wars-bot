package storage

import (
	"time"

	"gorm.io/gorm"
)

// Session stores the active browser cookie used to authenticate requests.
type Session struct {
	gorm.Model
	Cookie    string
	ExpiresAt time.Time
}

// Village mirrors a player village. Buildings and Units are stored as JSON blobs
// since their shape is world-dependent and changes infrequently.
type Village struct {
	gorm.Model
	GameID     int64  `gorm:"uniqueIndex"`
	Name       string
	X          int
	Y          int
	Buildings  string // JSON: map[string]int
	Units      string // JSON: map[string]int — at home only
	UnitsTotal string // JSON: map[string]int — including on-the-move
	LastSynced time.Time
}

// WorldConfigCache stores the raw XML/JSON response from the world config API.
type WorldConfigCache struct {
	gorm.Model
	ConfigXML string
	UnitsXML  string
	FetchedAt time.Time
}

// FarmTarget is a barbarian or inactive village discovered via the map and eligible for farming.
type FarmTarget struct {
	gorm.Model
	GameID       int64  `gorm:"uniqueIndex"`
	Name         string
	X            int
	Y            int
	Points       int
	LastAttacked time.Time
	BlockedAt    *time.Time // set when the server rejects an attack; retried after 24 h (beginners' protection wears off)
}

// FarmReport records the outcome of one attack for loot-tier calculation.
type FarmReport struct {
	gorm.Model
	TargetGameID int64     `gorm:"index"`
	ReportID     int64     `gorm:"uniqueIndex"`
	ReportedAt   time.Time
	LootWood     int
	LootClay     int
	LootIron     int
	OwnSent      int
	OwnLost      int
	HasDefenders bool
}
