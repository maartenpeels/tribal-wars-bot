package actions

import (
	"context"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// Result is returned by every action's Run method.
type Result struct {
	Success bool
	Message string
	// NextRun is how long to wait before running this action again on this village.
	// Zero means use the scheduler's default delay for this action type.
	NextRun time.Duration
}

// truncate returns s truncated to n bytes with an ellipsis if longer.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Action is the interface every bot action must implement.
type Action interface {
	// Name returns the human-readable action name shown in the TUI.
	Name() string
	// Run executes the action for the given village.
	Run(ctx context.Context, village *game.Village) (Result, error)
	// DelayRange returns the (min, max) random delay to apply after this action.
	DelayRange() (min, max time.Duration)
}
