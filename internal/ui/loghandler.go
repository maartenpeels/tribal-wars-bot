package ui

import (
	"context"
	"log/slog"

	"github.com/maartenpeels/tribal-wars-bot/internal/ui/views"
)

// TUIHandler is a slog.Handler that forwards log records to the TUI log view.
// Set it as the default handler with slog.SetDefault(slog.New(handler)).
type TUIHandler struct {
	ch chan<- views.LogEntry
}

func NewTUIHandler(ch chan<- views.LogEntry) *TUIHandler {
	return &TUIHandler{ch: ch}
}

func (h *TUIHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }

func (h *TUIHandler) Handle(_ context.Context, r slog.Record) error {
	level := "info"
	switch r.Level {
	case slog.LevelDebug:
		level = "debug"
	case slog.LevelWarn, slog.LevelError:
		level = "error"
	}

	msg := r.Message
	r.Attrs(func(a slog.Attr) bool {
		msg += " " + a.Key + "=" + a.Value.String()
		return true
	})

	select {
	case h.ch <- views.LogEntry{Time: r.Time, Level: level, Message: msg}:
	default:
	}
	return nil
}

func (h *TUIHandler) WithAttrs(_ []slog.Attr) slog.Handler  { return h }
func (h *TUIHandler) WithGroup(_ string) slog.Handler        { return h }
