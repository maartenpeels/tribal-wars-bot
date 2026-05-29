package repositories

import (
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

func (r *VillageRepository) Upsert(v *storage.Village) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "game_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "x", "y", "buildings", "units", "last_synced"}),
	}).Create(v).Error
}
