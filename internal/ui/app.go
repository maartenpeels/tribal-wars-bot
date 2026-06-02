package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/maartenpeels/tribal-wars-bot/internal/ui/views"
)

type activeView int

const (
	viewDashboard activeView = iota
	viewLogs
	viewCookieInput
)

var (
	tabStyle  = lipgloss.NewStyle().Padding(0, 2)
	activeTab = lipgloss.NewStyle().Padding(0, 2).Bold(true).Foreground(lipgloss.Color("220")).Underline(true)
)

// Model is the root Bubble Tea model.
type Model struct {
	current      activeView
	dashboard    views.DashboardModel
	logs         views.LogsModel
	debug        bool
	width        int
	height       int
	cookieInput  string
	submitCookie chan<- string
}

func NewModel(submitCookie chan<- string) Model {
	return Model{
		dashboard:    views.NewDashboardModel(),
		logs:         views.NewLogsModel(),
		submitCookie: submitCookie,
	}
}

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m Model) Init() tea.Cmd { return tickCmd() }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case AuthRequiredMsg:
		m.current = viewCookieInput
		m.cookieInput = ""
		return m, nil

	case tea.KeyMsg:
		if m.current == viewCookieInput {
			return m.handleCookieKey(msg)
		}
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "1":
			m.current = viewDashboard
		case "2":
			m.current = viewLogs
		case "d":
			m.debug = !m.debug
		}
		if m.current == viewLogs {
			switch msg.String() {
			case "up", "k":
				m.logs = m.logs.ScrollUp(1)
			case "down", "j":
				m.logs = m.logs.ScrollDown(1)
			case "pgup":
				m.logs = m.logs.ScrollUp(m.height / 2)
			case "pgdown":
				m.logs = m.logs.ScrollDown(m.height / 2)
			case "g":
				m.logs = m.logs.ScrollDown(99999)
			case "G":
				m.logs = m.logs.ScrollUp(99999)
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.dashboard = m.dashboard.SetSize(msg.Width, msg.Height-3)
		m.logs = m.logs.SetSize(msg.Width, msg.Height-3)

	case EngineEventMsg:
		e := msg.Event
		m.dashboard = m.dashboard.SetLastEvent(e)

		level := "info"
		if e.Type == scheduler.EventActionFailed {
			level = "error"
		} else if e.Type == scheduler.EventActionCompleted {
			level = "ok"
		}
		text := e.ActionName
		if e.VillageName != "" {
			text = e.VillageName + " › " + e.ActionName
		}
		if e.Message != "" {
			text += ": " + e.Message
		}
		m.logs = m.logs.AddEntry(views.LogEntry{
			Time:    e.Time,
			Level:   level,
			Message: text,
		})

	case VillagesUpdatedMsg:
		m.dashboard = m.dashboard.SetVillages(msg.Villages)

	case LogEntryMsg:
		if msg.Entry.Level != "debug" || m.debug {
			m.logs = m.logs.AddEntry(msg.Entry)
		}

	case tickMsg:
		return m, tickCmd()
	}

	return m, nil
}

func (m Model) View() string {
	if m.current == viewCookieInput {
		return m.renderCookieInput()
	}
	return m.renderTabs() + "\n" + m.renderBody()
}

func (m Model) handleCookieKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter:
		if m.cookieInput != "" && m.submitCookie != nil {
			select {
			case m.submitCookie <- m.cookieInput:
			default:
			}
			m.cookieInput = ""
			m.current = viewDashboard
		}
	case tea.KeyBackspace, tea.KeyDelete:
		if len(m.cookieInput) > 0 {
			m.cookieInput = m.cookieInput[:len(m.cookieInput)-1]
		}
	case tea.KeyCtrlC:
		return m, tea.Quit
	default:
		if msg.Type == tea.KeyRunes {
			m.cookieInput += string(msg.Runes)
		}
	}
	return m, nil
}

func (m Model) renderCookieInput() string {
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("220")).Render("Session Expired")
	hint := "Paste your browser cookie and press Enter. The cookie is not displayed for security."
	mask := strings.Repeat("●", len(m.cookieInput))
	if mask == "" {
		mask = "_"
	}
	field := fmt.Sprintf("[%s]", mask)
	return title + "\n\n" + hint + "\n\n" + field + "\n\n" + lipgloss.NewStyle().Faint(true).Render("ctrl+c to quit")
}

func (m Model) renderTabs() string {
	d := tabStyle.Render("1 Dashboard")
	l := tabStyle.Render("2 Logs")
	if m.current == viewDashboard {
		d = activeTab.Render("1 Dashboard")
	} else {
		l = activeTab.Render("2 Logs")
	}
	dbg := "d Debug:off"
	if m.debug {
		dbg = "d Debug:on"
	}
	return d + l + tabStyle.Render("q Quit") + tabStyle.Render(dbg)
}

func (m Model) renderBody() string {
	if m.current == viewLogs {
		return m.logs.View()
	}
	return m.dashboard.View()
}
