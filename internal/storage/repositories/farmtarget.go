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
	cutoff := time.Now().Add(-24 * time.Hour)
	return targets, r.db.Where("blocked_at IS NULL OR blocked_at < ?", cutoff).Find(&targets).Error
}

// BlockTarget stamps a target as currently unattackable; it will be retried after 24 h.
func (r *FarmTargetRepository) BlockTarget(gameID int64) error {
	now := time.Now()
	return r.db.Model(&storage.FarmTarget{}).
		Where("game_id = ?", gameID).
		Update("blocked_at", now).Error
}

// MarkAttacked updates the last_attacked timestamp and clears any block (successful attack proves the target is reachable).
func (r *FarmTargetRepository) MarkAttacked(gameID int64) error {
	return r.db.Model(&storage.FarmTarget{}).
		Where("game_id = ?", gameID).
		Updates(map[string]any{"last_attacked": time.Now(), "blocked_at": nil}).Error
}

func (r *FarmTargetRepository) Upsert(t *storage.FarmTarget) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "game_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "x", "y", "points"}),
	}).Create(t).Error
}

// DeleteStale removes targets that were discovered before the given cutoff,
// used to prune villages that have since been claimed by players.
func (r *FarmTargetRepository) DeleteStale(before time.Time) error {
	return r.db.Where("updated_at < ?", before).Delete(&storage.FarmTarget{}).Error
}
