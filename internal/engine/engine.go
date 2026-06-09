package engine

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/actions"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
)

// Engine orchestrates village discovery and action scheduling.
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

// Updates returns a channel that receives the latest village list after each sync.
func (e *Engine) Updates() <-chan []*game.Village {
	return e.updates
}

// Run starts the engine loop. Blocks until ctx is cancelled.
// Actions are enqueued once at startup; they self-reschedule via NextRun.
// The periodic sync refreshes village state and re-discovers farm targets.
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

// syncWithReAuth calls Sync and, on session expiry, signals authNeeded and waits
// for authDone before retrying. Returns when sync succeeds or ctx is cancelled.
func (e *Engine) syncWithReAuth(ctx context.Context) ([]*game.Village, error) {
	for {
		villages, err := e.discoverer.Sync()
		if err == nil {
			return villages, nil
		}
		if errors.Is(err, parser.ErrSessionExpired) && e.authNeeded != nil {
			slog.Warn("session expired — waiting for new cookie")
			select {
			case e.authNeeded <- struct{}{}:
			default:
			}
			select {
			case <-e.authDone:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		slog.Error("village sync failed", "err", err)
		return nil, err
	}
}

func (e *Engine) syncMap(villages []*game.Village) {
	if e.mapDiscoverer == nil {
		return
	}
	if err := e.mapDiscoverer.Sync(villages); err != nil {
		slog.Error("map discovery failed", "err", err)
	}
}

func (e *Engine) publish(villages []*game.Village) {
	select {
	case e.updates <- villages:
	case <-e.updates:
		e.updates <- villages
	}
}

func (e *Engine) enqueueAll(villages []*game.Village) {
	for _, v := range villages {
		for _, act := range e.actions {
			e.scheduler.Enqueue(scheduler.Task{VillageID: v.ID, VillageName: v.Name, Action: act})
		}
	}
}
