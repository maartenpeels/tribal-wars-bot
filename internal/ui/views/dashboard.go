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
	villages      []*game.Village
	lastEvent     *scheduler.Event
	timers        map[string]timerEntry // key: "village/action"
	width, height int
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
	m.lastEvent = &e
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

	if m.lastEvent != nil {
		sb.WriteString(labelStyle.Render("Last action: "))
		fmt.Fprintf(&sb, "%s › %s — %s\n\n", m.lastEvent.VillageName, m.lastEvent.ActionName, m.lastEvent.Message)
	}

	if len(m.villages) == 0 {
		sb.WriteString(infoStyle.Render("  Discovering villages..."))
		return sb.String()
	}

	for _, v := range m.villages {
		sb.WriteString(villageStyle.Render(m.villageCard(v)) + "\n")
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

func (m DashboardModel) villageCard(v *game.Village) string {
	return fmt.Sprintf(
		"%s (%d|%d)\n%sW:%d  S:%d  I:%d\n%sPop: %d/%d",
		headerStyle.Render(v.Name), v.X, v.Y,
		labelStyle.Render("Resources: "), v.Resources.Wood, v.Resources.Stone, v.Resources.Iron,
		labelStyle.Render("           "), v.Population, v.PopMax,
	)
}
