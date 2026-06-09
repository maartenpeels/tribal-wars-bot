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
	return r.db.Unscoped().Where("reported_at < ?", cutoff).Delete(&storage.FarmReport{}).Error
}
