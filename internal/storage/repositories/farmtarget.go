package repositories

import (
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FarmTargetRepository struct {
	db *gorm.DB
}

func NewFarmTargetRepository(db *gorm.DB) *FarmTargetRepository {
	return &FarmTargetRepository{db: db}
}

func (r *FarmTargetRepository) All() ([]storage.FarmTarget, error) {
	var targets []storage.FarmTarget
	return targets, r.db.Find(&targets).Error
}

func (r *FarmTargetRepository) Upsert(t *storage.FarmTarget) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "game_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "x", "y", "points"}),
	}).Create(t).Error
}

// MarkAttacked updates the last_attacked timestamp for a target.
func (r *FarmTargetRepository) MarkAttacked(gameID int64) error {
	return r.db.Model(&storage.FarmTarget{}).
		Where("game_id = ?", gameID).
		Update("last_attacked", time.Now()).Error
}

// DeleteStale removes targets that were discovered before the given cutoff,
// used to prune villages that have since been claimed by players.
func (r *FarmTargetRepository) DeleteStale(before time.Time) error {
	return r.db.Where("updated_at < ?", before).Delete(&storage.FarmTarget{}).Error
}
