package tui

import (
	"fmt"
	"strings"

	"github.com/afaafhariri/mind-mate/internal/domain"
	"github.com/afaafhariri/mind-mate/internal/tui/components"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	zone "github.com/lrstanley/bubblezone"
)

var periodOptions = []struct {
	days  int
	label string
}{
	{7, "7d"},
	{14, "14d"},
	{30, "30d"},
	{90, "3m"},
	{365, "1y"},
	{0, "All"},
}

func (a *App) updateDashboard(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "p":
		idx := 0
		for i, opt := range periodOptions {
			if opt.days == a.dashboardPeriod {
				idx = i
				break
			}
		}
		a.dashboardPeriod = periodOptions[(idx+1)%len(periodOptions)].days
		return a, a.loadAnalyticsCmd()
	case "j", "down":
		a.dashVP.LineDown(2)
	case "k", "up":
		a.dashVP.LineUp(2)
	case "pgdown", "ctrl+d":
		a.dashVP.HalfViewDown()
	case "pgup", "ctrl+u":
		a.dashVP.HalfViewUp()
	}
	return a, nil
}

func (a *App) refreshDashboardViewport() {
	p := a.styles.Palette
	w := max(54, a.dashVP.Width-4)

	if a.analytics == nil || a.analytics.TotalJournals == 0 {
		empty := lipgloss.JoinVertical(
			lipgloss.Center,
			"",
			a.styles.Title.Render("✦ Your Wellness Dashboard Awaits"),
			"",
			a.styles.Muted.Render("Write your first journal entry in [1] Write with a quick Mood/Sleep/Anxiety check-in."),
			a.styles.Muted.Render("Your streaks, 14-week heatmap, and trend charts will appear here automatically — 100% locally."),
		)
		a.dashVP.SetContent(empty)
		return
	}

	s := a.analytics

	// 1. Stat Cards Row
	cardW := max(16, (w-6)/4)
	statCard := func(title, big, sub, accent string) string {
		return lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(accent)).
			Width(cardW).
			Padding(0, 1).
			Render(lipgloss.JoinVertical(
				lipgloss.Left,
				lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(title),
				lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(accent)).Render(big),
				lipgloss.NewStyle().Foreground(lipgloss.Color(p.Muted)).Render(sub),
			))
	}

	cards := lipgloss.JoinHorizontal(
		lipgloss.Top,
		statCard("Total Entries", fmt.Sprintf("%d", s.TotalJournals), fmt.Sprintf("+%d this week", s.ThisWeekCount), p.Primary),
		" ",
		statCard("Streak", fmt.Sprintf("🔥 %d days", s.CurrentStreak), fmt.Sprintf("Best: %d days", s.LongestStreak), p.Tertiary),
		" ",
		statCard("Avg Mood", formatAvg(s.AvgMood), fmt.Sprintf("Anxiety: %s", formatAvg(s.AvgAnxiety)), p.Success),
		" ",
		statCard("Avg Sleep", formatAvg(s.AvgSleep), fmt.Sprintf("RAG chunks: %d", s.IndexedChunkCount), p.Secondary),
	)

	// 2. Deterministic Wellness Notes (Zero LLM)
	var notesBlock string
	if len(s.WellnessNotes) > 0 {
		var nl []string
		nl = append(nl, a.styles.Subtitle.Render("◈ Local Wellbeing Observations"))
		for _, n := range s.WellnessNotes {
			nl = append(nl, lipgloss.NewStyle().Foreground(lipgloss.Color(p.Text)).Render("  • "+n))
		}
		notesBlock = a.styles.Panel.Width(w).Render(strings.Join(nl, "\n"))
	}

	// 3. Heatmap + Top Emotions/Triggers side-by-side
	heatmap := components.RenderHeatmap(s.DailyActivity, s.DailyMood, p)
	rightStats := a.renderEmotionTriggerBars(s, max(24, w-46))
	midRow := lipgloss.JoinHorizontal(
		lipgloss.Top,
		a.styles.Panel.Render(heatmap),
		" ",
		a.styles.Panel.Width(max(26, w-lipgloss.Width(heatmap)-6)).Render(rightStats),
	)

	// 4. Mood, Anxiety, Sleep Charts
	moodChart := a.styles.Panel.Width(w).Render(
		components.RenderTrendChart("Mood Score (1–10)", s.TrendPoints, func(pt domain.TrendPoint) float64 { return pt.MoodScore }, p.Success, w-4, 6, p),
	)

	halfW := max(26, (w-2)/2)
	anxChart := a.styles.Panel.Width(halfW).Render(
		components.RenderTrendChart("Anxiety Level (1–10)", s.TrendPoints, func(pt domain.TrendPoint) float64 { return pt.AnxietyLevel }, p.Danger, halfW-4, 5, p),
	)
	slpChart := a.styles.Panel.Width(halfW).Render(
		components.RenderTrendChart("Sleep Quality (1–10)", s.TrendPoints, func(pt domain.TrendPoint) float64 { return pt.SleepQuality }, p.Secondary, halfW-4, 5, p),
	)
	dualCharts := lipgloss.JoinHorizontal(lipgloss.Top, anxChart, " ", slpChart)

	sections := []string{cards}
	if notesBlock != "" {
		sections = append(sections, notesBlock)
	}
	sections = append(sections, midRow, moodChart, dualCharts)
	a.dashVP.SetContent(strings.Join(sections, "\n\n"))
}

func (a *App) renderEmotionTriggerBars(s *domain.AnalyticsSummary, width int) string {
	p := a.styles.Palette
	var lines []string
	lines = append(lines, a.styles.Subtitle.Render("◈ Frequent Emotions"))
	if len(s.TopEmotions) == 0 {
		lines = append(lines, a.styles.Muted.Render("  None tagged yet"))
	} else {
		maxCnt := s.TopEmotions[0].Count
		limit := min(4, len(s.TopEmotions))
		for _, e := range s.TopEmotions[:limit] {
			barLen := max(1, int(float64(e.Count)/float64(max(1, maxCnt))*12))
			bar := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Primary)).Render(strings.Repeat("█", barLen))
			lines = append(lines, fmt.Sprintf("  %-11s %s %d", truncate(e.Label, 11), bar, e.Count))
		}
	}

	lines = append(lines, "", a.styles.Subtitle.Render("◈ Common Triggers"))
	if len(s.TopTriggers) == 0 {
		lines = append(lines, a.styles.Muted.Render("  None tagged yet"))
	} else {
		maxCnt := s.TopTriggers[0].Count
		limit := min(4, len(s.TopTriggers))
		for _, t := range s.TopTriggers[:limit] {
			barLen := max(1, int(float64(t.Count)/float64(max(1, maxCnt))*12))
			bar := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Tertiary)).Render(strings.Repeat("█", barLen))
			lines = append(lines, fmt.Sprintf("  #%-10s %s %d", truncate(t.Label, 10), bar, t.Count))
		}
	}
	_ = width
	return strings.Join(lines, "\n")
}

func (a *App) viewDashboard(availHeight int) string {
	heading := a.styles.Title.Render("✦ Wellness Overview · " + a.cfg.UserName)

	var pills []string
	for _, opt := range periodOptions {
		st := a.styles.Tag
		if opt.days == a.dashboardPeriod {
			st = a.styles.TagActive
		}
		pills = append(pills, zone.Mark(fmt.Sprintf("period_%d", opt.days), st.Render(opt.label)))
	}
	periodBar := strings.Join(pills, " ")

	gap := max(2, a.width-lipgloss.Width(heading)-lipgloss.Width(periodBar)-6)
	topRow := heading + strings.Repeat(" ", gap) + periodBar

	a.dashVP.Width = max(54, a.width-4)
	a.dashVP.Height = max(8, availHeight-3)

	return lipgloss.NewStyle().Padding(0, 2).Render(
		lipgloss.JoinVertical(lipgloss.Left, topRow, "", a.dashVP.View()),
	)
}

func formatAvg(v float64) string {
	if v <= 0 {
		return "--"
	}
	return fmt.Sprintf("%.1f/10", v)
}
