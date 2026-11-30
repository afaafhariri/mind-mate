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
	zone "github.com/lrstanley/bubblezone"
)

func (a *App) updateChat(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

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
	case "up":
		if a.chatInput.Focused() {
			a.chatInput.Blur()
			a.chatVP.LineUp(2)
			return a, nil
		}
		if a.chatVP.AtTop() {
			a.enterNavMode()
			return a, nil
		}
		a.chatVP.LineUp(2)
		return a, nil
	case "down":
		if !a.chatInput.Focused() {
			if a.chatVP.AtBottom() {
				a.chatInput.Focus()
			} else {
				a.chatVP.LineDown(2)
			}
			return a, nil
		}
		return a, nil
	case "tab", "shift+tab", "backtab":
		if a.chatInput.Focused() {
			a.chatInput.Blur()
		} else {
			a.chatInput.Focus()
		}
		return a, nil
	case "enter":
		if !a.chatInput.Focused() {
			a.chatInput.Focus()
			return a, nil
		}
		if a.chatStreaming {
			return a, nil
		}
		q := strings.TrimSpace(a.chatInput.Value())
		if q == "" {
			return a, nil
		}
		return a, a.submitRAGQuery(q)
	}

	if !a.chatInput.Focused() {
		switch key {
		case "i":
			a.chatInput.Focus()
		case "j":
			if a.chatVP.AtBottom() {
				a.chatInput.Focus()
			} else {
				a.chatVP.LineDown(2)
			}
		case "k":
			a.chatVP.LineUp(2)
		}
		return a, nil
	}

	var cmd tea.Cmd
	a.chatInput, cmd = a.chatInput.Update(msg)
	return a, cmd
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
			// Let the goroutine hold ctx until stream completes cleanly.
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
	w := max(48, a.chatVP.Width-6)

	if len(a.chatMessages) == 0 {
		var setupHint string
		if !a.ragSvc.IsReady() {
			setupHint = "\n\n" + a.styles.BadgeWarn.Render("⚠ Gemini API Key not set yet — press [6] Settings (or set GEMINI_API_KEY env var) to unlock RAG Chat.")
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
		glamour.WithWordWrap(max(32, w-8)),
	)

	for _, m := range a.chatMessages {
		if m.Role == "user" {
			lbl := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("You")
			bubble := a.styles.UserBubble.Width(min(w, max(24, len(m.Content)+8))).Render(lbl + "\n" + m.Content)
			blocks = append(blocks, lipgloss.PlaceHorizontal(w, lipgloss.Right, bubble))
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
		}

		var citLine string
		if len(m.Citations) > 0 {
			var pills []string
			for _, c := range m.Citations {
				txt := fmt.Sprintf("[%d] %s · %s", c.Index, c.Date, truncate(c.Topic, 20))
				pills = append(pills, zone.Mark(fmt.Sprintf("cit_%d", c.Index), a.styles.CitationPill.Render(txt)))
			}
			citLine = "\n\n" + a.styles.Muted.Render("Sources (click to open): ") + strings.Join(pills, " ")
		}

		bubble := a.styles.AIBubble.Width(w).Render(lbl + "\n" + body + citLine)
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
	if a.chatInput.Focused() {
		inStyle = a.styles.PanelFocused
	}
	a.chatInput.Width = max(16, innerW-8)
	inputBox := inStyle.Width(panelBoxW).Render(
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("Ask ▸ ") + a.chatInput.View(),
	)

	// Voice bar sized to usableW
	var elapsed time.Duration
	recording := a.recorder != nil && a.recorder.IsRecording()
	if recording {
		elapsed = a.recorder.Elapsed()
	}
	voiceBar := components.RenderVoiceBar("voice_chat", recording, a.transcribing, elapsed, a.smoothBars, a.animPhase, a.styles, usableW)

	usedH := lipgloss.Height(inputBox) + lipgloss.Height(voiceBar)
	vpH := max(4, availHeight-usedH-2) // -2 for chatBox borders
	if a.chatVP.Width != innerW {
		a.chatVP.Width = innerW
		a.refreshChatViewport()
	}
	a.chatVP.Height = vpH

	chatBox := a.styles.Panel.Width(panelBoxW).Height(vpH).MaxHeight(vpH + 2).Render(a.chatVP.View())

	return lipgloss.NewStyle().Padding(0, 1).Render(
		lipgloss.JoinVertical(lipgloss.Left, chatBox, inputBox, voiceBar),
	)
}
