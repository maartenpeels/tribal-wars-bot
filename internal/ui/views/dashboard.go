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
)

const timerPanelWidth = 32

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

func formatCountdown(d time.Duration) string {
	if d <= 0 {
		return "ready"
	}
	d = d.Round(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h >= 1 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), s)
}

func (m DashboardModel) renderTimersPanel() string {
	var sb strings.Builder
	sb.WriteString(headerStyle.Render("Timers") + "\n")

	if len(m.timers) == 0 {
		return sb.String()
	}

	type group struct{ entries []timerEntry }
	groups := make(map[string]*group)
	var villageOrder []string
	for _, t := range m.timers {
		if _, exists := groups[t.VillageName]; !exists {
			groups[t.VillageName] = &group{}
			villageOrder = append(villageOrder, t.VillageName)
		}
		groups[t.VillageName].entries = append(groups[t.VillageName].entries, t)
	}
	sort.Strings(villageOrder)

	now := time.Now()
	boldStyle := lipgloss.NewStyle().Bold(true)

	for i, vName := range villageOrder {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(boldStyle.Render(vName) + "\n")

		g := groups[vName]
		sort.Slice(g.entries, func(a, b int) bool {
			return g.entries[a].ResumeAt.Before(g.entries[b].ResumeAt)
		})
		for _, t := range g.entries {
			fmt.Fprintf(&sb, "  %-20s %s\n", t.ActionName, formatCountdown(t.ResumeAt.Sub(now)))
		}
	}

	return sb.String()
}

func (m DashboardModel) View() string {
	if m.width == 0 {
		return infoStyle.Render("  Loading...")
	}

	leftWidth := max(m.width-timerPanelWidth-2, 10) // 2 for "│ " divider

	leftBlock := lipgloss.NewStyle().Width(leftWidth).Render(m.renderLeft(leftWidth))
	rightBlock := lipgloss.NewStyle().Width(timerPanelWidth).Render(m.renderTimersPanel())

	height := max(lipgloss.Height(leftBlock), lipgloss.Height(rightBlock))
	divLines := make([]string, height)
	for i := range divLines {
		divLines[i] = "│ "
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, leftBlock, strings.Join(divLines, "\n"), rightBlock)
}

func (m DashboardModel) renderLeft(leftWidth int) string {
	var sb strings.Builder
	sb.WriteString(headerStyle.Render("Tribal Wars Bot") + "\n\n")

	if len(m.villages) == 0 {
		sb.WriteString(infoStyle.Render("  Discovering villages..."))
		return sb.String()
	}

	// Width(n) in lipgloss includes padding but not border, so rendered outer = n+2.
	// Actual text area = n - 2 (subtract horizontal padding).
	// We prefix each card with 2 spaces: 2 + (n+2) = leftWidth → n = leftWidth - 4.
	cardWidth := max(leftWidth-4, 6)
	innerWidth := max(cardWidth-2, 4)

	for _, v := range m.villages {
		title := fmt.Sprintf("%s (%d|%d)", v.Name, v.X, v.Y)
		card := villageStyle.Width(cardWidth).Render(m.villageCard(v, innerWidth))
		card = injectBorderTitle(card, title)
		// Prefix every line (not just the first) to keep all borders aligned.
		sb.WriteString("  " + strings.ReplaceAll(card, "\n", "\n  ") + "\n")
	}

	return sb.String()
}

// injectBorderTitle replaces the plain top border of a lipgloss-rendered card with
// one that embeds the title text: ╭─ Title ────────────╮
func injectBorderTitle(card, title string) string {
	lines := strings.Split(card, "\n")
	if len(lines) == 0 {
		return card
	}
	w := lipgloss.Width(lines[0])
	// Layout: ╭─ title ─...─╮  (total visual width = w)
	fill := max(w-lipgloss.Width(title)-5, 0) // 1(╭)+1(─)+1( )+len+1( )+fill+1(╮) = len+fill+5
	lines[0] = "╭─ " + title + " " + strings.Repeat("─", fill) + "╮"
	return strings.Join(lines, "\n")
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
