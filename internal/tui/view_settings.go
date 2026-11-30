package tui

import (
	"fmt"
	"strings"

	"github.com/afaafhariri/mind-mate/internal/tui/components"
	"github.com/afaafhariri/mind-mate/internal/tui/theme"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (a *App) blurSettingsInputs() {
	a.setNameInput.Blur()
	a.setKeyInput.Blur()
	a.setChatInput.Blur()
	a.setEmbedInput.Blur()
}

func (a *App) focusSettingsInput(idx int) {
	a.blurSettingsInputs()
	switch idx {
	case 0:
		a.setNameInput.Focus()
	case 1:
		a.setKeyInput.Focus()
	case 2:
		a.setChatInput.Focus()
	case 3:
		a.setEmbedInput.Focus()
	}
}

func (a *App) updateSettings(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	switch key {
	case "esc":
		a.enterNavMode()
		return a, nil
	case "tab", "down":
		if a.settingsFocus < 0 {
			a.settingsFocus = 0
		} else {
			a.settingsFocus = (a.settingsFocus + 1) % 8
		}
		a.focusSettingsInput(a.settingsFocus)
		return a, nil
	case "shift+tab", "backtab", "up":
		if a.settingsFocus <= 0 {
			a.enterNavMode()
			return a, nil
		}
		a.settingsFocus--
		a.focusSettingsInput(a.settingsFocus)
		return a, nil
	case "left", "h":
		switch a.settingsFocus {
		case 4: // Themes row
			all := theme.All()
			idx := 0
			for i, t := range all {
				if t.ID == a.cfg.Theme {
					idx = i
					break
				}
			}
			prev := all[(idx-1+len(all))%len(all)]
			a.cfg.Theme = prev.ID
			a.styles = theme.NewStyles(prev)
			_ = a.cfg.Save()
			a.setToast("Theme: "+prev.Name, false)
			return a, nil
		case 6: // Re-index -> Save
			a.settingsFocus = 5
			return a, nil
		case 7: // Vault Lock -> Re-index
			a.settingsFocus = 6
			return a, nil
		}
	case "right", "l":
		switch a.settingsFocus {
		case 4: // Themes row
			next := theme.Next(a.cfg.Theme)
			a.cfg.Theme = next.ID
			a.styles = theme.NewStyles(next)
			_ = a.cfg.Save()
			a.setToast("Theme: "+next.Name, false)
			return a, nil
		case 5: // Save -> Re-index
			a.settingsFocus = 6
			return a, nil
		case 6: // Re-index -> Vault Lock
			a.settingsFocus = 7
			return a, nil
		}
	case "alt+s", "f5":
		return a, a.saveSettings()
	case "enter":
		switch a.settingsFocus {
		case 5:
			return a, a.saveSettings()
		case 6:
			return a, a.triggerReindex()
		case 7:
			a.openVaultModal(!a.store.IsEncrypted())
			return a, nil
		default:
			if a.settingsFocus >= 0 && a.settingsFocus < 5 {
				a.settingsFocus++
				a.focusSettingsInput(a.settingsFocus)
			}
		}
		return a, nil
	case " ":
		switch a.settingsFocus {
		case 5:
			return a, a.saveSettings()
		case 6:
			return a, a.triggerReindex()
		case 7:
			a.openVaultModal(!a.store.IsEncrypted())
			return a, nil
		}
	}

	if a.settingsFocus == -1 {
		if key == "i" {
			a.settingsFocus = 0
			a.focusSettingsInput(0)
		}
		return a, nil
	}

	var cmd tea.Cmd
	switch a.settingsFocus {
	case 0:
		a.setNameInput, cmd = a.setNameInput.Update(msg)
	case 1:
		a.setKeyInput, cmd = a.setKeyInput.Update(msg)
	case 2:
		a.setChatInput, cmd = a.setChatInput.Update(msg)
	case 3:
		a.setEmbedInput, cmd = a.setEmbedInput.Update(msg)
	}
	return a, cmd
}

func (a *App) triggerReindex() tea.Cmd {
	if !a.ragSvc.IsReady() {
		a.setToast("Set your Gemini API key first.", true)
		return nil
	}
	a.ragIndexing = true
	a.setToast("Re-indexing unindexed journals for RAG...", false)
	return a.reindexMissingCmd()
}

func (a *App) saveSettings() tea.Cmd {
	a.cfg.UserName = strings.TrimSpace(a.setNameInput.Value())
	if a.cfg.UserName == "" {
		a.cfg.UserName = "Friend"
	}
	a.cfg.GeminiAPIKey = strings.TrimSpace(a.setKeyInput.Value())
	if v := strings.TrimSpace(a.setChatInput.Value()); v != "" {
		a.cfg.ChatModel = v
	}
	if v := strings.TrimSpace(a.setEmbedInput.Value()); v != "" {
		a.cfg.EmbedModel = v
	}

	a.gemini.SetCredentials(a.cfg.GeminiAPIKey, a.cfg.ChatModel, a.cfg.EmbedModel)

	if err := a.cfg.Save(); err != nil {
		a.setToast("Failed to save config: "+err.Error(), true)
		return nil
	}
	a.setToast("Settings saved! RAG & Voice ready.", false)

	if a.ragSvc.IsReady() {
		a.ragIndexing = true
		return a.reindexMissingCmd()
	}
	return nil
}

func (a *App) viewSettings(availHeight int) string {
	p := a.styles.Palette
	boxW := min(76, max(36, a.width-4))
	innerW := max(28, boxW-6)

	// Keep inputs sized cleanly inside the card.
	inW := max(18, innerW-6)
	a.setNameInput.Width = inW
	a.setKeyInput.Width = inW
	a.setChatInput.Width = inW
	a.setEmbedInput.Width = inW

	field := func(idx int, label, view string) string {
		prefix := "  "
		lblStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext))
		if a.settingsFocus == idx {
			prefix = "▸ "
			lblStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Primary))
		}
		return lblStyle.Render(truncate(prefix+label, innerW)) + "\n    " + view
	}

	keyStatus := a.styles.BadgeWarn.Render("○ No API Key")
	if a.gemini.HasAPIKey() {
		keyStatus = a.styles.BadgeOK.Render("● Gemini Active")
	}
	vaultStatus := a.styles.Muted.Render("🔓 Unencrypted")
	if a.store.IsEncrypted() {
		vaultStatus = a.styles.BadgeOK.Render("🔒 AES-256 Vault")
	}
	statusLine := keyStatus + "  " + vaultStatus

	var themeList []string
	for _, t := range theme.All() {
		st := a.styles.Tag
		if t.ID == a.cfg.Theme {
			st = a.styles.TagActive
		}
		themeList = append(themeList, st.Render(t.Name))
	}
	themeRow := components.WrapPills("  ", themeList, innerW)

	saveStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.Subtext)).
		Background(lipgloss.Color(p.Surface)).
		Padding(0, 2)
	saveLabel := "  Save  "
	if a.settingsFocus == 5 {
		saveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Bg)).
			Background(lipgloss.Color(p.Success)).
			Padding(0, 2)
		saveLabel = "▸ Save ◂"
	}

	reindexStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.Subtext)).
		Background(lipgloss.Color(p.Surface)).
		Padding(0, 2)
	reindexLabel := fmt.Sprintf("  Re-index RAG (%d)  ", a.store.IndexedChunkCount())
	if a.settingsFocus == 6 {
		reindexStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Bg)).
			Background(lipgloss.Color(p.Secondary)).
			Padding(0, 2)
		reindexLabel = fmt.Sprintf("▸ Re-index RAG (%d) ◂", a.store.IndexedChunkCount())
	}

	vaultStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.Subtext)).
		Background(lipgloss.Color(p.Surface)).
		Padding(0, 1)
	vaultBtnText := "🔒 Encrypt Vault"
	if a.store.IsEncrypted() {
		vaultBtnText = "🔓 Disable Lock"
	}
	if a.settingsFocus == 7 {
		vaultStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Bg)).
			Background(lipgloss.Color(p.Tertiary)).
			Padding(0, 1)
		vaultBtnText = "▸ " + vaultBtnText + " ◂"
	}

	actionRow := components.WrapPills("  ", []string{
		saveStyle.Render(saveLabel),
		reindexStyle.Render(reindexLabel),
		vaultStyle.Render(vaultBtnText),
	}, innerW)

	themeHeader := a.styles.Subtitle.Render("  Themes (←/→ to switch):")
	if a.settingsFocus == 4 {
		themeHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Primary)).Render("▸ Themes (←/→ to switch):")
	}

	compact := availHeight < 24
	var rows []string
	rows = append(rows, a.styles.Title.Render("✦ Mind Mate Settings")+"  "+statusLine)
	if !compact {
		rows = append(rows, "")
	}
	rows = append(rows,
		field(0, "Your Name", a.setNameInput.View()),
		field(1, "Gemini API Key (or GEMINI_API_KEY env)", a.setKeyInput.View()),
		field(2, "Gemini Chat & Voice Model", a.setChatInput.View()),
		field(3, "Gemini Embedding Model (RAG)", a.setEmbedInput.View()),
	)
	if !compact {
		rows = append(rows,
			"",
			themeHeader,
			themeRow,
			a.styles.Muted.Render(truncate("DB: "+a.cfg.DBPath, innerW)),
			a.styles.Muted.Render(truncate("Cfg: "+a.cfg.ConfigPath, innerW)),
			"",
		)
	} else {
		rows = append(rows, themeHeader, themeRow)
	}
	rows = append(rows, actionRow)

	card := a.styles.PanelFocused.Width(boxW).Padding(0, 2).Render(strings.Join(rows, "\n"))
	return lipgloss.Place(a.width, availHeight, lipgloss.Center, lipgloss.Center, card)
}
