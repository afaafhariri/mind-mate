package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/afaafhariri/mind-mate/internal/domain"
	"github.com/afaafhariri/mind-mate/internal/tui/components"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

func (a *App) syncChatFocus() {
	if a.chatFocus == 0 {
		a.chatInput.Focus()
	} else {
		a.chatInput.Blur()
	}
}

func (a *App) updateChat(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	hasCits := len(a.lastCitations) > 0

	switch key {
	case "esc":
		a.enterNavMode()
		return a, nil
	case "pgup", "ctrl+u":
		a.chatVP.HalfViewUp()
		return a, nil
	case "pgdown", "ctrl+d":
		a.chatVP.HalfViewDown()
		return a, nil
	case "tab":
		switch a.chatFocus {
		case 0:
			a.chatFocus = 1 // Voice control
		case 1:
			if hasCits {
				a.chatFocus = 2 // Citations selector
			} else {
				a.chatFocus = 3 // History scroll
			}
		case 2:
			a.chatFocus = 3
		default:
			a.chatFocus = 0
		}
		a.syncChatFocus()
		return a, nil
	case "shift+tab", "backtab":
		switch a.chatFocus {
		case 0:
			a.chatFocus = 3
		case 1:
			a.chatFocus = 0
		case 2:
			a.chatFocus = 1
		default:
			if hasCits {
				a.chatFocus = 2
			} else {
				a.chatFocus = 1
			}
		}
		a.syncChatFocus()
		return a, nil
	case "up":
		switch a.chatFocus {
		case 0: // Input -> History scroll
			a.chatFocus = 3
			a.syncChatFocus()
			a.chatVP.LineUp(2)
		case 1: // Voice -> Input
			a.chatFocus = 0
			a.syncChatFocus()
		case 2: // Citations -> Voice
			a.chatFocus = 1
			a.syncChatFocus()
		case 3: // History scroll
			if a.chatVP.AtTop() {
				a.enterNavMode()
			} else {
				a.chatVP.LineUp(2)
			}
		}
		return a, nil
	case "down":
		switch a.chatFocus {
		case 0: // Input -> Voice
			a.chatFocus = 1
			a.syncChatFocus()
		case 1: // Voice -> Citations (if any)
			if hasCits {
				a.chatFocus = 2
				a.syncChatFocus()
			}
		case 3: // History scroll -> Input at bottom
			if a.chatVP.AtBottom() {
				a.chatFocus = 0
				a.syncChatFocus()
			} else {
				a.chatVP.LineDown(2)
			}
		}
		return a, nil
	}

	// Focus-specific handling
	switch a.chatFocus {
	case 0: // Ask Input
		if key == "enter" {
			if a.chatStreaming {
				return a, nil
			}
			q := strings.TrimSpace(a.chatInput.Value())
			if q == "" {
				return a, nil
			}
			return a, a.submitRAGQuery(q)
		}
		var cmd tea.Cmd
		a.chatInput, cmd = a.chatInput.Update(msg)
		return a, cmd

	case 1: // Voice control (Hold Space or Enter to toggle)
		switch key {
		case " ":
			if a.ptt.OnKeyHoldBeat(time.Now()) {
				return a, a.startVoiceRecording(TabChat)
			}
			return a, nil
		case "enter":
			if a.ptt.Toggle() {
				return a, a.startVoiceRecording(TabChat)
			}
			return a, a.stopVoiceAndTranscribe()
		case "i":
			a.chatFocus = 0
			a.syncChatFocus()
		}
		return a, nil

	case 2: // Sources / Citations selector (←/→ + Enter opens journal!)
		if !hasCits {
			a.chatFocus = 0
			a.syncChatFocus()
			return a, nil
		}
		n := len(a.lastCitations)
		switch key {
		case "left", "h":
			a.chatCitIdx = (a.chatCitIdx - 1 + n) % n
		case "right", "l":
			a.chatCitIdx = (a.chatCitIdx + 1) % n
		case "enter", " ":
			if a.chatCitIdx < n {
				a.jumpToJournalByID(a.lastCitations[a.chatCitIdx].JournalID)
			}
		case "i":
			a.chatFocus = 0
			a.syncChatFocus()
		}
		return a, nil

	case 3: // History scroll
		switch key {
		case "i", "enter":
			a.chatFocus = 0
			a.syncChatFocus()
		case "j":
			if a.chatVP.AtBottom() {
				a.chatFocus = 0
				a.syncChatFocus()
			} else {
				a.chatVP.LineDown(2)
			}
		case "k":
			a.chatVP.LineUp(2)
		}
		return a, nil
	}

	return a, nil
}

func (a *App) submitRAGQuery(query string) tea.Cmd {
	if !a.ragSvc.IsReady() {
		a.setToast("Add your GEMINI_API_KEY in Settings [6] to use RAG Chat.", true)
		return nil
	}

	historyCopy := make([]domain.ChatMessage, len(a.chatMessages))
	copy(historyCopy, a.chatMessages)

	a.chatMessages = append(a.chatMessages, domain.ChatMessage{
		Role:      "user",
		Content:   query,
		Timestamp: time.Now(),
	})
	a.chatInput.SetValue("")
	a.chatCitIdx = 0
	a.chatStreaming = true
	a.refreshChatViewport()

	svc := a.ragSvc
	return tea.Batch(
		a.animTickCmd(),
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			res, err := svc.AskStream(ctx, query, historyCopy)
			if err != nil {
				cancel()
				return ragStreamStartedMsg{err: err}
			}
			go func() {
				<-ctx.Done()
				cancel()
			}()
			return ragStreamStartedMsg{
				citations: res.Citations,
				stream:    res.Stream,
			}
		},
	)
}

func (a *App) refreshChatViewport() {
	p := a.styles.Palette
	vpW := max(32, a.chatVP.Width)
	bubbleBoxW := max(28, vpW-2) // +2 borders = vpW
	innerTextW := max(24, bubbleBoxW-2)

	if len(a.chatMessages) == 0 {
		var setupHint string
		if !a.ragSvc.IsReady() {
			setupHint = "\n\n" + a.styles.BadgeWarn.Render("⚠ Gemini API Key not set yet — press Esc then [6] Settings (or set GEMINI_API_KEY).")
		} else {
			setupHint = "\n\n" + a.styles.BadgeOK.Render(fmt.Sprintf("● Connected to Gemini RAG (%d memory chunks indexed)", a.store.IndexedChunkCount()))
		}
		welcome := lipgloss.JoinVertical(
			lipgloss.Center,
			"",
			a.styles.Title.Render("✦ Ask Your Journals (Hybrid Vector + FTS5 RAG)"),
			"",
			a.styles.Muted.Render("Your questions are grounded strictly in your personal SQLite journal entries."),
			a.styles.Muted.Render("Try asking: \"What lifted my mood this month?\" or \"When did I feel most calm?\""),
			setupHint,
		)
		a.chatVP.SetContent(welcome)
		return
	}

	var blocks []string
	renderer, _ := glamour.NewTermRenderer(
		glamour.WithStylePath("dark"),
		glamour.WithWordWrap(max(22, innerTextW-2)),
	)

	for _, m := range a.chatMessages {
		if m.Role == "user" {
			lbl := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("You")
			uBoxW := min(bubbleBoxW, max(20, lipgloss.Width(m.Content)+4))
			uText := lipgloss.NewStyle().Width(max(16, uBoxW-2)).Render(m.Content)
			bubble := a.styles.UserBubble.Width(uBoxW).Render(lbl + "\n" + uText)
			blocks = append(blocks, lipgloss.PlaceHorizontal(vpW, lipgloss.Right, bubble))
			continue
		}

		lbl := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Primary)).Render("✦ Mind Mate RAG")
		body := m.Content
		if body == "" && a.chatStreaming {
			dots := strings.Repeat("·", (int(a.animPhase*6)%3)+1)
			body = a.styles.Muted.Render("Retrieving relevant journal memories" + dots)
		} else if renderer != nil && body != "" && !a.chatStreaming {
			if rendered, err := renderer.Render(body); err == nil {
				body = strings.TrimSpace(rendered)
			}
		} else if body != "" {
			body = lipgloss.NewStyle().Width(innerTextW).Render(body)
		}

		bubble := a.styles.AIBubble.Width(bubbleBoxW).Render(lbl + "\n" + body)
		blocks = append(blocks, bubble)
	}

	a.chatVP.SetContent(strings.Join(blocks, "\n\n"))
	a.chatVP.GotoBottom()
}

func (a *App) viewChat(availHeight int) string {
	p := a.styles.Palette
	usableW := max(36, a.width-2)
	panelBoxW := max(34, usableW-2)
	innerW := max(30, panelBoxW-2)

	// Input box
	inStyle := a.styles.Panel
	if a.chatFocus == 0 {
		inStyle = a.styles.PanelFocused
	}
	a.chatInput.Width = max(16, innerW-8)
	inputBox := inStyle.Width(panelBoxW).Render(
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("Ask ▸ ") + a.chatInput.View(),
	)

	// Voice bar (keyboard-focusable via ↓ / Tab)
	var elapsed time.Duration
	recording := a.recorder != nil && a.recorder.IsRecording()
	if recording {
		elapsed = a.recorder.Elapsed()
	}
	voiceBar := components.RenderVoiceBar(a.chatFocus == 1, recording, a.transcribing, elapsed, a.smoothBars, a.animPhase, a.styles, usableW)

	// Dedicated keyboard-navigable Sources bar (←/→ + Enter opens journal!)
	var citBar string
	if len(a.lastCitations) > 0 {
		prefix := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render("Sources: ")
		if a.chatFocus == 2 {
			prefix = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Primary)).Render("▸Sources (←/→ Enter): ")
		}
		var pills []string
		for i, c := range a.lastCitations {
			txt := fmt.Sprintf("[%d] %s · %s", c.Index, c.Date, truncate(c.Topic, 18))
			st := a.styles.CitationPill
			if a.chatFocus == 2 && i == a.chatCitIdx {
				st = st.Background(lipgloss.Color(p.Primary)).Underline(true)
				txt = "▸" + txt + "◂"
			}
			pills = append(pills, st.Render(txt))
		}
		citBar = components.WrapPills(prefix, pills, usableW)
	}

	usedH := lipgloss.Height(inputBox) + lipgloss.Height(voiceBar)
	if citBar != "" {
		usedH += lipgloss.Height(citBar)
	}
	vpH := max(4, availHeight-usedH-2)
	if a.chatVP.Width != innerW {
		a.chatVP.Width = innerW
		a.refreshChatViewport()
	}
	a.chatVP.Height = vpH

	chatStyle := a.styles.Panel
	if a.chatFocus == 3 {
		chatStyle = a.styles.PanelFocused
	}
	chatBox := chatStyle.Width(panelBoxW).Height(vpH).MaxHeight(vpH + 2).Render(a.chatVP.View())

	rows := []string{chatBox, inputBox, voiceBar}
	if citBar != "" {
		rows = append(rows, citBar)
	}
	return lipgloss.NewStyle().Padding(0, 1).Render(
		lipgloss.JoinVertical(lipgloss.Left, rows...),
	)
}
