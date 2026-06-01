package ui_test

import (
	"context"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/maartenpeels/tribal-wars-bot/internal/ui"
	"github.com/maartenpeels/tribal-wars-bot/internal/ui/views"
)

type fakeSender struct{ msgs chan tea.Msg }

func (f *fakeSender) Send(msg tea.Msg) { f.msgs <- msg }

func recv(t *testing.T, ch chan tea.Msg) tea.Msg {
	t.Helper()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for message")
		return nil
	}
}

func TestDispatcher_ForwardsSchedulerEvent(t *testing.T) {
	events := make(chan scheduler.Event, 1)
	villages := make(chan []*game.Village, 1)
	logs := make(chan views.LogEntry, 1)
	sender := &fakeSender{msgs: make(chan tea.Msg, 10)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ui.NewDispatcher(events, villages, logs, nil).Run(ctx, sender)

	ev := scheduler.Event{Type: scheduler.EventActionStarted, ActionName: "build"}
	events <- ev

	msg := recv(t, sender.msgs)
	got, ok := msg.(ui.EngineEventMsg)
	if !ok {
		t.Fatalf("expected EngineEventMsg, got %T", msg)
	}
	if got.Event != ev {
		t.Fatalf("event mismatch: got %v, want %v", got.Event, ev)
	}
}

func TestDispatcher_ForwardsVillageUpdate(t *testing.T) {
	events := make(chan scheduler.Event, 1)
	villages := make(chan []*game.Village, 1)
	logs := make(chan views.LogEntry, 1)
	sender := &fakeSender{msgs: make(chan tea.Msg, 10)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ui.NewDispatcher(events, villages, logs, nil).Run(ctx, sender)

	vs := []*game.Village{{ID: 42, Name: "Rome"}}
	villages <- vs

	msg := recv(t, sender.msgs)
	got, ok := msg.(ui.VillagesUpdatedMsg)
	if !ok {
		t.Fatalf("expected VillagesUpdatedMsg, got %T", msg)
	}
	if len(got.Villages) != 1 || got.Villages[0].ID != 42 {
		t.Fatalf("villages mismatch: got %v", got.Villages)
	}
}

func TestDispatcher_ForwardsLogEntry(t *testing.T) {
	events := make(chan scheduler.Event, 1)
	villages := make(chan []*game.Village, 1)
	logs := make(chan views.LogEntry, 1)
	sender := &fakeSender{msgs: make(chan tea.Msg, 10)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ui.NewDispatcher(events, villages, logs, nil).Run(ctx, sender)

	entry := views.LogEntry{Message: "hello"}
	logs <- entry

	msg := recv(t, sender.msgs)
	got, ok := msg.(ui.LogEntryMsg)
	if !ok {
		t.Fatalf("expected LogEntryMsg, got %T", msg)
	}
	if got.Entry.Message != entry.Message {
		t.Fatalf("entry mismatch: got %v, want %v", got.Entry, entry)
	}
}

func TestDispatcher_ForwardsAuthRequired(t *testing.T) {
	events := make(chan scheduler.Event, 1)
	villages := make(chan []*game.Village, 1)
	logs := make(chan views.LogEntry, 1)
	authNeeded := make(chan struct{}, 1)
	sender := &fakeSender{msgs: make(chan tea.Msg, 10)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ui.NewDispatcher(events, villages, logs, authNeeded).Run(ctx, sender)

	authNeeded <- struct{}{}

	msg := recv(t, sender.msgs)
	if _, ok := msg.(ui.AuthRequiredMsg); !ok {
		t.Fatalf("expected AuthRequiredMsg, got %T", msg)
	}
}

func TestDispatcher_StopsOnContextCancel(t *testing.T) {
	events := make(chan scheduler.Event)
	villages := make(chan []*game.Village)
	logs := make(chan views.LogEntry)
	sender := &fakeSender{msgs: make(chan tea.Msg, 10)}

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		ui.NewDispatcher(events, villages, logs, nil).Run(ctx, sender)
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return after context cancellation")
	}
}
