package game

// Resources holds the three raw material counts for a village.
type Resources struct {
	Wood  int
	Stone int
	Iron  int
}

// Village is the in-memory representation of a single player village.
// It is populated by the parsers and passed to actions.
type Village struct {
	ID         int64
	Name       string
	X, Y       int
	Resources  Resources
	Storage    int // max storage capacity
	Population int // current pop usage
	PopMax     int // max pop (farm level dependent)
	Buildings  map[string]int // building name → current level
	Units      map[string]int // unit name → count at home (available to send)
	UnitsTotal map[string]int // unit name → total owned including on-the-move
}

// UnitInfo describes a unit type as returned by the world config API.
type UnitInfo struct {
	Name      string
	BuildTime float64 // seconds per unit at speed 1
	Pop       int
	Speed     float64
	Attack    int
	DefInf    int
	DefCav    int
	DefArch   int
	Carry     int
}

// BuildingCost holds the resource/time cost progression for one building type.
// Index 0 = cost to build level 1, index N = cost to build level N+1.
type BuildingCost struct {
	Wood  []int
	Stone []int
	Iron  []int
	Pop   []int
	Time  []int // seconds
}

// WorldConfig holds game-world settings fetched from the API and cached in SQLite.
type WorldConfig struct {
	Speed      float64
	UnitSpeed  float64
	HasArchers bool
	HasChurch  bool
	HasPaladin bool
	Units      map[string]UnitInfo
	Buildings  map[string]BuildingCost
}
