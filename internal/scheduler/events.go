package scheduler

import "time"

// EventType describes what happened.
type EventType string

const (
	EventActionStarted   EventType = "action_started"
	EventActionCompleted EventType = "action_completed"
	EventActionFailed    EventType = "action_failed"
	EventDelaying        EventType = "delaying"
)

// Event is emitted by the scheduler and forwarded to the TUI.
type Event struct {
	Type        EventType
	VillageID   int64
	VillageName string
	ActionName  string
	Message     string
	Time        time.Time
	ResumeAt    time.Time // set on EventDelaying: when the action will next run
}
