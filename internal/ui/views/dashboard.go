package views

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
)

var (
	headerStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("220"))
	villageStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	labelStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

type timerEntry struct {
	VillageName string
	ActionName  string
	ResumeAt    time.Time
}

// DashboardModel is the Bubble Tea model for the live overview.
type DashboardModel struct {
	villages   []*game.Village
	lastEvents map[int64]*scheduler.Event // key: VillageID
	timers     map[string]timerEntry      // key: "village/action"
	width      int
	height     int
}

func NewDashboardModel() DashboardModel {
	return DashboardModel{}
}

func (m DashboardModel) SetSize(w, h int) DashboardModel {
	m.width = w
	m.height = h
	return m
}

func (m DashboardModel) SetVillages(villages []*game.Village) DashboardModel {
	m.villages = villages
	return m
}

func (m DashboardModel) SetLastEvent(e scheduler.Event) DashboardModel {
	if m.lastEvents == nil {
		m.lastEvents = make(map[int64]*scheduler.Event)
	}
	m.lastEvents[e.VillageID] = &e
	if e.Type == scheduler.EventDelaying && e.VillageName != "" {
		if m.timers == nil {
			m.timers = make(map[string]timerEntry)
		}
		key := e.VillageName + "/" + e.ActionName
		m.timers[key] = timerEntry{
			VillageName: e.VillageName,
			ActionName:  e.ActionName,
			ResumeAt:    e.ResumeAt,
		}
	}
	return m
}

func (m DashboardModel) View() string {
	var sb strings.Builder

	sb.WriteString(headerStyle.Render("Tribal Wars Bot") + "\n\n")

	if len(m.villages) == 0 {
		sb.WriteString(infoStyle.Render("  Discovering villages..."))
		return sb.String()
	}

	for _, v := range m.villages {
		sb.WriteString(villageStyle.Render(m.villageCard(v, 40)) + "\n")
	}

	if len(m.timers) > 0 {
		sb.WriteString("\n" + m.renderTimers())
	}
	return sb.String()
}

func (m DashboardModel) renderTimers() string {
	entries := make([]timerEntry, 0, len(m.timers))
	for _, t := range m.timers {
		entries = append(entries, t)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ResumeAt.Before(entries[j].ResumeAt)
	})

	var sb strings.Builder
	sb.WriteString(headerStyle.Render("Timers") + "\n")
	now := time.Now()
	for _, t := range entries {
		remaining := t.ResumeAt.Sub(now)
		var countdown string
		if remaining <= 0 {
			countdown = okStyle.Render("ready")
		} else {
			countdown = infoStyle.Render(remaining.Round(time.Second).String())
		}
		fmt.Fprintf(&sb, "  %-20s %-10s %s\n",
			labelStyle.Render(t.VillageName),
			t.ActionName,
			countdown,
		)
	}
	return sb.String()
}

func (m DashboardModel) villageCard(v *game.Village, innerWidth int) string {
	var sb strings.Builder

	fmt.Fprintf(&sb, "Wood: %d  Stone: %d  Iron: %d\n", v.Resources.Wood, v.Resources.Stone, v.Resources.Iron)
	fmt.Fprintf(&sb, "Pop: %d/%d\n", v.Population, v.PopMax)

	if troops := renderTroops(v, innerWidth); troops != "" {
		sb.WriteString(troops + "\n")
	}

	if ev, ok := m.lastEvents[v.ID]; ok {
		fmt.Fprintf(&sb, "Last: %s — %s", ev.ActionName, ev.Message)
	}

	return sb.String()
}

func renderTroops(v *game.Village, innerWidth int) string {
	type token struct {
		name  string
		home  int
		total int
	}

	var tokens []token
	for name, home := range v.Units {
		total := v.UnitsTotal[name]
		if home > 0 || total > 0 {
			tokens = append(tokens, token{name, home, total})
		}
	}
	for name, total := range v.UnitsTotal {
		if _, seen := v.Units[name]; !seen && total > 0 {
			tokens = append(tokens, token{name, 0, total})
		}
	}

	if len(tokens) == 0 {
		return ""
	}

	sort.Slice(tokens, func(i, j int) bool {
		return tokens[i].name < tokens[j].name
	})

	var lines []string
	current := ""
	for _, t := range tokens {
		tok := fmt.Sprintf("%s: %d/%d", t.name, t.home, t.total)
		switch {
		case current == "":
			current = tok
		case len(current)+2+len(tok) <= innerWidth:
			current += "  " + tok
		default:
			lines = append(lines, current)
			current = tok
		}
	}
	if current != "" {
		lines = append(lines, current)
	}

	return strings.Join(lines, "\n")
}
