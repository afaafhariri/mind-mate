package tui

import (
	"fmt"
	"strings"

	"github.com/afaafhariri/mind-mate/internal/domain"
	"github.com/afaafhariri/mind-mate/internal/tui/components"
	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	zone "github.com/lrstanley/bubblezone"
)

func (a *App) updateJournals(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if a.searching {
		switch key {
		case "esc", "enter":
			a.searching = false
			a.searchInput.Blur()
			return a, a.loadJournalsCmd()
		default:
			var cmd tea.Cmd
			a.searchInput, cmd = a.searchInput.Update(msg)
			return a, tea.Batch(cmd, a.loadJournalsCmd())
		}
	}

	// Delete confirmation handling.
	if a.confirmDeleteID != 0 {
		switch key {
		case "y", "enter":
			id := a.confirmDeleteID
			st := a.store
			return a, func() tea.Msg {
				return journalDeletedMsg{id: id, err: st.DeleteJournal(id)}
			}
		case "n", "esc":
			a.confirmDeleteID = 0
			return a, nil
		}
		return a, nil
	}

	switch key {
	case "esc":
		a.enterNavMode()
		return a, nil
	case "/":
		a.searching = true
		a.searchInput.Focus()
		return a, nil
	case "j", "down":
		if a.selectedIdx < len(a.journals)-1 {
			a.selectedIdx++
			a.refreshReaderContent()
		}
		return a, nil
	case "k", "up":
		if a.selectedIdx > 0 {
			a.selectedIdx--
			a.refreshReaderContent()
		} else {
			a.enterNavMode()
		}
		return a, nil
	case "pgdown", "ctrl+d":
		a.readerVP.HalfViewDown()
		return a, nil
	case "pgup", "ctrl+u":
		a.readerVP.HalfViewUp()
		return a, nil
	case "s":
		switch a.sortOrder {
		case domain.SortNewest:
			a.sortOrder = domain.SortOldest
		case domain.SortOldest:
			a.sortOrder = domain.SortAlphabetical
		case domain.SortAlphabetical:
			a.sortOrder = domain.SortHighestMood
		default:
			a.sortOrder = domain.SortNewest
		}
		a.setToast("Sorted by: "+string(a.sortOrder), false)
		return a, a.loadJournalsCmd()
	case "n":
		a.resetWriteDraft()
		return a, a.switchTab(TabWrite)
	case "e", "enter":
		if len(a.journals) > 0 && a.selectedIdx < len(a.journals) {
			a.loadJournalIntoDraft(a.journals[a.selectedIdx])
			return a, a.switchTab(TabWrite)
		}
		return a, nil
	case "c":
		if len(a.journals) > 0 && a.selectedIdx < len(a.journals) {
			if err := clipboard.WriteAll(a.journals[a.selectedIdx].Body); err != nil {
				a.setToast("Clipboard copy failed: "+err.Error(), true)
			} else {
				a.setToast("Copied journal body to clipboard!", false)
			}
		}
		return a, nil
	case "d":
		if len(a.journals) > 0 && a.selectedIdx < len(a.journals) {
			a.confirmDeleteID = a.journals[a.selectedIdx].ID
		}
		return a, nil
	}

	return a, nil
}

func (a *App) refreshReaderContent() {
	if len(a.journals) == 0 || a.selectedIdx >= len(a.journals) {
		a.readerVP.SetContent(a.styles.Muted.Render("\n  Select a journal on the left — or press [n] to write your first entry."))
		return
	}

	j := a.journals[a.selectedIdx]
	p := a.styles.Palette

	dateStr := j.CreatedAt.Local().Format("Monday, January 2, 2006 · 3:04 PM")
	gMood := components.RenderGauge("Mood", j.MoodScore, p.MoodColor(j.MoodScore), lipgloss.Color(p.Muted))
	gAnx := components.RenderGauge("Anxiety", j.AnxietyLevel, p.AnxietyColor(j.AnxietyLevel), lipgloss.Color(p.Muted))
	gSlp := components.RenderGauge("Sleep", j.SleepQuality, p.MoodColor(j.SleepQuality), lipgloss.Color(p.Muted))
	var gauges string
	if lipgloss.Width(gMood)+lipgloss.Width(gAnx)+lipgloss.Width(gSlp)+4 <= a.readerVP.Width {
		gauges = gMood + "  " + gAnx + "  " + gSlp
	} else {
		gauges = lipgloss.JoinVertical(lipgloss.Left, gMood, gAnx, gSlp)
	}

	header := lipgloss.JoinVertical(
		lipgloss.Left,
		a.styles.Title.Render(j.Topic),
		a.styles.Muted.Render(dateStr),
		"",
		gauges,
	)

	var tags []string
	if j.PrimaryEmotion != "" {
		tags = append(tags, a.styles.TagActive.Render("✦ "+j.PrimaryEmotion))
	}
	for _, t := range j.Triggers {
		tags = append(tags, a.styles.Tag.Render("#"+t))
	}
	tagLine := ""
	if len(tags) > 0 {
		tagLine = "\n" + components.WrapPills("", tags, max(24, a.readerVP.Width-2))
	}

	divider := a.styles.Muted.Render(strings.Repeat("─", max(20, a.readerVP.Width-2)))

	renderedBody := j.Body
	if r, err := glamour.NewTermRenderer(
		glamour.WithStylePath("dark"),
		glamour.WithWordWrap(max(30, a.readerVP.Width-4)),
	); err == nil {
		if out, rerr := r.Render(j.Body); rerr == nil {
			renderedBody = strings.TrimSpace(out)
		}
	}

	a.readerVP.SetContent(header + tagLine + "\n" + divider + "\n\n" + renderedBody)
	a.readerVP.GotoTop()
}

func (a *App) viewJournals(availHeight int) string {
	p := a.styles.Palette
	usableW := max(36, a.width-2) // outer Padding(0, 1)
	stacked := usableW < 84

	renderListPane := func(boxW, boxH int) string {
		innerW := max(20, boxW-2)
		a.searchInput.Width = max(12, innerW-6)
		searchPrefix := a.styles.Subtitle.Render("/ ")
		searchBox := a.styles.Panel.Width(max(16, innerW-2)).Render(searchPrefix + a.searchInput.View())
		sortInfo := a.styles.Muted.Render(truncate(fmt.Sprintf(" %d entries · sort: %s", len(a.journals), a.sortOrder), innerW))

		cardH := 4
		if stacked {
			cardH = 2 // compact 1-line rows in stacked mode
		}
		maxVisible := max(1, (boxH-5)/cardH)
		startIdx := 0
		if a.selectedIdx >= maxVisible {
			startIdx = a.selectedIdx - maxVisible + 1
		}
		endIdx := min(len(a.journals), startIdx+maxVisible)

		var cards []string
		if len(a.journals) == 0 {
			cards = append(cards, a.styles.Muted.Render("  No matching journals yet. Press [n] to write."))
		} else {
			for i := startIdx; i < endIdx; i++ {
				j := a.journals[i]
				date := j.CreatedAt.Local().Format("Jan 02")
				moodDot := lipgloss.NewStyle().Foreground(p.MoodColor(j.MoodScore)).Bold(true).
					Render(fmt.Sprintf("● %d/10", j.MoodScore))

				if stacked {
					prefix := "  "
					if i == a.selectedIdx {
						prefix = "▸ "
					}
					title := truncate(j.Topic, max(10, innerW-18))
					row := fmt.Sprintf("%s%s  %s  %s", prefix, date, title, moodDot)
					st := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Text)).Width(innerW)
					if i == a.selectedIdx {
						st = st.Bold(true).Background(lipgloss.Color(p.SurfaceHi)).Foreground(lipgloss.Color(p.Secondary))
					}
					cards = append(cards, zone.Mark(fmt.Sprintf("journal_%d", i), st.Render(row)))
				} else {
					title := truncate(j.Topic, max(10, innerW-6))
					emo := ""
					if j.PrimaryEmotion != "" {
						emo = " · " + j.PrimaryEmotion
					}
					line1 := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Text)).Render(title)
					line2 := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(date+"  ") + moodDot + a.styles.Muted.Render(truncate(emo, max(6, innerW-18)))
					st := a.styles.Card
					if i == a.selectedIdx {
						st = a.styles.CardSelected
					}
					cards = append(cards, zone.Mark(fmt.Sprintf("journal_%d", i), st.Width(max(16, innerW-2)).Render(line1+"\n"+line2)))
				}
			}
		}

		leftContent := lipgloss.JoinVertical(lipgloss.Left, searchBox, sortInfo, strings.Join(cards, "\n"))
		return a.styles.Panel.Width(boxW).Height(boxH).MaxHeight(boxH + 2).Render(leftContent)
	}

	renderReaderPane := func(boxW, boxH int) string {
		a.readerVP.Width = max(20, boxW-2)
		a.readerVP.Height = max(4, boxH)
		rightInner := a.readerVP.View()
		if a.confirmDeleteID != 0 {
			banner := lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color(p.Bg)).
				Background(lipgloss.Color(p.Danger)).
				Padding(0, 1).
				Render("Delete journal? [y] Yes  [n] Cancel")
			a.readerVP.Height = max(3, boxH-2)
			rightInner = banner + "\n\n" + a.readerVP.View()
		}
		return a.styles.PanelFocused.Width(boxW).Height(boxH).MaxHeight(boxH + 2).Render(rightInner)
	}

	if stacked {
		boxW := max(32, usableW-2)
		topH := max(5, availHeight/3-2)
		botH := max(5, availHeight-topH-4)
		return lipgloss.NewStyle().Padding(0, 1).Render(
			lipgloss.JoinVertical(lipgloss.Left, renderListPane(boxW, topH), renderReaderPane(boxW, botH)),
		)
	}

	// Split pane: left (box+2 border) + " " (1) + right (box+2 border) = usableW
	leftBoxW := min(36, max(24, usableW/3-2))
	rightBoxW := max(28, usableW-leftBoxW-5)
	paneH := max(6, availHeight-2)

	return lipgloss.NewStyle().Padding(0, 1).Render(
		lipgloss.JoinHorizontal(lipgloss.Top, renderListPane(leftBoxW, paneH), " ", renderReaderPane(rightBoxW, paneH)),
	)
}

func truncate(s string, maxLen int) string {
	if maxLen <= 3 {
		return s
	}
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen-1]) + "…"
}
