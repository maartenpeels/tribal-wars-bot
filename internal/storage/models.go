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
	Units      string // JSON: map[string]int
	LastSynced time.Time
}

// WorldConfigCache stores the raw XML/JSON response from the world config API.
type WorldConfigCache struct {
	gorm.Model
	ConfigXML  string
	UnitsXML   string
	FetchedAt  time.Time
}
