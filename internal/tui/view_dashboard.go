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
	case "esc":
		a.enterNavMode()
		return a, nil
	case "left", "h":
		idx := 0
		for i, opt := range periodOptions {
			if opt.days == a.dashboardPeriod {
				idx = i
				break
			}
		}
		a.dashboardPeriod = periodOptions[(idx-1+len(periodOptions))%len(periodOptions)].days
		return a, a.loadAnalyticsCmd()
	case "right", "l", "p":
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
		if a.dashVP.AtTop() {
			a.enterNavMode()
			return a, nil
		}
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
	w := max(34, a.dashVP.Width)
	panelBoxW := max(30, w-2) // accounts for border (+2)

	if a.analytics == nil || a.analytics.TotalJournals == 0 {
		empty := lipgloss.JoinVertical(
			lipgloss.Center,
			"",
			a.styles.Title.Render("✦ Your Wellness Dashboard Awaits"),
			"",
			lipgloss.NewStyle().Width(panelBoxW).Foreground(lipgloss.Color(p.Muted)).Render(
				"Write your first journal entry in [1] Write with a quick Mood/Sleep/Anxiety check-in. Your streaks, mood rhythm heatmap, and trend charts appear here automatically — 100% locally.",
			),
		)
		a.dashVP.SetContent(empty)
		return
	}

	s := a.analytics

	// 1. Stat Cards (4-across on wide >= 88, 2x2 grid on narrow/medium)
	statCard := func(cardW int, title, big, sub, accent string) string {
		return lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(accent)).
			Width(cardW).
			Padding(0, 1).
			Render(lipgloss.JoinVertical(
				lipgloss.Left,
				lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(truncate(title, max(8, cardW-2))),
				lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(accent)).Render(truncate(big, max(8, cardW-2))),
				lipgloss.NewStyle().Foreground(lipgloss.Color(p.Muted)).Render(truncate(sub, max(8, cardW-2))),
			))
	}

	var cards string
	if w >= 88 {
		// 4 cards * (cardW + 2 border) + 3 gaps = w
		cw := max(14, (w-11)/4)
		cards = lipgloss.JoinHorizontal(
			lipgloss.Top,
			statCard(cw, "Total Entries", fmt.Sprintf("%d", s.TotalJournals), fmt.Sprintf("+%d this week", s.ThisWeekCount), p.Primary),
			" ",
			statCard(cw, "Streak", fmt.Sprintf("🔥 %d days", s.CurrentStreak), fmt.Sprintf("Best: %d days", s.LongestStreak), p.Tertiary),
			" ",
			statCard(cw, "Avg Mood", formatAvg(s.AvgMood), fmt.Sprintf("Anxiety: %s", formatAvg(s.AvgAnxiety)), p.Success),
			" ",
			statCard(cw, "Avg Sleep", formatAvg(s.AvgSleep), fmt.Sprintf("RAG chunks: %d", s.IndexedChunkCount), p.Secondary),
		)
	} else {
		// 2x2 grid: 2 cards * (cardW + 2 border) + 1 gap = w
		cw := max(14, (w-5)/2)
		row1 := lipgloss.JoinHorizontal(
			lipgloss.Top,
			statCard(cw, "Total Entries", fmt.Sprintf("%d", s.TotalJournals), fmt.Sprintf("+%d this week", s.ThisWeekCount), p.Primary),
			" ",
			statCard(cw, "Streak", fmt.Sprintf("🔥 %d days", s.CurrentStreak), fmt.Sprintf("Best: %d days", s.LongestStreak), p.Tertiary),
		)
		row2 := lipgloss.JoinHorizontal(
			lipgloss.Top,
			statCard(cw, "Avg Mood", formatAvg(s.AvgMood), fmt.Sprintf("Anxiety: %s", formatAvg(s.AvgAnxiety)), p.Success),
			" ",
			statCard(cw, "Avg Sleep", formatAvg(s.AvgSleep), fmt.Sprintf("RAG: %d chunks", s.IndexedChunkCount), p.Secondary),
		)
		cards = lipgloss.JoinVertical(lipgloss.Left, row1, row2)
	}

	// 2. Deterministic Wellness Notes (Zero LLM)
	var notesBlock string
	if len(s.WellnessNotes) > 0 {
		var nl []string
		nl = append(nl, a.styles.Subtitle.Render("◈ Local Wellbeing Observations"))
		for _, n := range s.WellnessNotes {
			nl = append(nl, lipgloss.NewStyle().Width(max(24, panelBoxW-4)).Foreground(lipgloss.Color(p.Text)).Render("• "+n))
		}
		notesBlock = a.styles.Panel.Width(panelBoxW).Render(strings.Join(nl, "\n"))
	}

	// 3. Heatmap + Top Emotions/Triggers (side-by-side on >= 84, stacked on narrow)
	var midRow string
	if w >= 84 {
		heatmap := components.RenderHeatmap(s.DailyActivity, s.DailyMood, p, 36)
		hmPanel := a.styles.Panel.Render(heatmap)
		rightBoxW := max(22, w-lipgloss.Width(hmPanel)-3)
		rightStats := a.renderEmotionTriggerBars(s, rightBoxW-2)
		midRow = lipgloss.JoinHorizontal(
			lipgloss.Top,
			hmPanel,
			" ",
			a.styles.Panel.Width(rightBoxW).Render(rightStats),
		)
	} else {
		heatmap := components.RenderHeatmap(s.DailyActivity, s.DailyMood, p, panelBoxW-2)
		rightStats := a.renderEmotionTriggerBars(s, panelBoxW-2)
		midRow = lipgloss.JoinVertical(
			lipgloss.Left,
			a.styles.Panel.Width(panelBoxW).Render(heatmap),
			a.styles.Panel.Width(panelBoxW).Render(rightStats),
		)
	}

	// 4. Mood, Anxiety, Sleep Charts (side-by-side dual charts on >= 84, stacked on narrow)
	moodChart := a.styles.Panel.Width(panelBoxW).Render(
		components.RenderTrendChart("Mood Score (1–10)", s.TrendPoints, func(pt domain.TrendPoint) float64 { return pt.MoodScore }, p.Success, panelBoxW-2, 6, p),
	)

	var dualCharts string
	if w >= 84 {
		halfBoxW := max(22, (w-5)/2)
		anxChart := a.styles.Panel.Width(halfBoxW).Render(
			components.RenderTrendChart("Anxiety Level (1–10)", s.TrendPoints, func(pt domain.TrendPoint) float64 { return pt.AnxietyLevel }, p.Danger, halfBoxW-2, 5, p),
		)
		slpChart := a.styles.Panel.Width(halfBoxW).Render(
			components.RenderTrendChart("Sleep Quality (1–10)", s.TrendPoints, func(pt domain.TrendPoint) float64 { return pt.SleepQuality }, p.Secondary, halfBoxW-2, 5, p),
		)
		dualCharts = lipgloss.JoinHorizontal(lipgloss.Top, anxChart, " ", slpChart)
	} else {
		anxChart := a.styles.Panel.Width(panelBoxW).Render(
			components.RenderTrendChart("Anxiety Level (1–10)", s.TrendPoints, func(pt domain.TrendPoint) float64 { return pt.AnxietyLevel }, p.Danger, panelBoxW-2, 5, p),
		)
		slpChart := a.styles.Panel.Width(panelBoxW).Render(
			components.RenderTrendChart("Sleep Quality (1–10)", s.TrendPoints, func(pt domain.TrendPoint) float64 { return pt.SleepQuality }, p.Secondary, panelBoxW-2, 5, p),
		)
		dualCharts = lipgloss.JoinVertical(lipgloss.Left, anxChart, slpChart)
	}

	sections := []string{cards}
	if notesBlock != "" {
		sections = append(sections, notesBlock)
	}
	sections = append(sections, midRow, moodChart, dualCharts)
	a.dashVP.SetContent(strings.Join(sections, "\n"))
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
	usableW := max(36, a.width-2)
	heading := a.styles.Title.Render(truncate("✦ Wellness · "+a.cfg.UserName, max(16, usableW-32)))

	var pills []string
	for _, opt := range periodOptions {
		st := a.styles.Tag
		if opt.days == a.dashboardPeriod {
			st = a.styles.TagActive
		}
		pills = append(pills, zone.Mark(fmt.Sprintf("period_%d", opt.days), st.Render(opt.label)))
	}
	periodBar := strings.Join(pills, " ")

	var topRow string
	if lipgloss.Width(heading)+lipgloss.Width(periodBar)+2 <= usableW {
		gap := usableW - lipgloss.Width(heading) - lipgloss.Width(periodBar)
		topRow = heading + strings.Repeat(" ", gap) + periodBar
	} else {
		topRow = lipgloss.JoinVertical(lipgloss.Left, heading, components.WrapPills("", pills, usableW))
	}

	if a.dashVP.Width != usableW {
		a.dashVP.Width = usableW
		a.refreshDashboardViewport()
	}
	a.dashVP.Height = max(5, availHeight-lipgloss.Height(topRow)-1)

	return lipgloss.NewStyle().Padding(0, 1).Render(
		lipgloss.JoinVertical(lipgloss.Left, topRow, "", a.dashVP.View()),
	)
}

func formatAvg(v float64) string {
	if v <= 0 {
		return "--"
	}
	return fmt.Sprintf("%.1f/10", v)
}
