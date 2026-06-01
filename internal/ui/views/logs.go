package views

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var (
	timeStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	okStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("82"))
	infoStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	debugStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
)

const maxLogLines = 200

// LogEntry is a single formatted log line.
type LogEntry struct {
	Time    time.Time
	Level   string
	Message string
}

// LogsModel is the Bubble Tea model for the scrollable logs view.
type LogsModel struct {
	entries []LogEntry
	width   int
	height  int
}

func NewLogsModel() LogsModel {
	return LogsModel{}
}

func (m LogsModel) SetSize(w, h int) LogsModel {
	m.width = w
	m.height = h
	return m
}

func (m LogsModel) AddEntry(e LogEntry) LogsModel {
	m.entries = append(m.entries, e)
	if len(m.entries) > maxLogLines {
		m.entries = m.entries[len(m.entries)-maxLogLines:]
	}
	return m
}

func (m LogsModel) View() string {
	if len(m.entries) == 0 {
		return infoStyle.Render("  No log entries yet.")
	}

	visible := m.entries
	if maxLines := m.height - 2; maxLines > 0 && len(visible) > maxLines {
		visible = visible[len(visible)-maxLines:]
	}

	var sb strings.Builder
	for _, e := range visible {
		ts := timeStyle.Render(e.Time.Format(time.TimeOnly))
		var msg string
		switch e.Level {
		case "error":
			msg = errorStyle.Render(e.Message)
		case "ok":
			msg = okStyle.Render(e.Message)
		case "debug":
			msg = debugStyle.Render(e.Message)
		default:
			msg = infoStyle.Render(e.Message)
		}
		fmt.Fprintf(&sb, "%s  %s\n", ts, msg)
	}
	return sb.String()
}
