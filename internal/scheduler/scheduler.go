package scheduler

import (
	"container/heap"
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"net"
	"sync"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/actions"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// VillageStore is the persistence layer the scheduler uses to load and save village state.
type VillageStore interface {
	GetByGameID(id int64) (*game.Village, error)
	UpsertFromGame(v *game.Village) error
}

// Task pairs an action with the village it should run against.
type Task struct {
	VillageID   int64
	VillageName string
	Action      actions.Action
}

// PendingTask is an entry in the delay queue with its scheduled resume time.
type PendingTask struct {
	Task     Task
	ResumeAt time.Time
}

// pendingTask is the internal heap element.
type pendingTask struct {
	task     Task
	resumeAt time.Time
}

type pendingHeap []pendingTask

func (h pendingHeap) Len() int            { return len(h) }
func (h pendingHeap) Less(i, j int) bool { return h[i].resumeAt.Before(h[j].resumeAt) }
func (h pendingHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *pendingHeap) Push(x any)        { *h = append(*h, x.(pendingTask)) }
func (h *pendingHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// Scheduler runs tasks sequentially, one at a time. Before each task it loads
// fresh village state from the store; after each task it persists updates back.
// A single internal goroutine manages all pending delays via a min-heap.
type Scheduler struct {
	queue    chan Task
	events   chan Event
	villages VillageStore
	mu       sync.Mutex
	pending  pendingHeap
	wake     chan struct{} // signals requeueLoop when a new item is pushed
}

func New(bufferSize int, villages VillageStore) *Scheduler {
	return &Scheduler{
		queue:    make(chan Task, bufferSize),
		events:   make(chan Event, 64),
		villages: villages,
		wake:     make(chan struct{}, 1),
	}
}

// Events returns the read-only event channel.
func (s *Scheduler) Events() <-chan Event {
	return s.events
}

// Enqueue adds a task to the queue (non-blocking; drops if full).
func (s *Scheduler) Enqueue(t Task) {
	select {
	case s.queue <- t:
	default:
		slog.Warn("scheduler queue full, dropping task", "action", t.Action.Name(), "village", t.VillageName)
	}
}

// Pending returns a snapshot of all tasks currently waiting to be re-run.
func (s *Scheduler) Pending() []PendingTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]PendingTask, len(s.pending))
	for i, pt := range s.pending {
		result[i] = PendingTask{Task: pt.task, ResumeAt: pt.resumeAt}
	}
	return result
}

// Run starts the scheduler loop. Blocks until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	go s.requeueLoop(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case task := <-s.queue:
			s.execute(ctx, task)
		}
	}
}

// requeueLoop is the single goroutine that watches the min-heap and re-enqueues
// tasks when their resumeAt time arrives.
func (s *Scheduler) requeueLoop(ctx context.Context) {
	for {
		s.mu.Lock()
		if len(s.pending) == 0 {
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			}
			continue
		}
		delay := time.Until(s.pending[0].resumeAt)
		s.mu.Unlock()

		if delay <= 0 {
			s.mu.Lock()
			if len(s.pending) > 0 {
				pt := heap.Pop(&s.pending).(pendingTask)
				s.mu.Unlock()
				s.Enqueue(pt.task)
			} else {
				s.mu.Unlock()
			}
			continue
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			s.mu.Lock()
			if len(s.pending) > 0 {
				pt := heap.Pop(&s.pending).(pendingTask)
				s.mu.Unlock()
				s.Enqueue(pt.task)
			} else {
				s.mu.Unlock()
			}
		case <-s.wake:
			// A new item with a possibly earlier deadline was pushed; restart loop.
			timer.Stop()
		}
	}
}

func (s *Scheduler) execute(ctx context.Context, task Task) {
	s.emit(Event{
		Type:        EventActionStarted,
		VillageID:   task.VillageID,
		VillageName: task.VillageName,
		ActionName:  task.Action.Name(),
		Time:        time.Now(),
	})

	village, err := s.villages.GetByGameID(task.VillageID)
	if err != nil {
		slog.Error("scheduler: load village failed", "village", task.VillageName, "err", err)
		s.reschedule(task, randomDelay(task.Action.DelayRange()))
		return
	}

	var result actions.Result
	err = retryTransient(func() error {
		var e error
		result, e = task.Action.Run(ctx, village)
		return e
	})

	if err != nil {
		s.emit(Event{
			Type:        EventActionFailed,
			VillageID:   task.VillageID,
			VillageName: task.VillageName,
			ActionName:  task.Action.Name(),
			Message:     err.Error(),
			Time:        time.Now(),
		})
	} else if result.Message != "" {
		s.emit(Event{
			Type:        EventActionCompleted,
			VillageID:   task.VillageID,
			VillageName: task.VillageName,
			ActionName:  task.Action.Name(),
			Message:     result.Message,
			Time:        time.Now(),
		})
	}

	if saveErr := s.villages.UpsertFromGame(village); saveErr != nil {
		slog.Warn("scheduler: persist village failed", "village", task.VillageName, "err", saveErr)
	}

	nextRun := result.NextRun
	if nextRun == 0 {
		nextRun = randomDelay(task.Action.DelayRange())
	}

	now := time.Now()
	resumeAt := now.Add(nextRun)
	s.emit(Event{
		Type:        EventDelaying,
		VillageID:   task.VillageID,
		VillageName: task.VillageName,
		ActionName:  task.Action.Name(),
		Message:     nextRun.Round(time.Second).String(),
		Time:        now,
		ResumeAt:    resumeAt,
	})

	s.reschedule(task, nextRun)
}

func (s *Scheduler) reschedule(task Task, delay time.Duration) {
	resumeAt := time.Now().Add(delay)
	s.mu.Lock()
	heap.Push(&s.pending, pendingTask{task: task, resumeAt: resumeAt})
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Scheduler) emit(e Event) {
	select {
	case s.events <- e:
	default:
	}
}

func randomDelay(min, max time.Duration) time.Duration {
	if max <= min {
		return min
	}
	return min + time.Duration(rand.Int63n(int64(max-min)))
}

func retryTransient(fn func() error) error {
	var err error
	for attempt := range 3 {
		err = fn()
		if err == nil {
			return nil
		}
		if !isTransient(err) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 2 * time.Second)
	}
	return fmt.Errorf("failed after 3 attempts: %w", err)
}

func isTransient(err error) bool {
	var netErr net.Error
	if netErr, ok := err.(net.Error); ok {
		return netErr.Timeout()
	}
	_ = netErr
	return false
}
