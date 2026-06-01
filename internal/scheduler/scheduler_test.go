package scheduler_test

import (
	"context"
	"testing"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/actions"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubVillageStore returns a fixed village for any ID and silently drops saves.
type stubVillageStore struct {
	village *game.Village
}

func (s *stubVillageStore) GetByGameID(_ int64) (*game.Village, error) {
	return s.village, nil
}

func (s *stubVillageStore) UpsertFromGame(_ *game.Village) error { return nil }

// recordingAction signals ran each time Run is called and returns a fixed NextRun.
type recordingAction struct {
	name    string
	ran     chan struct{}
	nextRun time.Duration
}

func (a *recordingAction) Name() string { return a.name }
func (a *recordingAction) DelayRange() (time.Duration, time.Duration) {
	return a.nextRun, a.nextRun
}
func (a *recordingAction) Run(_ context.Context, _ *game.Village) (actions.Result, error) {
	select {
	case a.ran <- struct{}{}:
	default:
	}
	return actions.Result{NextRun: a.nextRun}, nil
}

func newSched(bufferSize int) *scheduler.Scheduler {
	store := &stubVillageStore{village: &game.Village{ID: 1, Name: "Alpha"}}
	return scheduler.New(bufferSize, store)
}

func TestScheduler_Pending_ShowsTaskAwaitingRerun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sched := newSched(10)
	act := &recordingAction{
		name:    "Farm",
		ran:     make(chan struct{}, 1),
		nextRun: 10 * time.Second, // long wait so it stays in pending
	}

	sched.Enqueue(scheduler.Task{VillageID: 1, VillageName: "Alpha", Action: act})
	go sched.Run(ctx)

	select {
	case <-act.ran:
	case <-time.After(time.Second):
		t.Fatal("action did not run within 1s")
	}
	// Give execute() time to push to the heap after Run() returns.
	time.Sleep(20 * time.Millisecond)

	pending := sched.Pending()
	require.Len(t, pending, 1)
	assert.Equal(t, "Farm", pending[0].Task.Action.Name())
	assert.WithinDuration(t, time.Now().Add(10*time.Second), pending[0].ResumeAt, 2*time.Second)
}

func TestScheduler_RerunsTaskAfterNextRunDelay(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sched := newSched(10)
	act := &recordingAction{
		name:    "Farm",
		ran:     make(chan struct{}, 10),
		nextRun: 20 * time.Millisecond,
	}

	sched.Enqueue(scheduler.Task{VillageID: 1, VillageName: "Alpha", Action: act})
	go sched.Run(ctx)

	for i := range 3 {
		select {
		case <-act.ran:
		case <-time.After(2 * time.Second):
			t.Fatalf("action did not complete run %d within timeout", i+1)
		}
	}
}

func TestScheduler_ContextCancelStopsRescheduling(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	sched := newSched(10)
	act := &recordingAction{
		name:    "Farm",
		ran:     make(chan struct{}, 10),
		nextRun: 50 * time.Millisecond,
	}

	sched.Enqueue(scheduler.Task{VillageID: 1, VillageName: "Alpha", Action: act})
	go sched.Run(ctx)

	// Wait for the first run then cancel.
	select {
	case <-act.ran:
	case <-time.After(time.Second):
		t.Fatal("action did not run within 1s")
	}
	cancel()

	// Drain any run that was already in flight.
	time.Sleep(10 * time.Millisecond)
	for len(act.ran) > 0 {
		<-act.ran
	}

	// No further runs should arrive after the drain.
	time.Sleep(150 * time.Millisecond)
	assert.Empty(t, act.ran, "action ran again after context was cancelled")
}
