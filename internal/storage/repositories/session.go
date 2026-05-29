package repositories

import (
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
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
