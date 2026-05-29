package repositories

import (
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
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
