package repositories_test

import (
	"testing"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFarmReportRepository_InsertAndLatest(t *testing.T) {
	db, err := storage.Open(":memory:")
	require.NoError(t, err)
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
	db, err := storage.Open(":memory:")
	require.NoError(t, err)
	repo := repositories.NewFarmReportRepository(db)

	r := &storage.FarmReport{TargetGameID: 1, ReportID: 100, ReportedAt: time.Now()}
	require.NoError(t, repo.Insert(r))

	r2 := &storage.FarmReport{TargetGameID: 1, ReportID: 100, ReportedAt: time.Now()}
	err = repo.Insert(r2)
	assert.Error(t, err, "duplicate ReportID should fail")
}

func TestFarmReportRepository_Exists(t *testing.T) {
	db, err := storage.Open(":memory:")
	require.NoError(t, err)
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
	db, err := storage.Open(":memory:")
	require.NoError(t, err)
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

	// Verify hard-delete: rows should be physically gone, not just soft-deleted
	var count int64
	db.Model(&storage.FarmReport{}).Unscoped().Where("target_game_id = ?", 1).Count(&count)
	assert.Equal(t, int64(1), count, "old report should be physically deleted, not soft-deleted")
}
