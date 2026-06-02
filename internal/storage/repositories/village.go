package repositories

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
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

// GetByGameID loads a village from the DB and converts it to the domain type.
func (r *VillageRepository) GetByGameID(gameID int64) (*game.Village, error) {
	var row storage.Village
	if err := r.db.Where("game_id = ?", gameID).First(&row).Error; err != nil {
		return nil, fmt.Errorf("village %d: %w", gameID, err)
	}
	return toGame(&row)
}

func toGame(row *storage.Village) (*game.Village, error) {
	var buildings map[string]int
	if err := json.Unmarshal([]byte(row.Buildings), &buildings); err != nil {
		buildings = map[string]int{}
	}
	var units map[string]int
	if err := json.Unmarshal([]byte(row.Units), &units); err != nil {
		units = map[string]int{}
	}
	var unitsTotal map[string]int
	if err := json.Unmarshal([]byte(row.UnitsTotal), &unitsTotal); err != nil {
		unitsTotal = map[string]int{}
	}
	return &game.Village{
		ID:         row.GameID,
		Name:       row.Name,
		X:          row.X,
		Y:          row.Y,
		Buildings:  buildings,
		Units:      units,
		UnitsTotal: unitsTotal,
	}, nil
}

// UpsertFromGame serializes v's Buildings, Units, and UnitsTotal to JSON and upserts the record.
// Units and UnitsTotal are only updated when v.Units is non-nil; nil means the caller had no
// troop data (e.g. a page that doesn't show troops) and the stored value should be preserved.
func (r *VillageRepository) UpsertFromGame(v *game.Village) error {
	buildings, err := json.Marshal(v.Buildings)
	if err != nil {
		return fmt.Errorf("marshal buildings: %w", err)
	}

	row := &storage.Village{
		GameID:     v.ID,
		Name:       v.Name,
		X:          v.X,
		Y:          v.Y,
		Buildings:  string(buildings),
		Units:      "null",
		UnitsTotal: "null",
		LastSynced: time.Now(),
	}
	updateCols := []string{"name", "x", "y", "buildings", "last_synced"}

	if v.Units != nil {
		units, err := json.Marshal(v.Units)
		if err != nil {
			return fmt.Errorf("marshal units: %w", err)
		}
		unitsTotal, err := json.Marshal(v.UnitsTotal)
		if err != nil {
			return fmt.Errorf("marshal units_total: %w", err)
		}
		row.Units = string(units)
		row.UnitsTotal = string(unitsTotal)
		updateCols = append(updateCols, "units", "units_total")
	}

	return r.Upsert(row, updateCols)
}

func (r *VillageRepository) Upsert(v *storage.Village, updateCols []string) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "game_id"}},
		DoUpdates: clause.AssignmentColumns(updateCols),
	}).Create(v).Error
}
