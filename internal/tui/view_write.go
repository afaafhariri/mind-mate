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
		a.enterNavMode()
		return a, nil
	case "tab":
		a.writeFocus = (a.writeFocus + 1) % 8
		a.syncWriteFocus()
		return a, nil
	case "shift+tab", "backtab":
		a.writeFocus = (a.writeFocus + 7) % 8
		a.syncWriteFocus()
		return a, nil
	}

	// Topic field (0): ↑ enters Nav Mode, ↓/Enter moves into Body.
	if a.writeFocus == 0 {
		switch key {
		case "up":
			a.enterNavMode()
			return a, nil
		case "down", "enter":
			a.writeFocus = 1
			a.syncWriteFocus()
			return a, nil
		}
		var cmd tea.Cmd
		a.topicInput, cmd = a.topicInput.Update(msg)
		return a, cmd
	}

	// Body textarea (1): ↑ on first line moves up to Title; ↓ on last line moves down to Mood.
	if a.writeFocus == 1 {
		switch key {
		case "up":
			if a.bodyInput.Line() == 0 {
				a.writeFocus = 0
				a.syncWriteFocus()
				return a, nil
			}
		case "down":
			if a.bodyInput.Line() >= a.bodyInput.LineCount()-1 {
				a.writeFocus = 2
				a.syncWriteFocus()
				return a, nil
			}
		}
		var cmd tea.Cmd
		a.bodyInput, cmd = a.bodyInput.Update(msg)
		return a, cmd
	}

	// Free vertical ↑/↓ navigation across Check-In & Actions (2..7).
	switch key {
	case "up", "k":
		a.writeFocus--
		a.syncWriteFocus()
		return a, nil
	case "down", "j":
		if a.writeFocus < 7 {
			a.writeFocus++
			a.syncWriteFocus()
		}
		return a, nil
	}

	// Mindful check-in & action controls (Mood=2, Anxiety=3, Sleep=4, Emotion=5, Triggers=6, Actions=7)
	switch a.writeFocus {
	case 2:
		switch key {
		case "left", "h", "-":
			a.draftMood = max(1, a.draftMood-1)
		case "right", "l", "+":
			a.draftMood = min(10, a.draftMood+1)
		}
	case 3:
		switch key {
		case "left", "h", "-":
			a.draftAnxiety = max(1, a.draftAnxiety-1)
		case "right", "l", "+":
			a.draftAnxiety = min(10, a.draftAnxiety+1)
		}
	case 4:
		switch key {
		case "left", "h", "-":
			a.draftSleep = max(1, a.draftSleep-1)
		case "right", "l", "+":
			a.draftSleep = min(10, a.draftSleep+1)
		}
	case 5:
		idx := indexOfString(domain.DefaultEmotions, a.draftEmotion)
		switch key {
		case "left", "h":
			idx = (idx - 1 + len(domain.DefaultEmotions)) % len(domain.DefaultEmotions)
			a.draftEmotion = domain.DefaultEmotions[idx]
		case "right", "l":
			idx = (idx + 1) % len(domain.DefaultEmotions)
			a.draftEmotion = domain.DefaultEmotions[idx]
		}
	case 6:
		// Move cursor across triggers with left/right and toggle with space/enter.
		n := len(domain.DefaultTriggers)
		switch key {
		case "left", "h":
			a.triggerCursor = (a.triggerCursor - 1 + n) % n
		case "right", "l":
			a.triggerCursor = (a.triggerCursor + 1) % n
		case " ", "enter":
			trig := domain.DefaultTriggers[a.triggerCursor]
			a.draftTriggers[trig] = !a.draftTriggers[trig]
		}
	case 7:
		switch key {
		case "left", "h":
			a.writeActionIdx = (a.writeActionIdx - 1 + 3) % 3
		case "right", "l":
			a.writeActionIdx = (a.writeActionIdx + 1) % 3
		case " ":
			switch a.writeActionIdx {
			case 0: // Voice: Hold Space to speak!
				if a.ptt.OnKeyHoldBeat(time.Now()) {
					return a, a.startVoiceRecording(TabWrite)
				}
				return a, nil
			case 1:
				return a, a.saveDraftCmd()
			case 2:
				return a, a.copyBodyToClipboard()
			}
		case "enter":
			switch a.writeActionIdx {
			case 0: // Voice: Enter toggles recording cleanly
				if a.ptt.Toggle() {
					return a, a.startVoiceRecording(TabWrite)
				}
				return a, a.stopVoiceAndTranscribe()
			case 1:
				return a, a.saveDraftCmd()
			case 2:
				return a, a.copyBodyToClipboard()
			}
		}
	}

	if key == "i" {
		if a.writeFocus >= 2 {
			a.writeFocus = 1
			a.syncWriteFocus()
		}
	}

	return a, nil
}

func (a *App) syncWriteFocus() {
	switch a.writeFocus {
	case 0:
		a.topicInput.Focus()
		a.bodyInput.Blur()
	case 1:
		a.topicInput.Blur()
		a.bodyInput.Focus()
	default:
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
	// Outer wrapper uses Padding(0, 1) => usable outer width is a.width - 2.
	// Bordered panels add +2 for left/right borders, so panelBoxW = usableW - 2.
	usableW := max(36, a.width-2)
	panelBoxW := max(34, usableW-2)
	innerW := max(30, panelBoxW-2) // inside panel Padding(0, 1)

	headingText := fmt.Sprintf("✎ %s · %s", timeGreeting(a.now), a.now.Format("Mon, Jan 2"))
	if a.editingID != 0 {
		headingText = fmt.Sprintf("✎ Editing Journal #%d", a.editingID)
	}
	heading := a.styles.Title.Render(truncate(headingText, max(16, usableW-14)))
	wordCount := len(strings.Fields(a.bodyInput.Value()))
	wcLabel := a.styles.Muted.Render(fmt.Sprintf("%d words", wordCount))
	topGap := max(1, usableW-lipgloss.Width(heading)-lipgloss.Width(wcLabel))
	topLine := heading + strings.Repeat(" ", topGap) + wcLabel

	// 1. Topic box
	a.topicInput.Width = max(16, innerW-8)
	topicStyle := a.styles.Panel
	if a.writeFocus == 0 {
		topicStyle = a.styles.PanelFocused
	}
	topicBox := topicStyle.Width(panelBoxW).Render(
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("Title: ") + a.topicInput.View(),
	)

	// 2. Mindful Check-In Card (responsive gauges + pill-wrapped Emotions & Triggers)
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

	gMood := components.RenderGauge(moodLbl, a.draftMood, p.MoodColor(a.draftMood), lipgloss.Color(p.Muted))
	gAnx := components.RenderGauge(anxLbl, a.draftAnxiety, p.AnxietyColor(a.draftAnxiety), lipgloss.Color(p.Muted))
	gSlp := components.RenderGauge(slpLbl, a.draftSleep, p.MoodColor(a.draftSleep), lipgloss.Color(p.Muted))

	var gauges string
	if lipgloss.Width(gMood)+lipgloss.Width(gAnx)+lipgloss.Width(gSlp)+6 <= innerW {
		gauges = gMood + "   " + gAnx + "   " + gSlp
	} else if lipgloss.Width(gMood)+lipgloss.Width(gAnx)+3 <= innerW {
		gauges = lipgloss.JoinVertical(lipgloss.Left, gMood+"   "+gAnx, gSlp)
	} else {
		gauges = lipgloss.JoinVertical(lipgloss.Left, gMood, gAnx, gSlp)
	}

	emoPrefix := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render("Emotion: ")
	if a.writeFocus == 5 {
		emoPrefix = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Primary)).Render("▸Emotion: ")
	}
	var emoPills []string
	for _, emo := range domain.DefaultEmotions {
		st := a.styles.Tag
		if emo == a.draftEmotion {
			st = a.styles.TagActive
		}
		emoPills = append(emoPills, st.Render(emo))
	}
	emoRow := components.WrapPills(emoPrefix, emoPills, innerW)

	trigPrefix := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render("Triggers: ")
	if a.writeFocus == 6 {
		trigPrefix = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Primary)).Render("▸Triggers: ")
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
		trigPills = append(trigPills, st.Render(label))
	}
	trigRow := components.WrapPills(trigPrefix, trigPills, innerW)

	checkInStyle := a.styles.Panel
	if a.writeFocus >= 2 && a.writeFocus <= 6 {
		checkInStyle = a.styles.PanelFocused
	}
	checkInBox := checkInStyle.Width(panelBoxW).Render(lipgloss.JoinVertical(lipgloss.Left, gauges, emoRow, trigRow))

	// 3. Action bar (Voice + Save + Copy — stacks cleanly when narrow, 100% keyboard-driven)
	var elapsed time.Duration
	recording := a.recorder != nil && a.recorder.IsRecording()
	if recording {
		elapsed = a.recorder.Elapsed()
	}
	voiceMaxW := usableW
	if usableW >= 96 {
		voiceMaxW = usableW - 44
	}
	voiceFocused := a.writeFocus == 7 && a.writeActionIdx == 0
	saveFocused := a.writeFocus == 7 && a.writeActionIdx == 1
	copyFocused := a.writeFocus == 7 && a.writeActionIdx == 2

	voicePill := components.RenderVoiceBar(voiceFocused, recording, a.transcribing, elapsed, a.smoothBars, a.animPhase, a.styles, voiceMaxW)

	saveLabel := " 💾 Save (Alt+S/F5) "
	if usableW < 85 {
		saveLabel = " 💾 Save "
	}
	if saveFocused {
		saveLabel = " ▸ 💾 Save (Enter) "
	}
	if a.savingJournal {
		saveLabel = " ⟳ Saving... "
	}
	saveBorder := lipgloss.RoundedBorder()
	saveBorderColor := lipgloss.Color(p.Success)
	if saveFocused {
		saveBorder = lipgloss.ThickBorder()
		saveBorderColor = lipgloss.Color(p.Primary)
	}
	saveBtn := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Bg)).
		Background(lipgloss.Color(p.Success)).
		Border(saveBorder).
		BorderForeground(saveBorderColor).
		Padding(0, 1).
		Render(saveLabel)

	copyLabel := "📋 Copy (Ctrl+Y)"
	if usableW < 95 {
		copyLabel = "📋 Copy"
	}
	if copyFocused {
		copyLabel = "▸ 📋 Copy (Enter)"
	}
	copyBorder := lipgloss.RoundedBorder()
	copyBorderColor := lipgloss.Color(p.Muted)
	copyFg := lipgloss.Color(p.Subtext)
	if copyFocused {
		copyBorder = lipgloss.ThickBorder()
		copyBorderColor = lipgloss.Color(p.Secondary)
		copyFg = lipgloss.Color(p.Text)
	}
	copyBtn := lipgloss.NewStyle().
		Bold(copyFocused).
		Foreground(copyFg).
		Border(copyBorder).
		BorderForeground(copyBorderColor).
		Padding(0, 1).
		Render(copyLabel)

	btnPair := lipgloss.JoinHorizontal(lipgloss.Center, saveBtn, " ", copyBtn)
	var actionRow string
	if lipgloss.Width(voicePill)+lipgloss.Width(btnPair)+2 <= usableW {
		actionRow = lipgloss.JoinHorizontal(lipgloss.Center, voicePill, "  ", btnPair)
	} else {
		actionRow = lipgloss.JoinVertical(lipgloss.Left, voicePill, btnPair)
	}

	// 4. Body editor box — exact dynamic height computed from measured sibling boxes!
	usedH := lipgloss.Height(topLine) + lipgloss.Height(topicBox) + lipgloss.Height(checkInBox) + lipgloss.Height(actionRow)
	bodyInnerH := max(2, availHeight-usedH-2) // -2 for bodyBox top/bottom borders
	a.bodyInput.SetHeight(bodyInnerH)
	a.bodyInput.SetWidth(max(24, innerW-1))

	bodyStyle := a.styles.Panel
	if a.writeFocus == 1 {
		bodyStyle = a.styles.PanelFocused
	}
	bodyBox := bodyStyle.Width(panelBoxW).Render(a.bodyInput.View())

	return lipgloss.NewStyle().Padding(0, 1).Render(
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
