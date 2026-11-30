package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type vaultUnlockedMsg struct {
	err error
}

type vaultToggledMsg struct {
	enabled bool
	err     error
}

func newPassphraseInput(placeholder string) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.EchoMode = textinput.EchoPassword
	ti.EchoCharacter = '•'
	ti.CharLimit = 128
	return ti
}

func (a *App) updateVaultUnlock(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" || key == "ctrl+q" {
		return a, a.quitNow()
	}
	if a.vaultBusy {
		return a, nil
	}
	if key == "enter" {
		pass := a.unlockInput.Value()
		if pass == "" {
			a.vaultErr = "Enter your passphrase to unlock."
			return a, nil
		}
		a.vaultBusy = true
		a.vaultErr = ""
		st := a.store
		return a, func() tea.Msg {
			return vaultUnlockedMsg{err: st.Unlock(pass)}
		}
	}

	var cmd tea.Cmd
	a.unlockInput, cmd = a.unlockInput.Update(msg)
	return a, cmd
}

func (a *App) renderVaultUnlock() string {
	p := a.styles.Palette
	boxW := min(62, max(38, a.width-6))
	innerW := max(30, boxW-6)
	a.unlockInput.Width = max(18, innerW-4)

	title := p.GradientText("🔒 Mind Mate Vault", a.animPhase*0.25)
	sub := a.styles.Muted.Render("Your journals are encrypted with AES-256-GCM.")

	var status string
	if a.vaultBusy {
		status = a.styles.BadgeWarn.Render("⟳ Deriving key & unlocking...")
	} else if a.vaultErr != "" {
		status = a.styles.BadgeErr.Render("⚠ " + a.vaultErr)
	} else {
		status = a.styles.Muted.Render("Press Enter to unlock · Ctrl+Q to quit")
	}

	content := lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		sub,
		"",
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Primary)).Render("Passphrase:"),
		"  "+a.unlockInput.View(),
		"",
		status,
	)

	card := a.styles.PanelFocused.Width(boxW).Padding(1, 3).Render(content)
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, card)
}

// Vault Settings modal (vaultModalMode: 0=closed, 1=enable encryption, 2=disable encryption)
func (a *App) openVaultModal(enable bool) {
	a.vaultErr = ""
	a.vaultPass1.SetValue("")
	a.vaultPass2.SetValue("")
	a.vaultModalFocus = 0
	a.vaultPass1.Focus()
	a.vaultPass2.Blur()
	if enable {
		a.vaultModalMode = 1
	} else {
		a.vaultModalMode = 2
	}
}

func (a *App) closeVaultModal() {
	a.vaultModalMode = 0
	a.vaultErr = ""
	a.vaultPass1.SetValue("")
	a.vaultPass2.SetValue("")
	a.vaultPass1.Blur()
	a.vaultPass2.Blur()
}

func (a *App) updateVaultModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if a.vaultBusy {
		return a, nil
	}

	switch key {
	case "esc":
		a.closeVaultModal()
		return a, nil
	case "tab", "down":
		if a.vaultModalMode == 1 {
			a.vaultModalFocus = (a.vaultModalFocus + 1) % 2
			a.syncVaultModalFocus()
		}
		return a, nil
	case "shift+tab", "backtab", "up":
		if a.vaultModalMode == 1 {
			a.vaultModalFocus = (a.vaultModalFocus + 1) % 2
			a.syncVaultModalFocus()
		}
		return a, nil
	case "enter":
		if a.vaultModalMode == 1 {
			if a.vaultModalFocus == 0 {
				a.vaultModalFocus = 1
				a.syncVaultModalFocus()
				return a, nil
			}
			p1 := a.vaultPass1.Value()
			p2 := a.vaultPass2.Value()
			if len(strings.TrimSpace(p1)) < 4 {
				a.vaultErr = "Passphrase must be at least 4 characters."
				return a, nil
			}
			if p1 != p2 {
				a.vaultErr = "Passphrases do not match."
				return a, nil
			}
			a.vaultBusy = true
			a.vaultErr = ""
			st := a.store
			return a, func() tea.Msg {
				return vaultToggledMsg{enabled: true, err: st.EnableEncryption(p1)}
			}
		}

		// Mode 2: Disable encryption
		pass := a.vaultPass1.Value()
		if pass == "" {
			a.vaultErr = "Enter your current passphrase."
			return a, nil
		}
		a.vaultBusy = true
		a.vaultErr = ""
		st := a.store
		return a, func() tea.Msg {
			return vaultToggledMsg{enabled: false, err: st.DisableEncryption(pass)}
		}
	}

	var cmd tea.Cmd
	if a.vaultModalFocus == 0 {
		a.vaultPass1, cmd = a.vaultPass1.Update(msg)
	} else {
		a.vaultPass2, cmd = a.vaultPass2.Update(msg)
	}
	return a, cmd
}

func (a *App) syncVaultModalFocus() {
	if a.vaultModalFocus == 0 {
		a.vaultPass1.Focus()
		a.vaultPass2.Blur()
	} else {
		a.vaultPass1.Blur()
		a.vaultPass2.Focus()
	}
}

func (a *App) renderVaultModal() string {
	p := a.styles.Palette
	boxW := min(64, max(38, a.width-6))
	innerW := max(30, boxW-6)
	a.vaultPass1.Width = max(18, innerW-4)
	a.vaultPass2.Width = max(18, innerW-4)

	var rows []string
	if a.vaultModalMode == 1 {
		rows = append(rows,
			a.styles.Title.Render("🔒 Enable At-Rest Vault Encryption"),
			a.styles.Muted.Render("Encrypts all journals & RAG chunks with AES-256-GCM (PBKDF2)."),
			a.styles.BadgeWarn.Render("Remember your passphrase — it is never stored on disk."),
			"",
			lipgloss.NewStyle().Bold(a.vaultModalFocus == 0).Foreground(lipgloss.Color(p.Primary)).Render("New Passphrase:"),
			"  "+a.vaultPass1.View(),
			"",
			lipgloss.NewStyle().Bold(a.vaultModalFocus == 1).Foreground(lipgloss.Color(p.Primary)).Render("Confirm Passphrase:"),
			"  "+a.vaultPass2.View(),
		)
	} else {
		rows = append(rows,
			a.styles.Title.Render("🔓 Disable Vault Encryption"),
			a.styles.Muted.Render("Enter your current passphrase to decrypt journals back to plaintext."),
			"",
			lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Primary)).Render("Current Passphrase:"),
			"  "+a.vaultPass1.View(),
		)
	}

	rows = append(rows, "")
	if a.vaultBusy {
		rows = append(rows, a.styles.BadgeWarn.Render("⟳ Processing vault encryption..."))
	} else if a.vaultErr != "" {
		rows = append(rows, a.styles.BadgeErr.Render("⚠ "+a.vaultErr))
	} else {
		rows = append(rows, a.styles.Muted.Render("Enter: confirm · Esc: cancel"))
	}

	card := a.styles.PanelFocused.Width(boxW).Padding(1, 3).Render(strings.Join(rows, "\n"))
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, card)
}
