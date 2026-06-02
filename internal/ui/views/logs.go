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
	entries      []LogEntry
	scrollOffset int // lines from the bottom; 0 = pinned to bottom
	width        int
	height       int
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
	// Keep scroll position stable unless pinned to bottom.
	if m.scrollOffset > 0 {
		m.scrollOffset++
	}
	return m
}

func (m LogsModel) ScrollUp(n int) LogsModel {
	pageHeight := m.pageHeight()
	maxOffset := max(len(m.entries)-pageHeight, 0)
	m.scrollOffset = min(m.scrollOffset+n, maxOffset)
	return m
}

func (m LogsModel) ScrollDown(n int) LogsModel {
	m.scrollOffset = max(m.scrollOffset-n, 0)
	return m
}

func (m LogsModel) pageHeight() int {
	if m.height <= 3 {
		return 1
	}
	return m.height - 3 // reserve header + scroll hint lines
}

func (m LogsModel) View() string {
	if len(m.entries) == 0 {
		return infoStyle.Render("  No log entries yet.")
	}

	pageH := m.pageHeight()
	total := len(m.entries)

	// Determine which slice of entries to show.
	end := total - m.scrollOffset
	start := max(end-pageH, 0)
	end = max(end, 0)
	visible := m.entries[start:end]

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

	// Scroll hint line.
	if total > pageH {
		pos := fmt.Sprintf("%d/%d", end, total)
		hint := "↑↓/PgUp/PgDn to scroll · G=bottom"
		sb.WriteString(debugStyle.Render(fmt.Sprintf("  %s  %s", hint, pos)))
	}

	return sb.String()
}
