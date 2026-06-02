package repositories_test

import (
	"encoding/json"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVillageRepository_UpsertFromGame_SerializesAndPersistsData(t *testing.T) {
	db, err := storage.Open(":memory:")
	require.NoError(t, err)
	repo := repositories.NewVillageRepository(db)

	v := &game.Village{
		ID:        42,
		Name:      "My Village",
		X:         100,
		Y:         200,
		Buildings: map[string]int{"barracks": 3, "main": 5},
		Units:     map[string]int{"spear": 50, "sword": 20},
	}

	require.NoError(t, repo.UpsertFromGame(v))

	all, err := repo.All()
	require.NoError(t, err)
	require.Len(t, all, 1)

	got := all[0]
	assert.Equal(t, int64(42), got.GameID)
	assert.Equal(t, "My Village", got.Name)
	assert.Equal(t, 100, got.X)
	assert.Equal(t, 200, got.Y)

	var buildings map[string]int
	require.NoError(t, json.Unmarshal([]byte(got.Buildings), &buildings))
	assert.Equal(t, v.Buildings, buildings)

	var units map[string]int
	require.NoError(t, json.Unmarshal([]byte(got.Units), &units))
	assert.Equal(t, v.Units, units)
}

func TestVillageRepository_UpsertFromGame_NilUnitsPreservesStoredTroops(t *testing.T) {
	db, err := storage.Open(":memory:")
	require.NoError(t, err)
	repo := repositories.NewVillageRepository(db)

	// First upsert: farming action populates troops.
	v := &game.Village{
		ID:         42,
		Name:       "My Village",
		Buildings:  map[string]int{"main": 1},
		Units:      map[string]int{"spear": 80},
		UnitsTotal: map[string]int{"spear": 100},
	}
	require.NoError(t, repo.UpsertFromGame(v))

	// Second upsert: discovery sync has nil units (overview page has no troop data).
	v2 := &game.Village{
		ID:        42,
		Name:      "My Village",
		Buildings: map[string]int{"main": 2},
		Units:     nil,
	}
	require.NoError(t, repo.UpsertFromGame(v2))

	all, err := repo.All()
	require.NoError(t, err)
	require.Len(t, all, 1)

	// Buildings updated, units preserved.
	var buildings map[string]int
	require.NoError(t, json.Unmarshal([]byte(all[0].Buildings), &buildings))
	assert.Equal(t, 2, buildings["main"])

	var units map[string]int
	require.NoError(t, json.Unmarshal([]byte(all[0].Units), &units))
	assert.Equal(t, 80, units["spear"])
}

func TestVillageRepository_UpsertFromGame_UpdatesExistingRecord(t *testing.T) {
	db, err := storage.Open(":memory:")
	require.NoError(t, err)
	repo := repositories.NewVillageRepository(db)

	v := &game.Village{
		ID:        42,
		Name:      "My Village",
		Buildings: map[string]int{"main": 1},
		Units:     map[string]int{},
	}
	require.NoError(t, repo.UpsertFromGame(v))

	v.Buildings["main"] = 5
	require.NoError(t, repo.UpsertFromGame(v))

	all, err := repo.All()
	require.NoError(t, err)
	require.Len(t, all, 1)

	var buildings map[string]int
	require.NoError(t, json.Unmarshal([]byte(all[0].Buildings), &buildings))
	assert.Equal(t, 5, buildings["main"])
}
