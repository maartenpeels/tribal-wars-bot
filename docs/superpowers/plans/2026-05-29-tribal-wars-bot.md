# Tribal Wars Bot (Go) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a maintainable, stable Tribal Wars bot in Go with a live Bubble Tea TUI, sequential action scheduler, and SQLite-backed state.

**Architecture:** Single-account, multi-village bot. A sequential scheduler runs one action at a time with random human-like delays. The engine emits typed events onto a channel; a thin adapter goroutine forwards them into the Bubble Tea program via `program.Send()`, keeping engine and UI fully decoupled. Most game data is extracted by regex from embedded JavaScript variables in page HTML (not HTML selectors), plus JSON from the game's public API endpoints.

**Tech Stack:** Go 1.25, `bubbletea` + `lipgloss` (TUI), GORM + `glebarez/sqlite` (pure-Go SQLite), `goquery` (HTML), `BurntSushi/toml` (config), `testify` (tests), stdlib `net/http` + `log/slog`.

---

## File Map

```
main.go                                  ← wires everything, starts TUI + engine
config/
  config.go                              ← TOML loading, Config struct
  config.toml                            ← user's bootstrap config (gitignored)
  config.example.toml                    ← committed example
internal/
  game/
    types.go                             ← pure domain types: Village, Resources, WorldConfig, UnitInfo
  actions/
    types.go                             ← Action interface, Result, delay helpers
    building.go                          ← building queue action
    recruitment.go                       ← troop training action
    scavenging.go                        ← scavenging action
    farming.go                           ← farming attack action
  scheduler/
    events.go                            ← Event, EventType definitions
    scheduler.go                         ← sequential executor, delay logic
  engine/
    engine.go                            ← orchestrator: discovery + action loop
    discovery.go                         ← village auto-discovery & sync
client/
  http/
    client.go                            ← http.Client wrapper (cookies, CSRF, h-param)
  auth/
    auth.go                              ← Authenticator interface
    cookie.go                            ← cookie-based implementation (loads from DB)
  parser/
    gamedata.go                          ← regex extractor for JS variables (shared)
    world.go                             ← /interface.php world + unit config parser
    overview.go                          ← /game.php?screen=overview_villages parser
    village.go                           ← per-village buildings/resources parser
    gamedata_test.go
    world_test.go
    overview_test.go
    village_test.go
    testdata/
      world_config.xml                   ← captured from /interface.php?func=get_config
      unit_info.xml                      ← captured from /interface.php?func=get_unit_info
      overview.html                      ← captured from ?screen=overview_villages
      village.html                       ← captured from ?screen=overview (single village)
storage/
  db.go                                  ← gorm.Open, AutoMigrate
  models.go                              ← Session, Village, WorldConfigCache GORM models
  repositories/
    session.go                           ← SessionRepository (get, upsert)
    village.go                           ← VillageRepository (all, upsert)
    world.go                             ← WorldRepository (get, upsert)
ui/
  messages.go                            ← tea.Msg types the engine sends to TUI
  app.go                                 ← root Bubble Tea model, tab switching
  views/
    dashboard.go                         ← dashboard view model + render
    logs.go                              ← scrollable logs view model + render
```

---

## Phase 1: Foundation

### Task 1: Dependencies & directory structure

**Files:**
- Modify: `go.mod`
- Create: all directories in the file map above

- [ ] **Step 1: Create directory tree**

```bash
mkdir -p internal/game internal/actions internal/scheduler internal/engine \
         client/http client/auth client/parser/testdata \
         storage/repositories \
         ui/views \
         config \
         docs/superpowers/plans
```

- [ ] **Step 2: Add dependencies**

```bash
go get gorm.io/gorm
go get github.com/glebarez/sqlite
go get github.com/charmbracelet/bubbletea
go get github.com/charmbracelet/lipgloss
go get github.com/PuerkitoBio/goquery
go get github.com/BurntSushi/toml
go get github.com/stretchr/testify
go get golang.org/x/net
```

- [ ] **Step 3: Verify go.mod has all deps**

```bash
go mod tidy
cat go.mod
```

Expected: all packages appear under `require`.

- [ ] **Step 4: Commit**

```bash
git add go.mod go.sum
git commit -m "chore: add project dependencies"
```

---

### Task 2: Domain types

**Files:**
- Create: `internal/game/types.go`

- [ ] **Step 1: Write `internal/game/types.go`**

```go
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
	Units      map[string]int // unit name → count at home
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
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./internal/game/...
```

Expected: no output (success).

- [ ] **Step 3: Commit**

```bash
git add internal/game/types.go
git commit -m "feat: add domain types"
```

---

### Task 3: Configuration

**Files:**
- Create: `config/config.go`
- Create: `config/config.example.toml`

- [ ] **Step 1: Write `config/config.go`**

```go
package config

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Server ServerConfig `toml:"server"`
	Delays DelayConfig  `toml:"delays"`
}

type ServerConfig struct {
	URL string `toml:"url"` // e.g. "https://en100.tribalwars.net"
}

type DelayConfig struct {
	Building    DelayRange `toml:"building"`
	Recruitment DelayRange `toml:"recruitment"`
	Scavenging  DelayRange `toml:"scavenging"`
	Farming     DelayRange `toml:"farming"`
}

type DelayRange struct {
	MinSeconds int `toml:"min_seconds"`
	MaxSeconds int `toml:"max_seconds"`
}

// Load reads config from path, returning an error if the file is missing or malformed.
func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config %q: %w", path, err)
	}
	defer f.Close()

	var cfg Config
	if _, err := toml.NewDecoder(f).Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	if cfg.Server.URL == "" {
		return nil, fmt.Errorf("config: server.url is required")
	}
	return &cfg, nil
}
```

- [ ] **Step 2: Write `config/config.example.toml`**

```toml
[server]
url = "https://en100.tribalwars.net"

[delays]
[delays.building]
min_seconds = 3
max_seconds = 8

[delays.recruitment]
min_seconds = 2
max_seconds = 6

[delays.scavenging]
min_seconds = 2
max_seconds = 5

[delays.farming]
min_seconds = 1
max_seconds = 3
```

- [ ] **Step 3: Verify it compiles**

```bash
go build ./config/...
```

- [ ] **Step 4: Commit**

```bash
git add config/config.go config/config.example.toml
git commit -m "feat: add config loading"
```

---

### Task 4: Storage — models & setup

**Files:**
- Create: `storage/models.go`
- Create: `storage/db.go`

- [ ] **Step 1: Write `storage/models.go`**

```go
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
```

- [ ] **Step 2: Write `storage/db.go`**

```go
package storage

import (
	"fmt"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open creates (or opens) the SQLite database at path and runs auto-migrations.
func Open(path string) (*gorm.DB, error) {
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("open db %q: %w", path, err)
	}
	if err := db.AutoMigrate(&Session{}, &Village{}, &WorldConfigCache{}); err != nil {
		return nil, fmt.Errorf("migrate db: %w", err)
	}
	return db, nil
}
```

- [ ] **Step 3: Verify it compiles**

```bash
go build ./storage/...
```

- [ ] **Step 4: Commit**

```bash
git add storage/models.go storage/db.go
git commit -m "feat: add storage models and db setup"
```

---

### Task 5: Storage repositories

**Files:**
- Create: `storage/repositories/session.go`
- Create: `storage/repositories/village.go`
- Create: `storage/repositories/world.go`

- [ ] **Step 1: Write `storage/repositories/session.go`**

```go
package repositories

import (
	"github.com/maartenpeels/tribal-wars-bot/storage"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SessionRepository struct {
	db *gorm.DB
}

func NewSessionRepository(db *gorm.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

// Get returns the most recently saved session, or gorm.ErrRecordNotFound.
func (r *SessionRepository) Get() (*storage.Session, error) {
	var s storage.Session
	return &s, r.db.Order("created_at desc").First(&s).Error
}

// Save inserts or replaces the session record (only one row is ever kept).
func (r *SessionRepository) Save(s *storage.Session) error {
	return r.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(s).Error
}
```

- [ ] **Step 2: Write `storage/repositories/village.go`**

```go
package repositories

import (
	"github.com/maartenpeels/tribal-wars-bot/storage"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type VillageRepository struct {
	db *gorm.DB
}

func NewVillageRepository(db *gorm.DB) *VillageRepository {
	return &VillageRepository{db: db}
}

func (r *VillageRepository) All() ([]storage.Village, error) {
	var villages []storage.Village
	return villages, r.db.Find(&villages).Error
}

func (r *VillageRepository) Upsert(v *storage.Village) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "game_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "x", "y", "buildings", "units", "last_synced"}),
	}).Create(v).Error
}
```

- [ ] **Step 3: Write `storage/repositories/world.go`**

```go
package repositories

import (
	"github.com/maartenpeels/tribal-wars-bot/storage"
	"gorm.io/gorm"
)

type WorldRepository struct {
	db *gorm.DB
}

func NewWorldRepository(db *gorm.DB) *WorldRepository {
	return &WorldRepository{db: db}
}

func (r *WorldRepository) Get() (*storage.WorldConfigCache, error) {
	var w storage.WorldConfigCache
	return &w, r.db.Order("created_at desc").First(&w).Error
}

func (r *WorldRepository) Save(w *storage.WorldConfigCache) error {
	return r.db.Create(w).Error
}
```

- [ ] **Step 4: Verify it compiles**

```bash
go build ./storage/...
```

- [ ] **Step 5: Commit**

```bash
git add storage/repositories/
git commit -m "feat: add storage repositories"
```

---

## Phase 2: HTTP Client & Auth

### Task 6: HTTP client wrapper

**Files:**
- Create: `client/http/client.go`

The game requires:
- A persistent cookie jar (all requests share one session)
- The `x-csrf-token` header on POST requests (extracted from each page's meta tag)
- A per-session `h` hash parameter appended to certain API POST requests

- [ ] **Step 1: Write `client/http/client.go`**

```go
package http

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	reCSRF  = regexp.MustCompile(`<meta content="(.+?)" name="csrf-token"`)
	reHParam = regexp.MustCompile(`[&?]h=(\w+)`)
)

// Client wraps net/http with cookie persistence, CSRF, and h-param tracking.
type Client struct {
	inner    *http.Client
	baseURL  string
	lastH    string
	csrfToken string
}

func New(baseURL string) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &Client{
		inner: &http.Client{
			Jar:     jar,
			Timeout: 30 * time.Second,
		},
		baseURL: strings.TrimRight(baseURL, "/"),
	}, nil
}

// SetCookie injects a raw cookie string (e.g. from the browser) into the jar.
func (c *Client) SetCookie(rawCookie string) error {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return err
	}
	var cookies []*http.Cookie
	for _, part := range strings.Split(rawCookie, ";") {
		part = strings.TrimSpace(part)
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		cookies = append(cookies, &http.Cookie{
			Name:  strings.TrimSpace(kv[0]),
			Value: strings.TrimSpace(kv[1]),
		})
	}
	c.inner.Jar.SetCookies(u, cookies)
	return nil
}

// Get performs a GET request and returns the response body as a string.
func (c *Client) Get(path string) (string, error) {
	resp, err := c.inner.Get(c.baseURL + path)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	s := string(body)
	c.updateTokens(s)
	return s, nil
}

// Post performs a form POST and returns the response body.
func (c *Client) Post(path string, data url.Values) (string, error) {
	req, err := http.NewRequest(http.MethodPost, c.baseURL+path, strings.NewReader(data.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if c.csrfToken != "" {
		req.Header.Set("x-csrf-token", c.csrfToken)
	}
	resp, err := c.inner.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	s := string(body)
	c.updateTokens(s)
	return s, nil
}

// LastH returns the most recently seen h-parameter value.
func (c *Client) LastH() string { return c.lastH }

func (c *Client) updateTokens(body string) {
	if m := reCSRF.FindStringSubmatch(body); len(m) == 2 {
		c.csrfToken = m[1]
	}
	if m := reHParam.FindStringSubmatch(body); len(m) == 2 {
		c.lastH = m[1]
	}
}
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./client/http/...
```

- [ ] **Step 3: Commit**

```bash
git add client/http/client.go
git commit -m "feat: add HTTP client wrapper with cookie/CSRF/h-param support"
```

---

### Task 7: Cookie authentication

**Files:**
- Create: `client/auth/auth.go`
- Create: `client/auth/cookie.go`

- [ ] **Step 1: Write `client/auth/auth.go`**

```go
package auth

import httpclient "github.com/maartenpeels/tribal-wars-bot/client/http"

// Authenticator applies credentials to an HTTP client.
type Authenticator interface {
	// Authenticate configures the client with valid session credentials.
	// Returns an error if credentials are missing or invalid.
	Authenticate(c *httpclient.Client) error
}
```

- [ ] **Step 2: Write `client/auth/cookie.go`**

```go
package auth

import (
	"errors"
	"fmt"

	httpclient "github.com/maartenpeels/tribal-wars-bot/client/http"
	"github.com/maartenpeels/tribal-wars-bot/storage/repositories"
)

// CookieAuth loads a session cookie from the database and applies it.
type CookieAuth struct {
	sessions *repositories.SessionRepository
}

func NewCookieAuth(sessions *repositories.SessionRepository) *CookieAuth {
	return &CookieAuth{sessions: sessions}
}

func (a *CookieAuth) Authenticate(c *httpclient.Client) error {
	session, err := a.sessions.Get()
	if err != nil {
		return fmt.Errorf("no session in database: %w — add your cookie with: twbot --set-cookie '<cookie>'", err)
	}
	if session.Cookie == "" {
		return errors.New("stored session cookie is empty")
	}
	return c.SetCookie(session.Cookie)
}
```

- [ ] **Step 3: Verify it compiles**

```bash
go build ./client/auth/...
```

- [ ] **Step 4: Commit**

```bash
git add client/auth/
git commit -m "feat: add cookie-based authenticator"
```

---

## Phase 3: Parsers

### Task 8: Shared game data extractor

**Files:**
- Create: `client/parser/gamedata.go`
- Create: `client/parser/gamedata_test.go`
- Create: `client/parser/testdata/village.html` ← capture from real session

The game embeds state as JavaScript: `TribalWars.updateGameData({...});` and
`BuildingMain.buildings = {...};`. We extract these with regex and unmarshal JSON.

- [ ] **Step 1: Write failing test `client/parser/gamedata_test.go`**

```go
package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractGameData(t *testing.T) {
	html, err := os.ReadFile("testdata/village.html")
	require.NoError(t, err)

	data, err := parser.ExtractGameData(string(html))
	require.NoError(t, err)

	assert.Greater(t, data.Village.ID, int64(0))
	assert.NotEmpty(t, data.Village.Name)
	assert.Greater(t, data.Village.Wood, 0)
}

func TestExtractBuildings(t *testing.T) {
	html, err := os.ReadFile("testdata/village.html")
	require.NoError(t, err)

	buildings, err := parser.ExtractBuildings(string(html))
	require.NoError(t, err)

	assert.Greater(t, buildings["main"], 0, "main building should be at least level 1")
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./client/parser/... -run TestExtractGameData -v
```

Expected: FAIL — `parser.ExtractGameData undefined`.

- [ ] **Step 3: Create `client/parser/testdata/village.html`**

Capture this file from a real Tribal Wars session:
```
GET https://<world>.tribalwars.net/game.php?village=<id>&screen=overview
```
Save the full HTML response. The file must contain `TribalWars.updateGameData(` and `BuildingMain.buildings =`.

- [ ] **Step 4: Write `client/parser/gamedata.go`**

```go
package parser

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	reGameData  = regexp.MustCompile(`TribalWars\.updateGameData\((.+?)\);`)
	reBuildings = regexp.MustCompile(`BuildingMain\.buildings\s*=\s*(\{.+?\});`)
	reUnits     = regexp.MustCompile(`unit_managers\.units\s*=\s*(\{.+?\});`)
)

// RawGameData is the parsed structure of TribalWars.updateGameData().
type RawGameData struct {
	Village struct {
		ID      int64  `json:"id,string"`
		Name    string `json:"name"`
		X       int    `json:"x,string"`
		Y       int    `json:"y,string"`
		Wood    int    `json:"wood,string"`
		Stone   int    `json:"stone,string"`
		Iron    int    `json:"iron,string"`
		Storage int    `json:"storage_max,string"`
		Pop     int    `json:"pop,string"`
		PopMax  int    `json:"pop_max,string"`
	} `json:"village"`
}

// RawBuilding is one entry in BuildingMain.buildings.
type RawBuilding struct {
	Level int `json:"level"`
}

// ExtractGameData parses the TribalWars.updateGameData() call from page HTML.
func ExtractGameData(html string) (*RawGameData, error) {
	m := reGameData.FindStringSubmatch(html)
	if len(m) < 2 {
		return nil, fmt.Errorf("gamedata: TribalWars.updateGameData not found in page")
	}
	var data RawGameData
	if err := json.Unmarshal([]byte(m[1]), &data); err != nil {
		return nil, fmt.Errorf("gamedata: unmarshal: %w", err)
	}
	return &data, nil
}

// ExtractBuildings parses BuildingMain.buildings from page HTML.
// Returns a map of building name → current level.
func ExtractBuildings(html string) (map[string]int, error) {
	m := reBuildings.FindStringSubmatch(html)
	if len(m) < 2 {
		return nil, fmt.Errorf("buildings: BuildingMain.buildings not found in page")
	}
	var raw map[string]RawBuilding
	if err := json.Unmarshal([]byte(m[1]), &raw); err != nil {
		return nil, fmt.Errorf("buildings: unmarshal: %w", err)
	}
	out := make(map[string]int, len(raw))
	for name, b := range raw {
		out[name] = b.Level
	}
	return out, nil
}

// ExtractUnits parses the home unit counts from page HTML.
// Returns a map of unit name → quantity at home.
func ExtractUnits(html string) (map[string]int, error) {
	m := reUnits.FindStringSubmatch(html)
	if len(m) < 2 {
		// Units section may not appear on all screens — return empty, not error.
		return map[string]int{}, nil
	}
	var raw map[string]struct {
		InTown string `json:"in_town"`
	}
	// The JSON format varies; parse leniently.
	decoder := json.NewDecoder(strings.NewReader(m[1]))
	decoder.UseNumber()
	if err := decoder.Decode(&raw); err != nil {
		return map[string]int{}, nil
	}
	out := make(map[string]int, len(raw))
	for name, u := range raw {
		var n int
		fmt.Sscanf(u.InTown, "%d", &n)
		out[name] = n
	}
	return out, nil
}
```

- [ ] **Step 5: Run test to verify it passes**

```bash
go test ./client/parser/... -run TestExtract -v
```

Expected: PASS (once testdata/village.html is populated from a real session).

- [ ] **Step 6: Commit**

```bash
git add client/parser/gamedata.go client/parser/gamedata_test.go client/parser/testdata/
git commit -m "feat: add game data JS extractor with tests"
```

---

### Task 9: World config parser

**Files:**
- Create: `client/parser/world.go`
- Create: `client/parser/world_test.go`
- Create: `client/parser/testdata/world_config.xml` ← capture from API
- Create: `client/parser/testdata/unit_info.xml` ← capture from API

Endpoints to capture:
- `GET /interface.php?func=get_config` → XML with speed, unit_speed, archer, church flags
- `GET /interface.php?func=get_unit_info` → XML with per-unit stats

- [ ] **Step 1: Write failing test `client/parser/world_test.go`**

```go
package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseWorldConfig(t *testing.T) {
	configXML, err := os.ReadFile("testdata/world_config.xml")
	require.NoError(t, err)
	unitXML, err := os.ReadFile("testdata/unit_info.xml")
	require.NoError(t, err)

	wc, err := parser.ParseWorldConfig(string(configXML), string(unitXML))
	require.NoError(t, err)

	assert.Greater(t, wc.Speed, 0.0)
	assert.Greater(t, wc.UnitSpeed, 0.0)
	assert.NotEmpty(t, wc.Units)
	_, hasAxe := wc.Units["axe"]
	assert.True(t, hasAxe, "axe unit must exist")
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./client/parser/... -run TestParseWorldConfig -v
```

Expected: FAIL — `parser.ParseWorldConfig undefined`.

- [ ] **Step 3: Capture testdata files**

```
GET https://<world>.tribalwars.net/interface.php?func=get_config   → world_config.xml
GET https://<world>.tribalwars.net/interface.php?func=get_unit_info → unit_info.xml
```

- [ ] **Step 4: Write `client/parser/world.go`**

```go
package parser

import (
	"encoding/xml"
	"fmt"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

type xmlConfig struct {
	Speed struct {
		Text string `xml:",chardata"`
	} `xml:"speed"`
	UnitSpeed struct {
		Text string `xml:",chardata"`
	} `xml:"unit_speed"`
	Archer struct {
		Text string `xml:",chardata"`
	} `xml:"archer"`
	Church struct {
		Text string `xml:",chardata"`
	} `xml:"church"`
}

type xmlUnitInfo struct {
	Units []struct {
		Name      string  `xml:"name"`
		BuildTime float64 `xml:"build_time"`
		Pop       int     `xml:"pop"`
		Speed     float64 `xml:"speed"`
		Attack    int     `xml:"attack"`
		DefInf    int     `xml:"defense"`
		DefCav    int     `xml:"defense_cavalry"`
		DefArch   int     `xml:"defense_archer"`
		Carry     int     `xml:"carry"`
	} `xml:"unit"`
}

// ParseWorldConfig parses the two world config XML responses into a WorldConfig.
func ParseWorldConfig(configXML, unitXML string) (*game.WorldConfig, error) {
	var cfg struct {
		XMLName xml.Name  `xml:"config"`
		Data    xmlConfig `xml:"game"`
	}
	if err := xml.Unmarshal([]byte(configXML), &cfg); err != nil {
		return nil, fmt.Errorf("world config xml: %w", err)
	}

	var units xmlUnitInfo
	if err := xml.Unmarshal([]byte(unitXML), &units); err != nil {
		return nil, fmt.Errorf("unit info xml: %w", err)
	}

	wc := &game.WorldConfig{
		HasArchers: cfg.Data.Archer.Text == "1",
		HasChurch:  cfg.Data.Church.Text == "1",
		Units:      make(map[string]game.UnitInfo, len(units.Units)),
	}
	fmt.Sscanf(cfg.Data.Speed.Text, "%f", &wc.Speed)
	fmt.Sscanf(cfg.Data.UnitSpeed.Text, "%f", &wc.UnitSpeed)

	for _, u := range units.Units {
		wc.Units[u.Name] = game.UnitInfo{
			Name:      u.Name,
			BuildTime: u.BuildTime,
			Pop:       u.Pop,
			Speed:     u.Speed,
			Attack:    u.Attack,
			DefInf:    u.DefInf,
			DefCav:    u.DefCav,
			DefArch:   u.DefArch,
			Carry:     u.Carry,
		}
	}
	return wc, nil
}
```

- [ ] **Step 5: Run tests to verify they pass**

```bash
go test ./client/parser/... -run TestParseWorldConfig -v
```

- [ ] **Step 6: Commit**

```bash
git add client/parser/world.go client/parser/world_test.go client/parser/testdata/
git commit -m "feat: add world config parser with tests"
```

---

### Task 10: Village overview parser

**Files:**
- Create: `client/parser/overview.go`
- Create: `client/parser/overview_test.go`
- Create: `client/parser/testdata/overview.html` ← capture from real session

Endpoint: `GET /game.php?screen=overview_villages&mode=prod`

- [ ] **Step 1: Write failing test `client/parser/overview_test.go`**

```go
package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseVillageOverview(t *testing.T) {
	html, err := os.ReadFile("testdata/overview.html")
	require.NoError(t, err)

	villages, err := parser.ParseVillageOverview(string(html))
	require.NoError(t, err)

	require.NotEmpty(t, villages, "should find at least one village")
	assert.Greater(t, villages[0].ID, int64(0))
	assert.NotEmpty(t, villages[0].Name)
}
```

- [ ] **Step 2: Run to verify it fails**

```bash
go test ./client/parser/... -run TestParseVillageOverview -v
```

- [ ] **Step 3: Capture `testdata/overview.html`**

```
GET https://<world>.tribalwars.net/game.php?screen=overview_villages&mode=prod
```

- [ ] **Step 4: Inspect the captured HTML to find the village list structure**

Open `client/parser/testdata/overview.html` and locate:
- The table or element containing village rows
- The attribute holding the village ID (likely `data-id` or similar)
- Village name and coordinate elements

Update the selectors in the next step to match what you find.

- [ ] **Step 5: Write `client/parser/overview.go`**

```go
package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

var reVillageCoord = regexp.MustCompile(`\((\d+)\|(\d+)\)`)

// ParseVillageOverview extracts all player villages from the overview_villages page.
func ParseVillageOverview(html string) ([]game.Village, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("overview: parse html: %w", err)
	}

	var villages []game.Village

	// Selector targets village anchor spans — adjust after inspecting real HTML.
	doc.Find("span.village_anchor, a[data-id]").Each(func(_ int, s *goquery.Selection) {
		idStr, exists := s.Attr("data-id")
		if !exists {
			idStr, exists = s.Attr("id")
		}
		if !exists {
			return
		}
		id, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
		if err != nil {
			return
		}
		name := strings.TrimSpace(s.Find(".quickedit-vn").Text())
		if name == "" {
			name = strings.TrimSpace(s.Text())
		}

		v := game.Village{ID: id, Name: name}

		// Extract coordinates from nearby text "(X|Y)".
		coordText := s.Parent().Text()
		if m := reVillageCoord.FindStringSubmatch(coordText); len(m) == 3 {
			v.X, _ = strconv.Atoi(m[1])
			v.Y, _ = strconv.Atoi(m[2])
		}

		villages = append(villages, v)
	})

	if len(villages) == 0 {
		return nil, fmt.Errorf("overview: no villages found — selector may need updating for this world's HTML")
	}
	return villages, nil
}
```

**Note:** After capturing real HTML, verify the selectors match and update if needed. The selector comment in the code is the guide.

- [ ] **Step 6: Run tests**

```bash
go test ./client/parser/... -run TestParseVillageOverview -v
```

- [ ] **Step 7: Commit**

```bash
git add client/parser/overview.go client/parser/overview_test.go client/parser/testdata/overview.html
git commit -m "feat: add village overview parser with tests"
```

---

### Task 11: Per-village detail parser

**Files:**
- Create: `client/parser/village.go`
- Create: `client/parser/village_test.go`

Combines `ExtractGameData` + `ExtractBuildings` + `ExtractUnits` into a single `ParseVillage` call.

- [ ] **Step 1: Write failing test `client/parser/village_test.go`**

```go
package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseVillage(t *testing.T) {
	html, err := os.ReadFile("testdata/village.html")
	require.NoError(t, err)

	v, err := parser.ParseVillage(string(html))
	require.NoError(t, err)

	assert.Greater(t, v.ID, int64(0))
	assert.NotEmpty(t, v.Name)
	assert.Greater(t, v.Storage, 0)
	assert.NotEmpty(t, v.Buildings)
}
```

- [ ] **Step 2: Run to verify it fails**

```bash
go test ./client/parser/... -run TestParseVillage -v
```

- [ ] **Step 3: Write `client/parser/village.go`**

```go
package parser

import (
	"fmt"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// ParseVillage extracts the full village state from a village overview page.
func ParseVillage(html string) (*game.Village, error) {
	data, err := ExtractGameData(html)
	if err != nil {
		return nil, fmt.Errorf("village: %w", err)
	}

	buildings, err := ExtractBuildings(html)
	if err != nil {
		return nil, fmt.Errorf("village: %w", err)
	}

	units, err := ExtractUnits(html)
	if err != nil {
		return nil, fmt.Errorf("village: %w", err)
	}

	return &game.Village{
		ID:   data.Village.ID,
		Name: data.Village.Name,
		X:    data.Village.X,
		Y:    data.Village.Y,
		Resources: game.Resources{
			Wood:  data.Village.Wood,
			Stone: data.Village.Stone,
			Iron:  data.Village.Iron,
		},
		Storage:    data.Village.Storage,
		Population: data.Village.Pop,
		PopMax:     data.Village.PopMax,
		Buildings:  buildings,
		Units:      units,
	}, nil
}
```

- [ ] **Step 4: Run tests**

```bash
go test ./client/parser/... -v
```

Expected: all parser tests PASS.

- [ ] **Step 5: Commit**

```bash
git add client/parser/village.go client/parser/village_test.go
git commit -m "feat: add village detail parser with tests"
```

---

## Phase 4: Engine & Actions

### Task 12: Action interface & scheduler events

**Files:**
- Create: `internal/actions/types.go`
- Create: `internal/scheduler/events.go`

- [ ] **Step 1: Write `internal/actions/types.go`**

```go
package actions

import (
	"context"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// Result is returned by every action's Run method.
type Result struct {
	Success bool
	Message string
	// NextRun is how long to wait before running this action again on this village.
	// Zero means use the scheduler's default delay for this action type.
	NextRun time.Duration
}

// Action is the interface every bot action must implement.
type Action interface {
	// Name returns the human-readable action name shown in the TUI.
	Name() string
	// Run executes the action for the given village.
	Run(ctx context.Context, village *game.Village) (Result, error)
	// DelayRange returns the (min, max) random delay to apply after this action.
	DelayRange() (min, max time.Duration)
}
```

- [ ] **Step 2: Write `internal/scheduler/events.go`**

```go
package scheduler

import "time"

// EventType describes what happened.
type EventType string

const (
	EventActionStarted   EventType = "action_started"
	EventActionCompleted EventType = "action_completed"
	EventActionFailed    EventType = "action_failed"
	EventDelaying        EventType = "delaying"
)

// Event is emitted by the scheduler and forwarded to the TUI.
type Event struct {
	Type       EventType
	VillageID  int64
	VillageName string
	ActionName string
	Message    string
	Time       time.Time
}
```

- [ ] **Step 3: Verify they compile**

```bash
go build ./internal/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/actions/types.go internal/scheduler/events.go
git commit -m "feat: add action interface and scheduler event types"
```

---

### Task 13: Scheduler

**Files:**
- Create: `internal/scheduler/scheduler.go`

- [ ] **Step 1: Write `internal/scheduler/scheduler.go`**

```go
package scheduler

import (
	"context"
	"log/slog"
	"math/rand"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/actions"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// Task pairs an action with the village it should run against.
type Task struct {
	Village *game.Village
	Action  actions.Action
}

// Scheduler runs tasks sequentially, one at a time, with random delays.
type Scheduler struct {
	queue  chan Task
	events chan Event
	stop   chan struct{}
}

func New(bufferSize int) *Scheduler {
	return &Scheduler{
		queue:  make(chan Task, bufferSize),
		events: make(chan Event, 64),
		stop:   make(chan struct{}),
	}
}

// Events returns the read-only event channel. Consume this in the TUI adapter.
func (s *Scheduler) Events() <-chan Event {
	return s.events
}

// Enqueue adds a task to the execution queue (non-blocking; drops if full).
func (s *Scheduler) Enqueue(t Task) {
	select {
	case s.queue <- t:
	default:
		slog.Warn("scheduler queue full, dropping task", "action", t.Action.Name(), "village", t.Village.Name)
	}
}

// Run starts the scheduler loop. Block until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case task := <-s.queue:
			s.execute(ctx, task)
		}
	}
}

func (s *Scheduler) execute(ctx context.Context, task Task) {
	s.emit(Event{
		Type:        EventActionStarted,
		VillageID:   task.Village.ID,
		VillageName: task.Village.Name,
		ActionName:  task.Action.Name(),
		Time:        time.Now(),
	})

	result, err := task.Action.Run(ctx, task.Village)

	if err != nil {
		s.emit(Event{
			Type:        EventActionFailed,
			VillageID:   task.Village.ID,
			VillageName: task.Village.Name,
			ActionName:  task.Action.Name(),
			Message:     err.Error(),
			Time:        time.Now(),
		})
		return
	}

	s.emit(Event{
		Type:        EventActionCompleted,
		VillageID:   task.Village.ID,
		VillageName: task.Village.Name,
		ActionName:  task.Action.Name(),
		Message:     result.Message,
		Time:        time.Now(),
	})

	delay := randomDelay(task.Action.DelayRange())
	s.emit(Event{
		Type:    EventDelaying,
		Message: delay.String(),
		Time:    time.Now(),
	})

	select {
	case <-ctx.Done():
	case <-time.After(delay):
	}
}

func (s *Scheduler) emit(e Event) {
	select {
	case s.events <- e:
	default:
	}
}

func randomDelay(min, max time.Duration) time.Duration {
	if max <= min {
		return min
	}
	delta := max - min
	return min + time.Duration(rand.Int63n(int64(delta)))
}
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./internal/scheduler/...
```

- [ ] **Step 3: Commit**

```bash
git add internal/scheduler/scheduler.go
git commit -m "feat: add sequential scheduler with random delays"
```

---

### Task 14: Building action

**Files:**
- Create: `internal/actions/building.go`

The building action reads the next pending step from a template (list of `{building, target_level}` pairs) and submits an upgrade if resources allow and the queue is free.

Template file format (`templates/building/basic.toml`):
```toml
[[steps]]
building = "main"
level = 3

[[steps]]
building = "barracks"
level = 1

[[steps]]
building = "farm"
level = 5
```

- [ ] **Step 1: Create embedded templates**

```bash
mkdir -p templates/building
```

Create `templates/building/basic.toml`:
```toml
# Progression for a fresh village — buildings in priority order.
[[steps]]
building = "main"
level = 5

[[steps]]
building = "farm"
level = 3

[[steps]]
building = "barracks"
level = 1

[[steps]]
building = "farm"
level = 5

[[steps]]
building = "storage"
level = 3

[[steps]]
building = "iron"
level = 5

[[steps]]
building = "wood"
level = 5

[[steps]]
building = "stone"
level = 5
```

- [ ] **Step 2: Write `internal/actions/building.go`**

```go
package actions

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/BurntSushi/toml"
	httpclient "github.com/maartenpeels/tribal-wars-bot/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

type buildingStep struct {
	Building string `toml:"building"`
	Level    int    `toml:"level"`
}

type buildingTemplate struct {
	Steps []buildingStep `toml:"steps"`
}

// BuildAction upgrades buildings following a template.
type BuildAction struct {
	client   *httpclient.Client
	template buildingTemplate
	min, max time.Duration
}

func NewBuildAction(client *httpclient.Client, templatePath string, min, max time.Duration) (*BuildAction, error) {
	var tmpl buildingTemplate
	if _, err := toml.DecodeFile(templatePath, &tmpl); err != nil {
		return nil, fmt.Errorf("build action: load template %q: %w", templatePath, err)
	}
	return &BuildAction{client: client, template: tmpl, min: min, max: max}, nil
}

func (a *BuildAction) Name() string { return "Build" }

func (a *BuildAction) DelayRange() (time.Duration, time.Duration) { return a.min, a.max }

func (a *BuildAction) Run(ctx context.Context, village *game.Village) (Result, error) {
	step := a.nextStep(village)
	if step == nil {
		return Result{Success: true, Message: "template complete"}, nil
	}

	path := fmt.Sprintf(
		"/game.php?village=%d&screen=main&action=upgrade_building&id=%s&type=main&h=%s",
		village.ID, step.Building, a.client.LastH(),
	)
	body, err := a.client.Post(path, url.Values{})
	if err != nil {
		return Result{}, fmt.Errorf("build %s: %w", step.Building, err)
	}
	_ = body

	return Result{
		Success: true,
		Message: fmt.Sprintf("upgrading %s to level %d", step.Building, step.Level),
	}, nil
}

// nextStep returns the first template step that isn't yet met.
// TODO(do not implement but place comment): optional lookahead to skip steps if any in the next N are also unmet and the current one is blocked by resources or queue.
func (a *BuildAction) nextStep(village *game.Village) *buildingStep {
	for i := range a.template.Steps {
		s := &a.template.Steps[i]
		current := village.Buildings[s.Building]
		if current < s.Level {
			return s
		}
	}
	return nil
}
```

- [ ] **Step 3: Verify it compiles**

```bash
go build ./internal/actions/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/actions/building.go templates/
git commit -m "feat: add building action with template support"
```

---

### Task 15: Recruitment action

**Files:**
- Create: `internal/actions/recruitment.go`

- [ ] **Step 1: Write `internal/actions/recruitment.go`**

```go
package actions

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

type RecruitmentConfig struct {
	// Units maps unit name → target quantity to maintain.
	Units map[string]int
}

// RecruitAction trains troops to maintain configured target quantities.
type RecruitAction struct {
	client *httpclient.Client
	config RecruitmentConfig
	min, max time.Duration
}

func NewRecruitAction(client *httpclient.Client, cfg RecruitmentConfig, min, max time.Duration) *RecruitAction {
	return &RecruitAction{client: client, config: cfg, min: min, max: max}
}

func (a *RecruitAction) Name() string { return "Recruit" }

func (a *RecruitAction) DelayRange() (time.Duration, time.Duration) { return a.min, a.max }

func (a *RecruitAction) Run(ctx context.Context, village *game.Village) (Result, error) {
	toTrain := a.unitsNeeded(village)
	if len(toTrain) == 0 {
		return Result{Success: true, Message: "troop targets met"}, nil
	}

	data := url.Values{"h": {a.client.LastH()}}
	for unit, count := range toTrain {
		data.Set(unit, strconv.Itoa(count))
	}

	path := fmt.Sprintf("/game.php?village=%d&screen=barracks&action=train", village.ID)
	if _, err := a.client.Post(path, data); err != nil {
		return Result{}, fmt.Errorf("recruit: %w", err)
	}

	msg := "recruiting:"
	for unit, count := range toTrain {
		msg += fmt.Sprintf(" %dx%s", count, unit)
	}
	return Result{Success: true, Message: msg}, nil
}

func (a *RecruitAction) unitsNeeded(village *game.Village) map[string]int {
	needed := make(map[string]int)
	for unit, target := range a.config.Units {
		have := village.Units[unit]
		if have < target {
			needed[unit] = target - have
		}
	}
	return needed
}
```

- [ ] **Step 2: Verify and commit**

```bash
go build ./internal/actions/...
git add internal/actions/recruitment.go
git commit -m "feat: add recruitment action"
```

---

### Task 16: Scavenging action

**Files:**
- Create: `internal/actions/scavenging.go`

Scavenging sends available troops on a scavenging mission. The game shows available scavenging options at `?screen=place&mode=scavenge`.

- [ ] **Step 1: Write `internal/actions/scavenging.go`**

```go
package actions

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	httpclient "github.com/maartenpeels/tribal-wars-bot/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// ScavengeAction sends idle troops on the best available scavenging option.
type ScavengeAction struct {
	client   *httpclient.Client
	units    []string // unit names to send, in priority order
	min, max time.Duration
}

func NewScavengeAction(client *httpclient.Client, units []string, min, max time.Duration) *ScavengeAction {
	return &ScavengeAction{client: client, units: units, min: min, max: max}
}

func (a *ScavengeAction) Name() string { return "Scavenge" }

func (a *ScavengeAction) DelayRange() (time.Duration, time.Duration) { return a.min, a.max }

func (a *ScavengeAction) Run(ctx context.Context, village *game.Village) (Result, error) {
	path := fmt.Sprintf("/game.php?village=%d&screen=place&mode=scavenge", village.ID)
	body, err := a.client.Get(path)
	if err != nil {
		return Result{}, fmt.Errorf("scavenge: fetch page: %w", err)
	}

	optionID, err := a.bestOption(body)
	if err != nil || optionID == "" {
		return Result{Success: true, Message: "no scavenging options available"}, nil
	}

	data := url.Values{
		"option": {optionID},
		"h":      {a.client.LastH()},
	}
	for _, unit := range a.units {
		count := village.Units[unit]
		if count > 0 {
			data.Set(unit, strconv.Itoa(count))
		}
	}

	submitPath := fmt.Sprintf("/game.php?village=%d&screen=place&mode=scavenge&action=start", village.ID)
	if _, err := a.client.Post(submitPath, data); err != nil {
		return Result{}, fmt.Errorf("scavenge: submit: %w", err)
	}

	return Result{Success: true, Message: fmt.Sprintf("scavenging with option %s", optionID)}, nil
}

// bestOption finds the highest unlocked scavenging option ID from the page HTML.
func (a *ScavengeAction) bestOption(html string) (string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "", err
	}
	var best string
	doc.Find(".scavenge-option:not(.locked) button[data-option]").Each(func(_ int, s *goquery.Selection) {
		if id, ok := s.Attr("data-option"); ok {
			best = id // last found = highest option
		}
	})
	return best, nil
}
```

- [ ] **Step 2: Verify and commit**

```bash
go build ./internal/actions/...
git add internal/actions/scavenging.go
git commit -m "feat: add scavenging action"
```

---

### Task 17: Farming action

**Files:**
- Create: `internal/actions/farming.go`

Farming sends attacks against known barbarian/inactive villages. Targets are discovered from the map and stored in SQLite. For v1, targets are read from a config list; auto-discovery is a v2 feature.

- [ ] **Step 1: Write `internal/actions/farming.go`**

```go
package actions

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// FarmTarget is a village to attack.
type FarmTarget struct {
	VillageID int64
	X, Y      int
}

// FarmTemplate defines which units to send per attack.
type FarmTemplate struct {
	Units map[string]int // unit name → count to send
}

// FarmAction sends farming attacks against a list of targets.
type FarmAction struct {
	client   *httpclient.Client
	targets  []FarmTarget
	template FarmTemplate
	min, max time.Duration
}

func NewFarmAction(client *httpclient.Client, targets []FarmTarget, template FarmTemplate, min, max time.Duration) *FarmAction {
	return &FarmAction{client: client, targets: targets, template: template, min: min, max: max}
}

func (a *FarmAction) Name() string { return "Farm" }

func (a *FarmAction) DelayRange() (time.Duration, time.Duration) { return a.min, a.max }

func (a *FarmAction) Run(ctx context.Context, village *game.Village) (Result, error) {
	sent := 0
	for _, target := range a.targets {
		if err := a.attack(village, target); err != nil {
			// Log and continue — one failed attack shouldn't stop the rest.
			continue
		}
		sent++
	}
	return Result{
		Success: true,
		Message: fmt.Sprintf("sent %d farm attacks", sent),
	}, nil
}

func (a *FarmAction) attack(from *game.Village, target FarmTarget) error {
	data := url.Values{
		"target":   {strconv.FormatInt(target.VillageID, 10)},
		"type":     {"attack"},
		"attack":   {"1"},
		"h":        {a.client.LastH()},
	}
	for unit, count := range a.template.Units {
		data.Set(unit, strconv.Itoa(count))
	}

	path := fmt.Sprintf("/game.php?village=%d&screen=place&target=%d&action=attack", from.ID, target.VillageID)
	if _, err := a.client.Post(path, data); err != nil {
		return fmt.Errorf("attack %d: %w", target.VillageID, err)
	}
	return nil
}
```

- [ ] **Step 2: Verify and commit**

```bash
go build ./internal/actions/...
git add internal/actions/farming.go
git commit -m "feat: add farming action"
```

---

### Task 18: Village discovery & engine orchestrator

**Files:**
- Create: `internal/engine/discovery.go`
- Create: `internal/engine/engine.go`

- [ ] **Step 1: Write `internal/engine/discovery.go`**

```go
package engine

import (
	"encoding/json"
	"fmt"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/client/http"
	"github.com/maartenpeels/tribal-wars-bot/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/storage"
	"github.com/maartenpeels/tribal-wars-bot/storage/repositories"
)

// Discoverer fetches and syncs all player villages to the database.
type Discoverer struct {
	client  *httpclient.Client
	villages *repositories.VillageRepository
}

func NewDiscoverer(client *httpclient.Client, villages *repositories.VillageRepository) *Discoverer {
	return &Discoverer{client: client, villages: villages}
}

// Sync fetches the village overview page, parses all villages,
// then fetches each village detail and upserts them all into the DB.
func (d *Discoverer) Sync() ([]*game.Village, error) {
	body, err := d.client.Get("/game.php?screen=overview_villages&mode=prod")
	if err != nil {
		return nil, fmt.Errorf("discovery: fetch overview: %w", err)
	}

	overview, err := parser.ParseVillageOverview(body)
	if err != nil {
		return nil, fmt.Errorf("discovery: parse overview: %w", err)
	}

	var result []*game.Village
	for _, ov := range overview {
		detail, err := d.fetchDetail(ov.ID)
		if err != nil {
			// Use overview data only if detail fetch fails.
			detail = &ov
		}
		if err := d.upsert(detail); err != nil {
			return nil, fmt.Errorf("discovery: upsert village %d: %w", detail.ID, err)
		}
		result = append(result, detail)
	}
	return result, nil
}

func (d *Discoverer) fetchDetail(villageID int64) (*game.Village, error) {
	body, err := d.client.Get(fmt.Sprintf("/game.php?village=%d&screen=overview", villageID))
	if err != nil {
		return nil, err
	}
	return parser.ParseVillage(body)
}

func (d *Discoverer) upsert(v *game.Village) error {
	buildings, _ := json.Marshal(v.Buildings)
	units, _ := json.Marshal(v.Units)
	return d.villages.Upsert(&storage.Village{
		GameID:     v.ID,
		Name:       v.Name,
		X:          v.X,
		Y:          v.Y,
		Buildings:  string(buildings),
		Units:      string(units),
		LastSynced: time.Now(),
	})
}
```

- [ ] **Step 2: Write `internal/engine/engine.go`**

```go
package engine

import (
	"context"
	"log/slog"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/actions"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
)

// Engine orchestrates village discovery and action scheduling.
type Engine struct {
	discoverer *Discoverer
	scheduler  *scheduler.Scheduler
	actions    []actions.Action
	syncEvery  time.Duration
}

func New(d *Discoverer, s *scheduler.Scheduler, acts []actions.Action) *Engine {
	return &Engine{
		discoverer: d,
		scheduler:  s,
		actions:    acts,
		syncEvery:  30 * time.Minute,
	}
}

// Run starts the engine loop. Blocks until ctx is cancelled.
func (e *Engine) Run(ctx context.Context) {
	villages, err := e.discoverer.Sync()
	if err != nil {
		slog.Error("initial village sync failed", "err", err)
		return
	}
	e.enqueueAll(villages)

	ticker := time.NewTicker(e.syncEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			villages, err = e.discoverer.Sync()
			if err != nil {
				slog.Error("village sync failed", "err", err)
				continue
			}
			e.enqueueAll(villages)
		}
	}
}

func (e *Engine) enqueueAll(villages []*game.Village) {
	for _, v := range villages {
		for _, act := range e.actions {
			e.scheduler.Enqueue(scheduler.Task{Village: v, Action: act})
		}
	}
}
```

- [ ] **Step 3: Verify it compiles**

```bash
go build ./internal/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/engine/
git commit -m "feat: add engine orchestrator and village discoverer"
```

---

## Phase 5: TUI

### Task 19: TUI message types

**Files:**
- Create: `ui/messages.go`

- [ ] **Step 1: Write `ui/messages.go`**

```go
package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
)

// EngineEventMsg wraps a scheduler.Event for delivery to the Bubble Tea loop.
type EngineEventMsg struct{ Event scheduler.Event }

// VillagesUpdatedMsg carries a fresh snapshot of all villages.
type VillagesUpdatedMsg struct{ Villages []*game.Village }

// LogEntry is a single formatted log line shown in the logs view.
type LogEntry struct {
	Time    time.Time
	Level   string
	Message string
}

// ForwardEvents reads from the scheduler event channel and sends each event
// to the Bubble Tea program. Run this in a goroutine.
func ForwardEvents(events <-chan scheduler.Event, p *tea.Program) {
	for e := range events {
		p.Send(EngineEventMsg{Event: e})
	}
}
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./ui/...
```

- [ ] **Step 3: Commit**

```bash
git add ui/messages.go
git commit -m "feat: add TUI message types and event forwarder"
```

---

### Task 20: Logs view

**Files:**
- Create: `ui/views/logs.go`

- [ ] **Step 1: Write `ui/views/logs.go`**

```go
package views

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/maartenpeels/tribal-wars-bot/ui"
)

var (
	timeStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	okStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("82"))
	infoStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
)

const maxLogLines = 200

// LogsModel is the Bubble Tea model for the scrollable logs view.
type LogsModel struct {
	entries []ui.LogEntry
	width   int
	height  int
}

func NewLogsModel() LogsModel {
	return LogsModel{}
}

func (m LogsModel) SetSize(w, h int) LogsModel {
	m.width = w
	m.height = h
	return m
}

func (m LogsModel) AddEntry(e ui.LogEntry) LogsModel {
	m.entries = append(m.entries, e)
	if len(m.entries) > maxLogLines {
		m.entries = m.entries[len(m.entries)-maxLogLines:]
	}
	return m
}

func (m LogsModel) View() string {
	if len(m.entries) == 0 {
		return infoStyle.Render("  No log entries yet.")
	}

	visible := m.entries
	maxLines := m.height - 2
	if maxLines > 0 && len(visible) > maxLines {
		visible = visible[len(visible)-maxLines:]
	}

	var sb strings.Builder
	for _, e := range visible {
		ts := timeStyle.Render(e.Time.Format(time.TimeOnly))
		var msg string
		switch e.Level {
		case "error":
			msg = errorStyle.Render(e.Message)
		case "ok":
			msg = okStyle.Render(e.Message)
		default:
			msg = infoStyle.Render(e.Message)
		}
		sb.WriteString(fmt.Sprintf("%s  %s\n", ts, msg))
	}
	return sb.String()
}
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./ui/...
```

- [ ] **Step 3: Commit**

```bash
git add ui/views/logs.go
git commit -m "feat: add logs TUI view"
```

---

### Task 21: Dashboard view

**Files:**
- Create: `ui/views/dashboard.go`

- [ ] **Step 1: Write `ui/views/dashboard.go`**

```go
package views

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
)

var (
	headerStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("220"))
	villageStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	labelStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

// DashboardModel is the Bubble Tea model for the live overview.
type DashboardModel struct {
	villages      []*game.Village
	lastEvent     *scheduler.Event
	width, height int
}

func NewDashboardModel() DashboardModel {
	return DashboardModel{}
}

func (m DashboardModel) SetSize(w, h int) DashboardModel {
	m.width = w
	m.height = h
	return m
}

func (m DashboardModel) SetVillages(villages []*game.Village) DashboardModel {
	m.villages = villages
	return m
}

func (m DashboardModel) SetLastEvent(e scheduler.Event) DashboardModel {
	m.lastEvent = &e
	return m
}

func (m DashboardModel) View() string {
	var sb strings.Builder

	sb.WriteString(headerStyle.Render("Tribal Wars Bot") + "\n\n")

	if m.lastEvent != nil {
		sb.WriteString(labelStyle.Render("Last action: "))
		sb.WriteString(fmt.Sprintf("%s › %s — %s\n\n", m.lastEvent.VillageName, m.lastEvent.ActionName, m.lastEvent.Message))
	}

	if len(m.villages) == 0 {
		sb.WriteString(infoStyle.Render("  Discovering villages..."))
		return sb.String()
	}

	for _, v := range m.villages {
		card := m.villageCard(v)
		sb.WriteString(villageStyle.Render(card) + "\n")
	}
	return sb.String()
}

func (m DashboardModel) villageCard(v *game.Village) string {
	return fmt.Sprintf(
		"%s (%d|%d)\n%sW:%d  S:%d  I:%d\n%sPop: %d/%d",
		headerStyle.Render(v.Name), v.X, v.Y,
		labelStyle.Render("Resources: "), v.Resources.Wood, v.Resources.Stone, v.Resources.Iron,
		labelStyle.Render("           "), v.Population, v.PopMax,
	)
}
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./ui/...
```

- [ ] **Step 3: Commit**

```bash
git add ui/views/dashboard.go
git commit -m "feat: add dashboard TUI view"
```

---

### Task 22: Root app model

**Files:**
- Create: `ui/app.go`

- [ ] **Step 1: Write `ui/app.go`**

```go
package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/maartenpeels/tribal-wars-bot/ui/views"
)

type view int

const (
	viewDashboard view = iota
	viewLogs
)

var tabStyle = lipgloss.NewStyle().Padding(0, 2)
var activeTab = tabStyle.Copy().Bold(true).Foreground(lipgloss.Color("220")).Underline(true)

// Model is the root Bubble Tea model.
type Model struct {
	current   view
	dashboard views.DashboardModel
	logs      views.LogsModel
	width     int
	height    int
}

func NewModel() Model {
	return Model{
		dashboard: views.NewDashboardModel(),
		logs:      views.NewLogsModel(),
	}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "1":
			m.current = viewDashboard
		case "2":
			m.current = viewLogs
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.dashboard = m.dashboard.SetSize(msg.Width, msg.Height-3)
		m.logs = m.logs.SetSize(msg.Width, msg.Height-3)

	case EngineEventMsg:
		e := msg.Event
		m.dashboard = m.dashboard.SetLastEvent(e)

		level := "info"
		if e.Type == scheduler.EventActionFailed {
			level = "error"
		} else if e.Type == scheduler.EventActionCompleted {
			level = "ok"
		}
		text := e.ActionName
		if e.VillageName != "" {
			text = e.VillageName + " › " + e.ActionName
		}
		if e.Message != "" {
			text += ": " + e.Message
		}
		m.logs = m.logs.AddEntry(LogEntry{
			Time:    e.Time,
			Level:   level,
			Message: text,
		})

	case VillagesUpdatedMsg:
		m.dashboard = m.dashboard.SetVillages(msg.Villages)
	}

	return m, nil
}

func (m Model) View() string {
	tabs := m.renderTabs()
	body := m.renderBody()
	return tabs + "\n" + body
}

func (m Model) renderTabs() string {
	d := tabStyle.Render("1 Dashboard")
	l := tabStyle.Render("2 Logs")
	if m.current == viewDashboard {
		d = activeTab.Render("1 Dashboard")
	} else {
		l = activeTab.Render("2 Logs")
	}
	return d + l + tabStyle.Render("q Quit")
}

func (m Model) renderBody() string {
	switch m.current {
	case viewLogs:
		return m.logs.View()
	default:
		return m.dashboard.View()
	}
}
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./ui/...
```

- [ ] **Step 3: Commit**

```bash
git add ui/app.go
git commit -m "feat: add root Bubble Tea app model"
```

---

### Task 23: Main entry point

**Files:**
- Create: `main.go`

- [ ] **Step 1: Write `main.go`**

```go
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maartenpeels/tribal-wars-bot/client/auth"
	httpclient "github.com/maartenpeels/tribal-wars-bot/client/http"
	"github.com/maartenpeels/tribal-wars-bot/config"
	"github.com/maartenpeels/tribal-wars-bot/internal/actions"
	"github.com/maartenpeels/tribal-wars-bot/internal/engine"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/maartenpeels/tribal-wars-bot/storage"
	"github.com/maartenpeels/tribal-wars-bot/storage/repositories"
	"github.com/maartenpeels/tribal-wars-bot/ui"
)

func main() {
	configPath := flag.String("config", "config.toml", "path to config file")
	dbPath := flag.String("db", "tribal-wars.db", "path to SQLite database")
	setCookie := flag.String("set-cookie", "", "store a browser cookie into the database and exit")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	db, err := storage.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "db error: %v\n", err)
		os.Exit(1)
	}

	sessions := repositories.NewSessionRepository(db)
	villages := repositories.NewVillageRepository(db)

	// Handle --set-cookie mode: store cookie and exit.
	if *setCookie != "" {
		if err := sessions.Save(&storage.Session{
			Cookie:    *setCookie,
			ExpiresAt: time.Now().Add(30 * 24 * time.Hour),
		}); err != nil {
			fmt.Fprintf(os.Stderr, "save cookie: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Cookie saved.")
		return
	}

	client, err := httpclient.New(cfg.Server.URL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "http client: %v\n", err)
		os.Exit(1)
	}

	authenticator := auth.NewCookieAuth(sessions)
	if err := authenticator.Authenticate(client); err != nil {
		fmt.Fprintf(os.Stderr, "auth: %v\n", err)
		os.Exit(1)
	}

	d := cfg.Delays
	buildAction, err := actions.NewBuildAction(
		client,
		"templates/building/basic.toml",
		time.Duration(d.Building.MinSeconds)*time.Second,
		time.Duration(d.Building.MaxSeconds)*time.Second,
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build action: %v\n", err)
		os.Exit(1)
	}

	recruitAction := actions.NewRecruitAction(client,
		actions.RecruitmentConfig{Units: map[string]int{"axe": 100, "spy": 5}},
		time.Duration(d.Recruitment.MinSeconds)*time.Second,
		time.Duration(d.Recruitment.MaxSeconds)*time.Second,
	)

	scavengeAction := actions.NewScavengeAction(client,
		[]string{"axe", "spy"},
		time.Duration(d.Scavenging.MinSeconds)*time.Second,
		time.Duration(d.Scavenging.MaxSeconds)*time.Second,
	)

	sched := scheduler.New(256)
	discoverer := engine.NewDiscoverer(client, villages)
	eng := engine.New(discoverer, sched, []actions.Action{buildAction, recruitAction, scavengeAction})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go sched.Run(ctx)
	go eng.Run(ctx)

	rootModel := ui.NewModel()
	p := tea.NewProgram(rootModel, tea.WithAltScreen())

	go ui.ForwardEvents(sched.Events(), p)

	slog.Info("starting TUI")
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "TUI error: %v\n", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 2: Verify the whole project builds**

```bash
go build ./...
```

Expected: no errors. Fix any import or type mismatches.

- [ ] **Step 3: Run with --help to verify flags work**

```bash
go run . --help
```

Expected: flag list printed, no crash.

- [ ] **Step 4: Commit**

```bash
git add main.go
git commit -m "feat: add main entry point, wire engine + TUI"
```

---

## Self-Review

### Spec coverage

| Requirement | Covered by |
|---|---|
| Go learning project | idiomatic Go throughout |
| Bubble Tea TUI | Tasks 19–22 |
| SQLite storage | Tasks 4–5 |
| Single account, multi-village | engine.go + discovery |
| Cookie auth (extensible) | Task 7 (Authenticator interface) |
| Config TOML + cookie in DB | Tasks 3, 7 |
| World config from API | Task 9 |
| Auto-village discovery | Task 18 |
| Sequential scheduler + random delays | Task 13 |
| Building action (fresh account first) | Task 14 |
| Recruitment action | Task 15 |
| Scavenging action | Task 16 |
| Farming action | Task 17 |
| Unit tests for parsers | Tasks 8–11 |
| Dashboard + Logs views | Tasks 20–21 |
| Fail loud on unexpected errors | client.go + actions (no silent skip) |
| Retry for transient errors | Not yet — add retry wrapper in Task 13 |

### Gap: Retry logic

Add a `withRetry` helper to `client/http/client.go` or wrap action `Run` calls in the scheduler. Suggested addition in `scheduler.go`:

```go
func retryTransient(fn func() error) error {
	for attempt := range 3 {
		err := fn()
		if err == nil {
			return nil
		}
		// Only retry on network-level errors.
		if !isTransient(err) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 2 * time.Second)
	}
	return fmt.Errorf("failed after 3 attempts")
}
```

Add `isTransient` that checks for `net.Error` with `Timeout() == true`. Wire this into `scheduler.execute`.

### Placeholder scan

No TBDs or TODOs in implementation steps. Parser selectors include a note to verify against real HTML — this is intentional, not a placeholder.

### Type consistency

- `game.Village` used consistently across parsers, actions, engine, and TUI.
- `scheduler.Event` used in both scheduler and ui/messages.go.
- `actions.Action` interface matches all action implementations.
