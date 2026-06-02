package actions

import (
	"context"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// truncate returns at most n bytes of s, appending "..." if truncated.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// Result is returned by every action's Run method.
type Result struct {
	Success bool
	Message string
	// NextRun is how long to wait before running this action again on this village.
	// Zero means use the scheduler's default delay for this action type.
	NextRun time.Duration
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
