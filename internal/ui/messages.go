package ui

import (
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/maartenpeels/tribal-wars-bot/internal/ui/views"
)

// EngineEventMsg wraps a scheduler.Event for delivery to the Bubble Tea loop.
type EngineEventMsg struct{ Event scheduler.Event }

// VillagesUpdatedMsg carries a fresh snapshot of all villages.
type VillagesUpdatedMsg struct{ Villages []*game.Village }

// LogEntryMsg delivers a single log entry to the TUI.
type LogEntryMsg struct{ Entry views.LogEntry }

// AuthRequiredMsg is sent when the stored session cookie has expired and the
// user must supply a new one.
type AuthRequiredMsg struct{}
