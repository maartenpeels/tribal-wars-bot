package ui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/maartenpeels/tribal-wars-bot/internal/ui/views"
)

// Sender is satisfied by *tea.Program and allows injecting a fake in tests.
type Sender interface {
	Send(msg tea.Msg)
}

// Dispatcher fans in scheduler events, village updates, log entries, and auth
// signals, mapping each to the corresponding TUI message type.
type Dispatcher struct {
	events     <-chan scheduler.Event
	villages   <-chan []*game.Village
	logs       <-chan views.LogEntry
	authNeeded <-chan struct{}
}

func NewDispatcher(
	events <-chan scheduler.Event,
	villages <-chan []*game.Village,
	logs <-chan views.LogEntry,
	authNeeded <-chan struct{},
) *Dispatcher {
	return &Dispatcher{events: events, villages: villages, logs: logs, authNeeded: authNeeded}
}

// Run forwards all events to p until ctx is cancelled.
func (d *Dispatcher) Run(ctx context.Context, p Sender) {
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-d.events:
			if !ok {
				return
			}
			p.Send(EngineEventMsg{Event: e})
		case vs, ok := <-d.villages:
			if !ok {
				return
			}
			p.Send(VillagesUpdatedMsg{Villages: vs})
		case entry, ok := <-d.logs:
			if !ok {
				return
			}
			p.Send(LogEntryMsg{Entry: entry})
		case _, ok := <-d.authNeeded:
			if !ok {
				return
			}
			p.Send(AuthRequiredMsg{})
		}
	}
}
