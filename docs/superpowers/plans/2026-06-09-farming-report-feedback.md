# Farming Report Feedback Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Parse battle reports to track per-target loot yield and own losses, then use that history to sort farm attacks by priority (most overdue + high yield first) instead of by distance.

**Architecture:** A new `ReportSyncAction` runs as an engine-level periodic ticker (not the village scheduler) and parses attack reports into a new `FarmReport` DB table. `FarmAction` queries this table to compute a tier-based `nextAvailable` time per target and sorts ascending by it — no targets are ever skipped, just re-ordered.

**Tech Stack:** Go 1.25, GORM/SQLite, goquery (already a dep), testify

---

## File Map

| File | Change |
|------|--------|
| `internal/storage/models.go` | Add `FarmReport` struct |
| `internal/storage/db.go` | Add `FarmReport` to AutoMigrate |
| `internal/storage/repositories/farmreport.go` | New: `FarmReportRepository` |
| `internal/client/parser/report.go` | New: `ParseReport`, `ParseReportList` |
| `internal/client/parser/report_test.go` | New: parser tests using `testdata/attack_report.html` |
| `internal/actions/reportsync.go` | New: `ReportSyncAction` |
| `internal/actions/farming.go` | Replace distance sort + cooldown filter with tier-based `nextAvailable` sort |
| `internal/actions/farming_test.go` | Update + extend tests |
| `internal/engine/engine.go` | Add `reportSync` ticker alongside `syncMap` |
| `config/config.go` | Add new `FarmingConfig` fields + defaults |
| `config/config.example.toml` | Document new `[farming]` fields |
| `cmd/twb/main.go` | Wire new repos + `ReportSyncAction` into engine |

---

## Task 1: FarmReport model + DB migration

**Files:**
- Modify: `internal/storage/models.go`
- Modify: `internal/storage/db.go`

- [ ] **Step 1: Add FarmReport to models.go**

In `internal/storage/models.go`, add after the `FarmTarget` struct:

```go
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
```

- [ ] **Step 2: Add FarmReport to AutoMigrate in db.go**

In `internal/storage/db.go`, change the `AutoMigrate` call from:

```go
if err := db.AutoMigrate(&Session{}, &Village{}, &WorldConfigCache{}, &FarmTarget{}); err != nil {
```

to:

```go
if err := db.AutoMigrate(&Session{}, &Village{}, &WorldConfigCache{}, &FarmTarget{}, &FarmReport{}); err != nil {
```

- [ ] **Step 3: Verify compilation**

```bash
go build ./...
```

Expected: no errors.

- [ ] **Step 4: Commit**

```bash
git add internal/storage/models.go internal/storage/db.go
git commit -m "feat(storage): add FarmReport model and DB migration"
```

---

## Task 2: FarmReportRepository

**Files:**
- Create: `internal/storage/repositories/farmreport.go`

- [ ] **Step 1: Write failing test**

Create `internal/storage/repositories/farmreport_test.go`:

```go
package repositories_test

import (
	"testing"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/glebarez/sqlite"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openTestDB(t *testing.T) *gormio.DB {
	t.Helper()
	db, err := gormio.Open(sqlite.Open(":memory:"), &gormio.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&storage.FarmReport{}))
	return db
}

func TestFarmReportRepository_InsertAndLatest(t *testing.T) {
	db := openTestDB(t)
	repo := repositories.NewFarmReportRepository(db)

	reports := []storage.FarmReport{
		{TargetGameID: 1, ReportID: 100, ReportedAt: time.Now().Add(-2 * time.Hour), LootWood: 200, LootClay: 200, LootIron: 200, OwnSent: 30, OwnLost: 0},
		{TargetGameID: 1, ReportID: 101, ReportedAt: time.Now().Add(-1 * time.Hour), LootWood: 100, LootClay: 100, LootIron: 100, OwnSent: 30, OwnLost: 1},
		{TargetGameID: 2, ReportID: 200, ReportedAt: time.Now(), LootWood: 50, LootClay: 50, LootIron: 50, OwnSent: 10, OwnLost: 0},
	}
	for i := range reports {
		require.NoError(t, repo.Insert(&reports[i]))
	}

	latest, err := repo.LatestForTarget(1, 5)
	require.NoError(t, err)
	assert.Len(t, latest, 2)

	latest1, err := repo.LatestForTarget(1, 1)
	require.NoError(t, err)
	assert.Len(t, latest1, 1)
}

func TestFarmReportRepository_DuplicateReportID(t *testing.T) {
	db := openTestDB(t)
	repo := repositories.NewFarmReportRepository(db)

	r := &storage.FarmReport{TargetGameID: 1, ReportID: 100, ReportedAt: time.Now()}
	require.NoError(t, repo.Insert(r))

	r2 := &storage.FarmReport{TargetGameID: 1, ReportID: 100, ReportedAt: time.Now()}
	err := repo.Insert(r2)
	assert.Error(t, err, "duplicate ReportID should fail")
}

func TestFarmReportRepository_Exists(t *testing.T) {
	db := openTestDB(t)
	repo := repositories.NewFarmReportRepository(db)

	exists, err := repo.Exists(999)
	require.NoError(t, err)
	assert.False(t, exists)

	require.NoError(t, repo.Insert(&storage.FarmReport{TargetGameID: 1, ReportID: 999, ReportedAt: time.Now()}))

	exists, err = repo.Exists(999)
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestFarmReportRepository_DeleteOlderThan(t *testing.T) {
	db := openTestDB(t)
	repo := repositories.NewFarmReportRepository(db)

	old := &storage.FarmReport{TargetGameID: 1, ReportID: 1, ReportedAt: time.Now().Add(-48 * time.Hour)}
	recent := &storage.FarmReport{TargetGameID: 1, ReportID: 2, ReportedAt: time.Now()}
	require.NoError(t, repo.Insert(old))
	require.NoError(t, repo.Insert(recent))

	require.NoError(t, repo.DeleteOlderThan(time.Now().Add(-24*time.Hour)))

	latest, err := repo.LatestForTarget(1, 10)
	require.NoError(t, err)
	assert.Len(t, latest, 1)
	assert.Equal(t, int64(2), latest[0].ReportID)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/storage/repositories/... -run TestFarmReport -v
```

Expected: FAIL — `repositories.NewFarmReportRepository` undefined.

- [ ] **Step 3: Implement FarmReportRepository**

Create `internal/storage/repositories/farmreport.go`:

```go
package repositories

import (
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"gorm.io/gorm"
)

type FarmReportRepository struct {
	db *gorm.DB
}

func NewFarmReportRepository(db *gorm.DB) *FarmReportRepository {
	return &FarmReportRepository{db: db}
}

func (r *FarmReportRepository) Insert(report *storage.FarmReport) error {
	return r.db.Create(report).Error
}

func (r *FarmReportRepository) Exists(reportID int64) (bool, error) {
	var count int64
	err := r.db.Model(&storage.FarmReport{}).Where("report_id = ?", reportID).Count(&count).Error
	return count > 0, err
}

func (r *FarmReportRepository) LatestForTarget(targetGameID int64, limit int) ([]storage.FarmReport, error) {
	var reports []storage.FarmReport
	err := r.db.Where("target_game_id = ?", targetGameID).
		Order("reported_at DESC").
		Limit(limit).
		Find(&reports).Error
	return reports, err
}

func (r *FarmReportRepository) DeleteOlderThan(cutoff time.Time) error {
	return r.db.Where("reported_at < ?", cutoff).Delete(&storage.FarmReport{}).Error
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/storage/repositories/... -run TestFarmReport -v
```

Expected: PASS (4 tests).

- [ ] **Step 5: Commit**

```bash
git add internal/storage/repositories/farmreport.go internal/storage/repositories/farmreport_test.go
git commit -m "feat(storage): add FarmReportRepository"
```

---

## Task 3: ParseReport — individual report parser

**Files:**
- Create: `internal/client/parser/report.go`
- Create: `internal/client/parser/report_test.go`
- Uses: `internal/client/parser/testdata/attack_report.html`

From `attack_report.html`, the key selectors are:
- Target game ID: `#attack_info_def .village_anchor[data-id]`
- Own units sent: `#attack_info_att_units tr:eq(1) [data-unit-count]` (row index 1)
- Own units lost: `#attack_info_att_units tr:eq(2) [data-unit-count]` (row index 2)
- Defender count: `#attack_info_def_units tr:eq(1) [data-unit-count]`
- Defender lost: `#attack_info_def_units tr:eq(2) [data-unit-count]`
- Loot: `#attack_results .nowrap` (3 spans: wood, clay, iron)

Expected from `attack_report.html`: target=3796, sent=30, lost=1, wood=11, clay=11, iron=11, hasDefenders=false.

- [ ] **Step 1: Write failing tests**

Create `internal/client/parser/report_test.go`:

```go
package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseReport(t *testing.T) {
	html, err := os.ReadFile("testdata/attack_report.html")
	require.NoError(t, err)

	detail, ok := parser.ParseReport(string(html))
	require.True(t, ok, "ParseReport should succeed")

	assert.Equal(t, int64(3796), detail.TargetGameID)
	assert.Equal(t, 30, detail.OwnSent)
	assert.Equal(t, 1, detail.OwnLost)
	assert.Equal(t, 11, detail.LootWood)
	assert.Equal(t, 11, detail.LootClay)
	assert.Equal(t, 11, detail.LootIron)
	assert.False(t, detail.HasDefenders)
}

func TestParseReport_MissingDefenderTable(t *testing.T) {
	_, ok := parser.ParseReport("<html><body>no report here</body></html>")
	assert.False(t, ok, "ParseReport should return false for non-report HTML")
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/client/parser/... -run TestParseReport -v
```

Expected: FAIL — `parser.ParseReport` undefined.

- [ ] **Step 3: Implement ParseReport**

Create `internal/client/parser/report.go`:

```go
package parser

import (
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// ReportDetail holds the parsed outcome of a single attack report.
type ReportDetail struct {
	TargetGameID int64
	LootWood     int
	LootClay     int
	LootIron     int
	OwnSent      int
	OwnLost      int
	HasDefenders bool
}

// ParseReport extracts attack outcome data from an individual report page.
// Returns (detail, true) on success, (zero, false) if the page is not a valid report.
func ParseReport(html string) (ReportDetail, bool) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ReportDetail{}, false
	}

	defSel := doc.Find("#attack_info_def .village_anchor")
	if defSel.Length() == 0 {
		return ReportDetail{}, false
	}
	targetIDStr, _ := defSel.Attr("data-id")
	targetID, err := strconv.ParseInt(strings.TrimSpace(targetIDStr), 10, 64)
	if err != nil {
		return ReportDetail{}, false
	}

	sumUnitCounts := func(sel *goquery.Selection, rowIdx int) int {
		var total int
		sel.Find("tr").Eq(rowIdx).Find("[data-unit-count]").Each(func(_ int, s *goquery.Selection) {
			n, _ := strconv.Atoi(s.AttrOr("data-unit-count", "0"))
			total += n
		})
		return total
	}

	attUnits := doc.Find("#attack_info_att_units")
	ownSent := sumUnitCounts(attUnits, 1)
	ownLost := sumUnitCounts(attUnits, 2)

	defUnits := doc.Find("#attack_info_def_units")
	defCount := sumUnitCounts(defUnits, 1)
	defLost := sumUnitCounts(defUnits, 2)

	lootWood, lootClay, lootIron := parseLoot(doc)

	return ReportDetail{
		TargetGameID: targetID,
		LootWood:     lootWood,
		LootClay:     lootClay,
		LootIron:     lootIron,
		OwnSent:      ownSent,
		OwnLost:      ownLost,
		HasDefenders: defCount-defLost > 0,
	}, true
}

func parseLoot(doc *goquery.Document) (wood, clay, iron int) {
	nowraps := doc.Find("#attack_results .nowrap")
	if nowraps.Length() < 3 {
		return 0, 0, 0
	}
	parse := func(i int) int {
		n, _ := strconv.Atoi(strings.TrimSpace(nowraps.Eq(i).Text()))
		return n
	}
	return parse(0), parse(1), parse(2)
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/client/parser/... -run TestParseReport -v
```

Expected: PASS (2 tests).

- [ ] **Step 5: Commit**

```bash
git add internal/client/parser/report.go internal/client/parser/report_test.go
git commit -m "feat(parser): add ParseReport for individual attack report pages"
```

---

## Task 4: ParseReportList — report list page parser

**Files:**
- Modify: `internal/client/parser/report.go`
- Modify: `internal/client/parser/report_test.go`

The report list page is `/game.php?village=X&screen=report&mode=attack`. Individual reports are linked with `view=REPORT_ID`. The regex must deduplicate IDs (the delete/forward links on the same page also contain `id=N`, so we only match `view=N`).

> **Note:** No testdata HTML exists for the list page yet. The test below uses synthetic HTML that matches the expected link pattern. Verify against a real list page when available.

- [ ] **Step 1: Add ParseReportList test to `report_test.go`**

Append to `internal/client/parser/report_test.go`:

```go
func TestParseReportList(t *testing.T) {
	html := `<html><body>
		<a href="/game.php?village=3456&amp;screen=report&amp;view=100">Report 1</a>
		<a href="/game.php?village=3456&amp;screen=report&amp;view=200">Report 2</a>
		<a href="/game.php?village=3456&amp;screen=report&amp;mode=attack&amp;action=del_one&amp;id=100&amp;h=abc">Delete</a>
		<a href="/game.php?village=3456&amp;screen=report&amp;view=100">Duplicate</a>
	</body></html>`

	ids := parser.ParseReportList(html)
	assert.Equal(t, []int64{100, 200}, ids, "should deduplicate and exclude delete links")
}

func TestParseReportList_Empty(t *testing.T) {
	ids := parser.ParseReportList("<html><body>no reports</body></html>")
	assert.Empty(t, ids)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/client/parser/... -run TestParseReportList -v
```

Expected: FAIL — `parser.ParseReportList` undefined.

- [ ] **Step 3: Add ParseReportList to report.go**

Append to `internal/client/parser/report.go`:

```go
import "regexp"

var reReportViewLink = regexp.MustCompile(`screen=report[^"]*[?&]view=(\d+)`)

// ParseReportList extracts attack report IDs from the report list page
// (screen=report&mode=attack). Deduplicates IDs.
func ParseReportList(html string) []int64 {
	seen := make(map[int64]bool)
	var ids []int64
	for _, m := range reReportViewLink.FindAllStringSubmatch(html, -1) {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}
```

Note: the `regexp` and `strconv` imports are already present from `ParseReport`. Move both into the same import block at the top of the file.

- [ ] **Step 4: Fix imports — report.go should have a single import block**

The full import block in `report.go`:

```go
import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)
```

- [ ] **Step 5: Run tests to verify they pass**

```bash
go test ./internal/client/parser/... -run "TestParseReport|TestParseReportList" -v
```

Expected: PASS (4 tests).

- [ ] **Step 6: Commit**

```bash
git add internal/client/parser/report.go internal/client/parser/report_test.go
git commit -m "feat(parser): add ParseReportList for attack report list page"
```

---

## Task 5: Config changes

**Files:**
- Modify: `config/config.go`
- Modify: `config/config.example.toml`

- [ ] **Step 1: Add new fields to FarmingConfig**

In `config/config.go`, replace the `FarmingConfig` struct with:

```go
type FarmingConfig struct {
	Radius               int        `toml:"radius"`
	MinPoints            int        `toml:"min_points"`
	MaxPoints            int        `toml:"max_points"`
	MaxTargets           int        `toml:"max_targets"`
	CooldownMinutes      int        `toml:"cooldown_minutes"`
	ReportSyncMinutes    int        `toml:"report_sync_minutes"`
	ReportLookback       int        `toml:"report_lookback"`
	LootHighThreshold    int        `toml:"loot_high_threshold"`
	LootLowThreshold     int        `toml:"loot_low_threshold"`
	CooldownHighMult     float64    `toml:"cooldown_high_multiplier"`
	CooldownLowMult      float64    `toml:"cooldown_low_multiplier"`
	Delays               DelayRange `toml:"delays"`
}
```

- [ ] **Step 2: Add defaults in applyDefaults**

In `config/config.go`, append to `applyDefaults` after the existing farming defaults:

```go
if cfg.Farming.ReportSyncMinutes == 0 {
    cfg.Farming.ReportSyncMinutes = 15
}
if cfg.Farming.ReportLookback == 0 {
    cfg.Farming.ReportLookback = 5
}
if cfg.Farming.LootHighThreshold == 0 {
    cfg.Farming.LootHighThreshold = 500
}
if cfg.Farming.LootLowThreshold == 0 {
    cfg.Farming.LootLowThreshold = 100
}
if cfg.Farming.CooldownHighMult == 0 {
    cfg.Farming.CooldownHighMult = 0.5
}
if cfg.Farming.CooldownLowMult == 0 {
    cfg.Farming.CooldownLowMult = 2.0
}
```

- [ ] **Step 3: Update config.example.toml**

In `config/config.example.toml`, replace the `[farming]` section with:

```toml
[farming]
radius = 20
min_points = 0
max_points = 500
max_targets = 15
cooldown_minutes = 30
report_sync_minutes = 15
report_lookback = 5
loot_high_threshold = 500
loot_low_threshold = 100
cooldown_high_multiplier = 0.5
cooldown_low_multiplier = 2.0
[farming.delays]
min_seconds = 1
max_seconds = 3
```

- [ ] **Step 4: Verify compilation**

```bash
go build ./...
```

Expected: no errors.

- [ ] **Step 5: Commit**

```bash
git add config/config.go config/config.example.toml
git commit -m "feat(config): add farming report feedback config fields"
```

---

## Task 6: ReportSyncAction

**Files:**
- Create: `internal/actions/reportsync.go`

- [ ] **Step 1: Implement ReportSyncAction**

Create `internal/actions/reportsync.go`:

```go
package actions

import (
	"fmt"
	"log/slog"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
)

// ReportSyncAction fetches the attack report list and parses new reports
// for farm targets, storing results in the DB. It is a global periodic
// action called directly by the engine — not a per-village scheduler Action.
type ReportSyncAction struct {
	client  *httpclient.Client
	targets *repositories.FarmTargetRepository
	reports *repositories.FarmReportRepository
}

func NewReportSyncAction(
	client *httpclient.Client,
	targets *repositories.FarmTargetRepository,
	reports *repositories.FarmReportRepository,
) *ReportSyncAction {
	return &ReportSyncAction{client: client, targets: targets, reports: reports}
}

// Sync fetches and processes attack reports. villages must be non-empty;
// the first village's ID is used to construct the report URL.
func (r *ReportSyncAction) Sync(villages []*game.Village) {
	if len(villages) == 0 {
		return
	}
	villageID := villages[0].ID

	html, err := r.client.Get(fmt.Sprintf("/game.php?village=%d&screen=report&mode=attack", villageID))
	if err != nil {
		slog.Warn("report sync: fetch list failed", "err", err)
		return
	}

	reportIDs := parser.ParseReportList(html)
	if len(reportIDs) == 0 {
		return
	}

	allTargets, err := r.targets.All()
	if err != nil {
		slog.Warn("report sync: load targets failed", "err", err)
		return
	}
	targetSet := make(map[int64]bool, len(allTargets))
	for _, t := range allTargets {
		targetSet[t.GameID] = true
	}

	for _, reportID := range reportIDs {
		exists, err := r.reports.Exists(reportID)
		if err != nil {
			slog.Warn("report sync: exists check failed", "id", reportID, "err", err)
			continue
		}
		if exists {
			continue
		}

		reportHTML, err := r.client.Get(fmt.Sprintf("/game.php?village=%d&screen=report&view=%d", villageID, reportID))
		if err != nil {
			slog.Warn("report sync: fetch report failed", "id", reportID, "err", err)
			continue
		}

		detail, ok := parser.ParseReport(reportHTML)
		if !ok {
			continue
		}

		if !targetSet[detail.TargetGameID] {
			// Not one of our farm targets — store the report ID anyway to avoid re-fetching.
			if err := r.reports.Insert(&storage.FarmReport{
				TargetGameID: detail.TargetGameID,
				ReportID:     reportID,
				ReportedAt:   time.Now(),
			}); err != nil {
				slog.Debug("report sync: skip non-target report", "id", reportID)
			}
			continue
		}

		report := &storage.FarmReport{
			TargetGameID: detail.TargetGameID,
			ReportID:     reportID,
			ReportedAt:   time.Now(),
			LootWood:     detail.LootWood,
			LootClay:     detail.LootClay,
			LootIron:     detail.LootIron,
			OwnSent:      detail.OwnSent,
			OwnLost:      detail.OwnLost,
			HasDefenders: detail.HasDefenders,
		}
		if err := r.reports.Insert(report); err != nil {
			slog.Warn("report sync: insert failed", "id", reportID, "err", err)
			continue
		}

		if detail.OwnSent > 0 && float64(detail.OwnLost)/float64(detail.OwnSent) > 0.05 {
			slog.Info("report sync: blocking target due to high losses", "target", detail.TargetGameID,
				"sent", detail.OwnSent, "lost", detail.OwnLost)
			if err := r.targets.BlockTarget(detail.TargetGameID); err != nil {
				slog.Warn("report sync: block target failed", "id", detail.TargetGameID, "err", err)
			}
		}
	}
}
```

- [ ] **Step 2: Verify compilation**

```bash
go build ./...
```

Expected: no errors.

- [ ] **Step 3: Commit**

```bash
git add internal/actions/reportsync.go
git commit -m "feat(actions): add ReportSyncAction for attack report processing"
```

---

## Task 7: FarmAction refactor — tier-based sort

**Files:**
- Modify: `internal/actions/farming.go`
- Modify: `internal/actions/farming_test.go`

Replace the distance sort + cooldown filter with a `nextAvailable`-based sort. Targets are never skipped; lowest `nextAvailable` (most overdue) come first.

- [ ] **Step 1: Write new test for sort behaviour**

Append to `internal/actions/farming_test.go`:

```go
func TestSortByNextAvailable_HighYieldFirst(t *testing.T) {
	now := time.Now()
	cooldown := 60 * time.Minute

	// high-yield target attacked 40min ago → nextAvail = 40min ago + (60min * 0.5) = 10min ago (overdue)
	high := storage.FarmTarget{GameID: 1, LastAttacked: now.Add(-40 * time.Minute)}
	highReports := []storage.FarmReport{
		{LootWood: 300, LootClay: 300, LootIron: 300}, // avg=900 > 500 = high
	}

	// low-yield target attacked 10min ago → nextAvail = 10min ago + (60min * 2.0) = 50min from now (not ready)
	low := storage.FarmTarget{GameID: 2, LastAttacked: now.Add(-10 * time.Minute)}
	lowReports := []storage.FarmReport{
		{LootWood: 10, LootClay: 10, LootIron: 10}, // avg=30 < 100 = low
	}

	ranked := actions.RankTargets(
		[]storage.FarmTarget{low, high},
		map[int64][]storage.FarmReport{1: highReports, 2: lowReports},
		cooldown, 500, 100, 0.5, 2.0,
	)

	require.Len(t, ranked, 2)
	assert.Equal(t, int64(1), ranked[0].GameID, "high-yield overdue target should be first")
	assert.Equal(t, int64(2), ranked[1].GameID, "low-yield not-ready target should be last")
}
```

Add the missing import to the test file:
```go
import (
    "github.com/maartenpeels/tribal-wars-bot/internal/storage"
)
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/actions/... -run TestSortByNextAvailable -v
```

Expected: FAIL — `actions.RankTargets` undefined.

- [ ] **Step 3: Refactor farming.go**

Replace the entire `internal/actions/farming.go` with:

```go
package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
)

var errTargetBlocked = errors.New("target blocked by server")

// FarmTemplateSource provides the active farming unit maps for a village's current stage.
type FarmTemplateSource interface {
	ActiveFarmTemplates(village *game.Village) []map[string]int
}

// FarmAction sends farming attacks against barbarian villages stored in the DB.
type FarmAction struct {
	client             *httpclient.Client
	targets            *repositories.FarmTargetRepository
	reports            *repositories.FarmReportRepository
	troops             FarmTemplateSource
	maxTargets         int
	cooldown           time.Duration
	reportLookback     int
	lootHighThreshold  int
	lootLowThreshold   int
	cooldownHighMult   float64
	cooldownLowMult    float64
	min, max           time.Duration
}

func NewFarmAction(
	client *httpclient.Client,
	targets *repositories.FarmTargetRepository,
	reports *repositories.FarmReportRepository,
	troops FarmTemplateSource,
	maxTargets int,
	cooldown time.Duration,
	reportLookback, lootHighThreshold, lootLowThreshold int,
	cooldownHighMult, cooldownLowMult float64,
	min, max time.Duration,
) *FarmAction {
	return &FarmAction{
		client:            client,
		targets:           targets,
		reports:           reports,
		troops:            troops,
		maxTargets:        maxTargets,
		cooldown:          cooldown,
		reportLookback:    reportLookback,
		lootHighThreshold: lootHighThreshold,
		lootLowThreshold:  lootLowThreshold,
		cooldownHighMult:  cooldownHighMult,
		cooldownLowMult:   cooldownLowMult,
		min:               min,
		max:               max,
	}
}

func (a *FarmAction) Name() string                                { return "Farm" }
func (a *FarmAction) DelayRange() (time.Duration, time.Duration)  { return a.min, a.max }

func (a *FarmAction) Run(_ context.Context, village *game.Village) (Result, error) {
	farmTemplates := a.troops.ActiveFarmTemplates(village)
	if len(farmTemplates) == 0 {
		return Result{Success: true, Message: "no farm templates for current stage", NextRun: 30 * time.Minute}, nil
	}

	body, err := a.client.Get(fmt.Sprintf("/game.php?village=%d&screen=place&mode=units", village.ID))
	if err != nil {
		return Result{}, fmt.Errorf("farm: fetch units: %w", err)
	}
	parser.TryUpdateVillage(body, village)

	allTargets, err := a.targets.All()
	if err != nil {
		return Result{}, fmt.Errorf("farm: load targets: %w", err)
	}
	if len(allTargets) == 0 {
		return Result{Success: true, Message: "no farm targets discovered yet", NextRun: a.cooldown}, nil
	}

	reportsByTarget := make(map[int64][]storage.FarmReport, len(allTargets))
	for _, t := range allTargets {
		reps, _ := a.reports.LatestForTarget(t.GameID, a.reportLookback)
		reportsByTarget[t.GameID] = reps
	}

	ranked := RankTargets(allTargets, reportsByTarget, a.cooldown,
		a.lootHighThreshold, a.lootLowThreshold, a.cooldownHighMult, a.cooldownLowMult)

	limit := min(a.maxTargets, len(ranked))

	sent := 0
	for _, target := range ranked[:limit] {
		for _, tmpl := range farmTemplates {
			if !a.hasUnits(village, tmpl) {
				continue
			}
			if err := a.attack(village, target, tmpl); err != nil {
				if errors.Is(err, errTargetBlocked) {
					slog.Info("farm: blocking target permanently", "target", target.GameID)
					if berr := a.targets.BlockTarget(target.GameID); berr != nil {
						slog.Warn("farm: block target failed", "id", target.GameID, "err", berr)
					}
				} else {
					slog.Warn("farm: attack failed", "target", target.GameID, "err", err)
				}
				break
			}
			for unit, count := range tmpl {
				village.Units[unit] -= count
			}
			if err := a.targets.MarkAttacked(target.GameID); err != nil {
				slog.Warn("farm: mark attacked failed", "id", target.GameID, "err", err)
			}
			sent++
			break
		}
	}

	return Result{
		Success: true,
		Message: fmt.Sprintf("sent %d/%d farm attacks", sent, limit),
		NextRun: a.cooldown,
	}, nil
}

// RankTargets sorts farm targets by nextAvailable time ascending (most overdue first).
// Exported so it can be tested independently.
func RankTargets(
	targets []storage.FarmTarget,
	reportsByTarget map[int64][]storage.FarmReport,
	cooldown time.Duration,
	lootHighThreshold, lootLowThreshold int,
	cooldownHighMult, cooldownLowMult float64,
) []storage.FarmTarget {
	type ranked struct {
		t    storage.FarmTarget
		next time.Time
	}
	rs := make([]ranked, len(targets))
	for i, t := range targets {
		mult := tierMultiplier(lootTier(reportsByTarget[t.GameID], lootHighThreshold, lootLowThreshold),
			cooldownHighMult, cooldownLowMult)
		next := t.LastAttacked.Add(time.Duration(float64(cooldown) * mult))
		rs[i] = ranked{t, next}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].next.Before(rs[j].next) })
	out := make([]storage.FarmTarget, len(rs))
	for i, r := range rs {
		out[i] = r.t
	}
	return out
}

type lootTierVal int

const (
	tierLow    lootTierVal = iota
	tierNormal lootTierVal = iota
	tierHigh   lootTierVal = iota
)

func lootTier(reports []storage.FarmReport, highThreshold, lowThreshold int) lootTierVal {
	if len(reports) == 0 {
		return tierLow
	}
	var total int
	for _, r := range reports {
		total += r.LootWood + r.LootClay + r.LootIron
	}
	avg := total / len(reports)
	switch {
	case avg >= highThreshold:
		return tierHigh
	case avg < lowThreshold:
		return tierLow
	default:
		return tierNormal
	}
}

func tierMultiplier(tier lootTierVal, highMult, lowMult float64) float64 {
	switch tier {
	case tierHigh:
		return highMult
	case tierLow:
		return lowMult
	default:
		return 1.0
	}
}

func (a *FarmAction) hasUnits(village *game.Village, tmpl map[string]int) bool {
	for unit, need := range tmpl {
		if village.Units[unit] < need {
			return false
		}
	}
	return true
}

func (a *FarmAction) attack(from *game.Village, target storage.FarmTarget, units map[string]int) error {
	preURL := fmt.Sprintf("/game.php?village=%d&screen=place&target=%d", from.ID, target.GameID)
	preHTML, err := a.client.Get(preURL)
	if err != nil {
		return fmt.Errorf("attack %d get: %w", target.GameID, err)
	}

	data := url.Values{}
	for k, v := range parser.ExtractFormFields(preHTML) {
		data.Set(k, v)
	}
	for unit, count := range units {
		data.Set(unit, strconv.Itoa(count))
	}
	data.Set("x", strconv.Itoa(target.X))
	data.Set("y", strconv.Itoa(target.Y))
	data.Set("target_type", "coord")
	data.Set("attack", "Aanvallen")

	confirmURL := fmt.Sprintf("/game.php?village=%d&screen=place&try=confirm", from.ID)
	confirmHTML, err := a.client.Post(confirmURL, data)
	if err != nil {
		return fmt.Errorf("attack %d confirm: %w", target.GameID, err)
	}
	if strings.Contains(confirmHTML, `class="error_box"`) {
		return fmt.Errorf("attack %d: %w", target.GameID, errTargetBlocked)
	}

	confirmData := url.Values{}
	for k, v := range parser.ExtractFormFields(confirmHTML) {
		if k == "support" {
			continue
		}
		confirmData.Set(k, v)
	}
	confirmData.Set("building", "main")
	confirmData.Set("h", a.client.LastH())
	if confirmData.Get("x") == "" {
		confirmData.Set("x", strconv.Itoa(target.X))
	}

	sendURL := fmt.Sprintf("/game.php?village=%d&screen=place&ajaxaction=popup_command", from.ID)
	sendResp, err := a.client.PostAjax(sendURL, confirmData)
	if err != nil {
		return fmt.Errorf("attack %d send: %w", target.GameID, err)
	}
	slog.Debug("farm: send response", "village", from.Name, "target", target.GameID, "response", truncate(sendResp, 200))
	if errMsg := parser.ExtractServerError(sendResp); errMsg != "" {
		return fmt.Errorf("attack %d: %s", target.GameID, errMsg)
	}
	return nil
}

// sortByDistance is kept for reference but no longer used by Run.
func sortByDistance(targets []storage.FarmTarget, fromX, fromY int) []storage.FarmTarget {
	dist := func(t storage.FarmTarget) float64 {
		return math.Sqrt(math.Pow(float64(t.X-fromX), 2) + math.Pow(float64(t.Y-fromY), 2))
	}
	sorted := make([]storage.FarmTarget, len(targets))
	copy(sorted, targets)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && dist(sorted[j]) < dist(sorted[j-1]); j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	return sorted
}
```

- [ ] **Step 4: Update existing farming test**

In `internal/actions/farming_test.go`, add missing imports and update the existing `TestFarmAction_NoTemplates_ReturnsEarlyWithMessage` test — the `NewFarmAction` signature changed. Replace the constructor call:

```go
// Old:
action := actions.NewFarmAction(nil, nil, &fakeFarmTemplateSource{}, 10, time.Minute, time.Second, 5*time.Second)

// New:
action := actions.NewFarmAction(nil, nil, nil, &fakeFarmTemplateSource{}, 10, time.Minute, 5, 500, 100, 0.5, 2.0, time.Second, 5*time.Second)
```

Also add the import for `storage`:
```go
"github.com/maartenpeels/tribal-wars-bot/internal/storage"
```

- [ ] **Step 5: Run all farming tests**

```bash
go test ./internal/actions/... -v
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/actions/farming.go internal/actions/farming_test.go
git commit -m "feat(farming): replace distance sort with tier-based nextAvailable sort"
```

---

## Task 8: Engine wiring + main.go

**Files:**
- Modify: `internal/engine/engine.go`
- Modify: `cmd/twb/main.go`

- [ ] **Step 1: Add reportSync to Engine**

In `internal/engine/engine.go`, update the `Engine` struct and `New` function:

```go
type Engine struct {
	discoverer      *Discoverer
	mapDiscoverer   *MapDiscoverer
	scheduler       *scheduler.Scheduler
	villages        *repositories.VillageRepository
	actions         []actions.Action
	reportSync      *actions.ReportSyncAction
	reportSyncEvery time.Duration
	lastVillages    []*game.Village
	syncEvery       time.Duration
	updates         chan []*game.Village
	authNeeded      chan<- struct{}
	authDone        <-chan struct{}
}

func New(
	d *Discoverer,
	md *MapDiscoverer,
	s *scheduler.Scheduler,
	villages *repositories.VillageRepository,
	acts []actions.Action,
	reportSync *actions.ReportSyncAction,
	reportSyncEvery time.Duration,
	syncEvery time.Duration,
	authNeeded chan<- struct{},
	authDone <-chan struct{},
) *Engine {
	return &Engine{
		discoverer:      d,
		mapDiscoverer:   md,
		scheduler:       s,
		villages:        villages,
		actions:         acts,
		reportSync:      reportSync,
		reportSyncEvery: reportSyncEvery,
		syncEvery:       syncEvery,
		updates:         make(chan []*game.Village, 1),
		authNeeded:      authNeeded,
		authDone:        authDone,
	}
}
```

- [ ] **Step 2: Update Engine.Run to add report sync ticker**

Replace the `Run` method in `engine.go`:

```go
func (e *Engine) Run(ctx context.Context) {
	villages, err := e.syncWithReAuth(ctx)
	if err != nil {
		return
	}
	e.lastVillages = villages
	e.publish(villages)
	e.enqueueAll(villages)
	e.syncMap(villages)
	if e.reportSync != nil {
		go e.reportSync.Sync(villages)
	}

	ticker := time.NewTicker(e.syncEvery)
	defer ticker.Stop()
	reportTicker := time.NewTicker(e.reportSyncEvery)
	defer reportTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			villages, err = e.syncWithReAuth(ctx)
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					slog.Error("village sync failed", "err", err)
				}
				continue
			}
			e.lastVillages = villages
			e.publish(villages)
			e.syncMap(villages)
		case <-reportTicker.C:
			if e.reportSync != nil {
				go e.reportSync.Sync(e.lastVillages)
			}
		}
	}
}
```

- [ ] **Step 3: Update main.go**

In `cmd/twb/main.go`, after the `farmTargets` repo, add:

```go
farmReports := repositories.NewFarmReportRepository(db)
```

Update the `farmAction` construction:

```go
f := cfg.Farming
farmAction := actions.NewFarmAction(
    client,
    farmTargets,
    farmReports,
    troopsAction,
    f.MaxTargets,
    min(f.CooldownMinutes),
    f.ReportLookback,
    f.LootHighThreshold,
    f.LootLowThreshold,
    f.CooldownHighMult,
    f.CooldownLowMult,
    sec(f.Delays.MinSeconds),
    sec(f.Delays.MaxSeconds),
)
```

Add `reportSyncAction` after `farmAction`:

```go
reportSyncAction := actions.NewReportSyncAction(client, farmTargets, farmReports)
```

Update the `engine.New` call to pass the new fields:

```go
eng := engine.New(
    discoverer,
    mapDiscoverer,
    sched,
    villages,
    []actions.Action{buildAction, troopsAction, scavengeAction, farmAction},
    reportSyncAction,
    min(f.ReportSyncMinutes),
    min(cfg.Engine.VillageSyncMinutes),
    authNeeded,
    authDone,
)
```

- [ ] **Step 4: Verify compilation and tests**

```bash
go build ./... && go test ./...
```

Expected: all pass, no errors.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/engine.go cmd/twb/main.go
git commit -m "feat(engine): wire ReportSyncAction as periodic global ticker"
```

---

## Self-Review Notes

- `sortByDistance` is kept but unused — remove it if linting complains, or leave it since it doesn't affect correctness (the `math` import is used elsewhere... wait, no: with `sortByDistance` removed from callers, the `math` import would be unused). **Fix:** remove `sortByDistance` function and the `"math"` import from `farming.go` in Task 7 step 3.
- `FarmReportRepository.Exists` is tested but `LatestForTarget` order is DESC by `reported_at` — matches spec requirement for rolling average of recent reports. ✓
- `RankTargets` is exported solely for testing; everything else it calls (`lootTier`, `tierMultiplier`) is package-private. ✓
- Targets with `LastAttacked.IsZero()` (never attacked): `nextAvailable = zero_time + offset ≈ very old` → sorts first. Correct, they should be attacked first. ✓
