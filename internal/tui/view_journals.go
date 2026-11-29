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
	header := lipgloss.JoinVertical(
		lipgloss.Left,
		a.styles.Title.Render(j.Topic),
		a.styles.Muted.Render(dateStr),
		"",
		lipgloss.JoinHorizontal(
			lipgloss.Left,
			components.RenderGauge("Mood", j.MoodScore, p.MoodColor(j.MoodScore), lipgloss.Color(p.Muted)),
			"  ",
			components.RenderGauge("Anxiety", j.AnxietyLevel, p.AnxietyColor(j.AnxietyLevel), lipgloss.Color(p.Muted)),
			"  ",
			components.RenderGauge("Sleep", j.SleepQuality, p.MoodColor(j.SleepQuality), lipgloss.Color(p.Muted)),
		),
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
		tagLine = "\n" + strings.Join(tags, " ")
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
	leftW := min(38, max(28, a.width/3))
	rightW := max(36, a.width-leftW-7)
	paneH := max(10, availHeight-2)

	// Left Pane: Search + Sort + Scrollable Journal Cards
	searchPrefix := a.styles.Subtitle.Render("/ ")
	searchBox := a.styles.Panel.Width(leftW - 4).Render(searchPrefix + a.searchInput.View())
	sortInfo := a.styles.Muted.Render(fmt.Sprintf(" %d entries · sort: %s", len(a.journals), a.sortOrder))

	maxVisible := max(1, (paneH-6)/4)
	startIdx := 0
	if a.selectedIdx >= maxVisible {
		startIdx = a.selectedIdx - maxVisible + 1
	}
	endIdx := min(len(a.journals), startIdx+maxVisible)

	var cards []string
	if len(a.journals) == 0 {
		cards = append(cards, a.styles.Muted.Render("\n  No matching journals yet.\n  Press [n] to write today's entry."))
	} else {
		for i := startIdx; i < endIdx; i++ {
			j := a.journals[i]
			title := truncate(j.Topic, leftW-10)
			date := j.CreatedAt.Local().Format("Jan 02")
			moodDot := lipgloss.NewStyle().Foreground(p.MoodColor(j.MoodScore)).Bold(true).
				Render(fmt.Sprintf("● %d/10", j.MoodScore))
			emo := ""
			if j.PrimaryEmotion != "" {
				emo = " · " + j.PrimaryEmotion
			}
			line1 := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Text)).Render(title)
			line2 := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(date+"  ") + moodDot + a.styles.Muted.Render(truncate(emo, leftW-20))

			st := a.styles.Card
			if i == a.selectedIdx {
				st = a.styles.CardSelected
			}
			card := zone.Mark(fmt.Sprintf("journal_%d", i), st.Width(leftW-4).Render(line1+"\n"+line2))
			cards = append(cards, card)
		}
	}

	leftContent := lipgloss.JoinVertical(lipgloss.Left, searchBox, sortInfo, strings.Join(cards, "\n"))
	leftPane := a.styles.Panel.Width(leftW).Height(paneH).Render(leftContent)

	// Right Pane: Markdown Journal Reader + Delete Confirm banner if active
	a.readerVP.Width = rightW - 4
	a.readerVP.Height = paneH - 3
	rightInner := a.readerVP.View()
	if a.confirmDeleteID != 0 {
		banner := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Bg)).
			Background(lipgloss.Color(p.Danger)).
			Padding(0, 2).
			Render("Delete this journal permanently?  [y] Yes   [n] Cancel")
		rightInner = banner + "\n\n" + rightInner
	}
	rightPane := a.styles.PanelFocused.Width(rightW).Height(paneH).Render(rightInner)

	return lipgloss.NewStyle().Padding(0, 1).Render(
		lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane),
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
