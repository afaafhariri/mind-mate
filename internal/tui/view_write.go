package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/afaafhariri/mind-mate/internal/domain"
	"github.com/afaafhariri/mind-mate/internal/tui/components"
	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	zone "github.com/lrstanley/bubblezone"
)

func (a *App) resetWriteDraft() {
	a.editingID = 0
	a.topicInput.SetValue("")
	a.bodyInput.SetValue("")
	a.draftMood = 7
	a.draftAnxiety = 3
	a.draftSleep = 7
	a.draftEmotion = "calm"
	a.draftTriggers = make(map[string]bool)
	a.writeFocus = 0
	a.topicInput.Focus()
	a.bodyInput.Blur()
}

func (a *App) loadJournalIntoDraft(j domain.Journal) {
	a.editingID = j.ID
	a.topicInput.SetValue(j.Topic)
	a.bodyInput.SetValue(j.Body)
	a.draftMood = j.MoodScore
	if a.draftMood == 0 {
		a.draftMood = 5
	}
	a.draftAnxiety = j.AnxietyLevel
	if a.draftAnxiety == 0 {
		a.draftAnxiety = 3
	}
	a.draftSleep = j.SleepQuality
	if a.draftSleep == 0 {
		a.draftSleep = 7
	}
	a.draftEmotion = j.PrimaryEmotion
	if a.draftEmotion == "" {
		a.draftEmotion = "calm"
	}
	a.draftTriggers = make(map[string]bool)
	for _, t := range j.Triggers {
		a.draftTriggers[t] = true
	}
	a.writeFocus = 1
	a.topicInput.Blur()
	a.bodyInput.Focus()
}

func (a *App) updateWrite(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	switch key {
	case "ctrl+s", "alt+s", "f5":
		return a, a.saveDraftCmd()
	case "ctrl+y":
		return a, a.copyBodyToClipboard()
	case "esc":
		// Blur inputs so user can press 1-6, t, q easily.
		a.writeFocus = 2
		a.topicInput.Blur()
		a.bodyInput.Blur()
		return a, nil
	case "tab":
		a.writeFocus = (a.writeFocus + 1) % 8
		a.syncWriteFocus()
		return a, nil
	case "shift+tab":
		a.writeFocus = (a.writeFocus + 7) % 8
		a.syncWriteFocus()
		return a, nil
	}

	// Topic field
	if a.writeFocus == 0 {
		if key == "enter" {
			a.writeFocus = 1
			a.syncWriteFocus()
			return a, nil
		}
		var cmd tea.Cmd
		a.topicInput, cmd = a.topicInput.Update(msg)
		return a, cmd
	}

	// Body textarea
	if a.writeFocus == 1 {
		var cmd tea.Cmd
		a.bodyInput, cmd = a.bodyInput.Update(msg)
		return a, cmd
	}

	// Mindful check-in controls (Mood=2, Anxiety=3, Sleep=4, Emotion=5, Triggers=6)
	switch a.writeFocus {
	case 2:
		if key == "left" || key == "h" || key == "-" {
			a.draftMood = max(1, a.draftMood-1)
		} else if key == "right" || key == "l" || key == "+" {
			a.draftMood = min(10, a.draftMood+1)
		}
	case 3:
		if key == "left" || key == "h" || key == "-" {
			a.draftAnxiety = max(1, a.draftAnxiety-1)
		} else if key == "right" || key == "l" || key == "+" {
			a.draftAnxiety = min(10, a.draftAnxiety+1)
		}
	case 4:
		if key == "left" || key == "h" || key == "-" {
			a.draftSleep = max(1, a.draftSleep-1)
		} else if key == "right" || key == "l" || key == "+" {
			a.draftSleep = min(10, a.draftSleep+1)
		}
	case 5:
		idx := indexOfString(domain.DefaultEmotions, a.draftEmotion)
		if key == "left" || key == "h" {
			idx = (idx - 1 + len(domain.DefaultEmotions)) % len(domain.DefaultEmotions)
			a.draftEmotion = domain.DefaultEmotions[idx]
		} else if key == "right" || key == "l" {
			idx = (idx + 1) % len(domain.DefaultEmotions)
			a.draftEmotion = domain.DefaultEmotions[idx]
		}
	case 6:
		// Move cursor across triggers with left/right and toggle with space/enter.
		n := len(domain.DefaultTriggers)
		if key == "left" || key == "h" {
			a.triggerCursor = (a.triggerCursor - 1 + n) % n
		} else if key == "right" || key == "l" {
			a.triggerCursor = (a.triggerCursor + 1) % n
		} else if key == " " || key == "enter" {
			trig := domain.DefaultTriggers[a.triggerCursor]
			a.draftTriggers[trig] = !a.draftTriggers[trig]
		}
	case 7:
		if key == "enter" || key == " " {
			return a, a.saveDraftCmd()
		}
	}

	if key == "i" || key == "enter" {
		if a.writeFocus >= 2 && a.writeFocus <= 5 {
			a.writeFocus = 1
			a.syncWriteFocus()
		}
	}

	return a, nil
}

func (a *App) syncWriteFocus() {
	if a.writeFocus == 0 {
		a.topicInput.Focus()
		a.bodyInput.Blur()
	} else if a.writeFocus == 1 {
		a.topicInput.Blur()
		a.bodyInput.Focus()
	} else {
		a.topicInput.Blur()
		a.bodyInput.Blur()
	}
}

func (a *App) saveDraftCmd() tea.Cmd {
	if a.savingJournal {
		return nil
	}
	topic := strings.TrimSpace(a.topicInput.Value())
	body := strings.TrimSpace(a.bodyInput.Value())
	if topic == "" && body == "" {
		a.setToast("Write a title or reflection before saving.", true)
		return nil
	}
	if topic == "" {
		topic = a.now.Format("Mon, Jan 2") + " Reflection"
	}

	var triggers []string
	for _, t := range domain.DefaultTriggers {
		if a.draftTriggers[t] {
			triggers = append(triggers, t)
		}
	}

	a.savingJournal = true
	j := &domain.Journal{
		ID:             a.editingID,
		Topic:          topic,
		Body:           body,
		MoodScore:      a.draftMood,
		AnxietyLevel:   a.draftAnxiety,
		SleepQuality:   a.draftSleep,
		PrimaryEmotion: a.draftEmotion,
		Triggers:       triggers,
	}
	st := a.store
	isNew := a.editingID == 0

	return func() tea.Msg {
		var err error
		if isNew {
			err = st.CreateJournal(j)
		} else {
			err = st.UpdateJournal(j)
		}
		return journalSavedMsg{journal: j, isNew: isNew, err: err}
	}
}

func (a *App) viewWrite(availHeight int) string {
	p := a.styles.Palette
	panelW := max(44, a.width-4)

	headingText := fmt.Sprintf("✎  %s · %s", timeGreeting(a.now), a.now.Format("Monday, Jan 2"))
	if a.editingID != 0 {
		headingText = fmt.Sprintf("✎  Editing Journal #%d", a.editingID)
	}
	heading := a.styles.Title.Render(headingText)
	wordCount := len(strings.Fields(a.bodyInput.Value()))
	wcLabel := a.styles.Muted.Render(fmt.Sprintf("%d words", wordCount))
	topLine := lipgloss.JoinHorizontal(lipgloss.Center, heading, strings.Repeat(" ", max(2, panelW-lipgloss.Width(heading)-lipgloss.Width(wcLabel)-4)), wcLabel)

	// Topic box
	topicStyle := a.styles.Panel
	if a.writeFocus == 0 {
		topicStyle = a.styles.PanelFocused
	}
	topicBox := topicStyle.Width(panelW).Render(
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("Title: ") + a.topicInput.View(),
	)

	// Body editor box
	bodyStyle := a.styles.Panel
	if a.writeFocus == 1 {
		bodyStyle = a.styles.PanelFocused
	}
	// Dynamically fit textarea height to available screen space.
	editorH := max(5, availHeight-16)
	a.bodyInput.SetHeight(editorH)
	a.bodyInput.SetWidth(max(36, panelW-4))
	bodyBox := bodyStyle.Width(panelW).Render(a.bodyInput.View())

	// Mindful Check-In Card (replaces AI metric extraction!)
	moodLbl := "Mood"
	if a.writeFocus == 2 {
		moodLbl = "▸Mood"
	}
	anxLbl := "Anxiety"
	if a.writeFocus == 3 {
		anxLbl = "▸Anxiety"
	}
	slpLbl := "Sleep"
	if a.writeFocus == 4 {
		slpLbl = "▸Sleep"
	}

	gauges := lipgloss.JoinHorizontal(
		lipgloss.Left,
		components.RenderGauge(moodLbl, a.draftMood, p.MoodColor(a.draftMood), lipgloss.Color(p.Muted)),
		"   ",
		components.RenderGauge(anxLbl, a.draftAnxiety, p.AnxietyColor(a.draftAnxiety), lipgloss.Color(p.Muted)),
		"   ",
		components.RenderGauge(slpLbl, a.draftSleep, p.MoodColor(a.draftSleep), lipgloss.Color(p.Muted)),
	)

	// Emotions row
	emoPrefix := "Emotion: "
	if a.writeFocus == 5 {
		emoPrefix = "▸Emotion: "
	}
	var emoPills []string
	for _, emo := range domain.DefaultEmotions {
		st := a.styles.Tag
		if emo == a.draftEmotion {
			st = a.styles.TagActive
		}
		emoPills = append(emoPills, zone.Mark("emo_"+emo, st.Render(emo)))
	}
	emoRow := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(emoPrefix) + strings.Join(emoPills, " ")

	// Triggers row
	trigPrefix := "Triggers: "
	if a.writeFocus == 6 {
		trigPrefix = "▸Triggers: "
	}
	var trigPills []string
	for i, trig := range domain.DefaultTriggers {
		selected := a.draftTriggers[trig]
		focused := a.writeFocus == 6 && i == a.triggerCursor

		label := "#" + trig
		if selected {
			label = "✓ #" + trig
		}
		if focused {
			label = "[" + label + "]"
		}

		st := a.styles.Tag
		if selected && focused {
			st = a.styles.TagActive.Background(lipgloss.Color(p.Primary)).Underline(true)
		} else if selected {
			st = a.styles.TagActive.Background(lipgloss.Color(p.Tertiary))
		} else if focused {
			st = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Bg)).Background(lipgloss.Color(p.Primary)).Padding(0, 1)
		}
		trigPills = append(trigPills, zone.Mark("trig_"+trig, st.Render(label)))
	}
	trigRow := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(trigPrefix) + strings.Join(trigPills, " ")

	checkInStyle := a.styles.Panel
	if a.writeFocus >= 2 && a.writeFocus <= 6 {
		checkInStyle = a.styles.PanelFocused
	}
	checkInBox := checkInStyle.Width(panelW).Render(lipgloss.JoinVertical(lipgloss.Left, gauges, emoRow, trigRow))

	// Voice Push-to-Talk bar + Save pill
	var elapsed time.Duration
	recording := a.recorder != nil && a.recorder.IsRecording()
	if recording {
		elapsed = a.recorder.Elapsed()
	}
	voicePill := components.RenderVoiceBar("voice_write", recording, a.transcribing, elapsed, a.smoothBars, a.animPhase, a.styles)

	saveLabel := " 💾 Save Entry (Alt+S / F5) "
	if a.writeFocus == 7 {
		saveLabel = " ▸ 💾 Save Entry (Enter) "
	}
	if a.savingJournal {
		saveLabel = " ⟳ Saving... "
	}
	saveBorder := lipgloss.RoundedBorder()
	saveBorderColor := lipgloss.Color(p.Success)
	if a.writeFocus == 7 {
		saveBorder = lipgloss.ThickBorder()
		saveBorderColor = lipgloss.Color(p.Primary)
	}
	saveBtn := zone.Mark("btn_save", lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Bg)).
		Background(lipgloss.Color(p.Success)).
		Border(saveBorder).
		BorderForeground(saveBorderColor).
		Padding(0, 1).
		Render(saveLabel))

	copyBtn := zone.Mark("btn_copy", lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.Subtext)).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(p.Muted)).
		Padding(0, 1).
		Render("📋 Copy (Ctrl+Y)"))

	actionRow := lipgloss.JoinHorizontal(lipgloss.Center, voicePill, "  ", saveBtn, "  ", copyBtn)

	return lipgloss.NewStyle().Padding(0, 2).Render(
		lipgloss.JoinVertical(lipgloss.Left, topLine, topicBox, bodyBox, checkInBox, actionRow),
	)
}

func (a *App) copyBodyToClipboard() tea.Cmd {
	txt := a.bodyInput.Value()
	if strings.TrimSpace(txt) == "" {
		a.setToast("Nothing in body to copy yet.", true)
		return nil
	}
	if err := clipboard.WriteAll(txt); err != nil {
		a.setToast("Clipboard copy failed: "+err.Error(), true)
		return nil
	}
	a.setToast("Copied journal body to clipboard!", false)
	return nil
}

func indexOfString(slice []string, target string) int {
	for i, s := range slice {
		if s == target {
			return i
		}
	}
	return 0
}
