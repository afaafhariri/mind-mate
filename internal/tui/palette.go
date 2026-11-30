package tui

import (
	"strings"

	"github.com/afaafhariri/mind-mate/internal/tui/theme"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type paletteAction struct {
	id       string
	title    string
	subtitle string
	keywords string
}

var allPaletteActions = []paletteAction{
	{id: "tab_write", title: "Write — Daily Journal", subtitle: "Tab 1", keywords: "write today entry compose new"},
	{id: "tab_journals", title: "Journals — Browse & Search", subtitle: "Tab 2", keywords: "journals list read history log"},
	{id: "tab_dashboard", title: "Dashboard — Wellness Stats", subtitle: "Tab 3", keywords: "dashboard stats mood heatmap streak charts"},
	{id: "tab_chat", title: "Ask RAG — Chat With Journals", subtitle: "Tab 4", keywords: "rag chat ask ai search memories"},
	{id: "tab_breathe", title: "Breathe — Guided Breathing", subtitle: "Tab 5", keywords: "breathe calm box 478 relax"},
	{id: "tab_settings", title: "Settings — Profile & API Key", subtitle: "Tab 6", keywords: "settings config api key gemini model"},
	{id: "act_new", title: "New Blank Journal Entry", subtitle: "Action", keywords: "new create fresh blank draft"},
	{id: "act_save", title: "Save Current Draft", subtitle: "Action", keywords: "save store write draft"},
	{id: "act_copy", title: "Copy Journal Body to Clipboard", subtitle: "Action", keywords: "copy clipboard yank body"},
	{id: "act_theme", title: "Cycle Color Theme", subtitle: "Action", keywords: "theme color palette dark"},
	{id: "act_reindex", title: "Re-index Journals for RAG", subtitle: "Action", keywords: "reindex embed rag sync"},
	{id: "act_help", title: "Show Keyboard Shortcuts", subtitle: "Help", keywords: "help keys shortcuts guide"},
	{id: "act_quit", title: "Quit Mind Mate", subtitle: "Ctrl+Q", keywords: "quit exit close leave bye"},
}

func newPaletteInput() textinput.Model {
	ti := textinput.New()
	ti.Placeholder = "Jump to a view or run an action..."
	ti.CharLimit = 80
	return ti
}

func (a *App) openPalette() {
	a.showPalette = true
	a.paletteCursor = 0
	a.paletteInput.SetValue("")
	a.paletteInput.Focus()
	a.navMode = false
}

func (a *App) closePalette() {
	a.showPalette = false
	a.paletteInput.Blur()
}

func (a *App) filteredPaletteActions() []paletteAction {
	q := strings.ToLower(strings.TrimSpace(a.paletteInput.Value()))
	if q == "" {
		return allPaletteActions
	}
	var out []paletteAction
	for _, act := range allPaletteActions {
		hay := strings.ToLower(act.title + " " + act.subtitle + " " + act.keywords)
		if strings.Contains(hay, q) {
			out = append(out, act)
		}
	}
	return out
}

func (a *App) updatePalette(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	items := a.filteredPaletteActions()

	switch key {
	case "esc", "ctrl+k":
		a.closePalette()
		return a, nil
	case "up", "ctrl+p", "shift+tab", "backtab":
		if len(items) > 0 {
			a.paletteCursor = (a.paletteCursor - 1 + len(items)) % len(items)
		}
		return a, nil
	case "down", "ctrl+n", "tab":
		if len(items) > 0 {
			a.paletteCursor = (a.paletteCursor + 1) % len(items)
		}
		return a, nil
	case "enter":
		if len(items) == 0 {
			a.closePalette()
			return a, nil
		}
		if a.paletteCursor >= len(items) {
			a.paletteCursor = 0
		}
		chosen := items[a.paletteCursor]
		a.closePalette()
		return a, a.executePaletteAction(chosen.id)
	}

	var cmd tea.Cmd
	a.paletteInput, cmd = a.paletteInput.Update(msg)
	// Clamp cursor after filtering.
	items = a.filteredPaletteActions()
	if a.paletteCursor >= len(items) {
		a.paletteCursor = max(0, len(items)-1)
	}
	return a, cmd
}

func (a *App) executePaletteAction(id string) tea.Cmd {
	switch id {
	case "tab_write":
		return a.switchTab(TabWrite)
	case "tab_journals":
		return a.switchTab(TabJournals)
	case "tab_dashboard":
		return a.switchTab(TabDashboard)
	case "tab_chat":
		return a.switchTab(TabChat)
	case "tab_breathe":
		return a.switchTab(TabBreathe)
	case "tab_settings":
		return a.switchTab(TabSettings)
	case "act_new":
		a.resetWriteDraft()
		return a.switchTab(TabWrite)
	case "act_save":
		if a.activeTab == TabSettings {
			return a.saveSettings()
		}
		return a.saveDraftCmd()
	case "act_copy":
		return a.copyBodyToClipboard()
	case "act_theme":
		next := theme.Next(a.cfg.Theme)
		a.cfg.Theme = next.ID
		a.styles = theme.NewStyles(next)
		_ = a.cfg.Save()
		a.setToast("Theme: "+next.Name, false)
		a.refreshReaderContent()
		a.refreshDashboardViewport()
		a.refreshChatViewport()
		return nil
	case "act_reindex":
		return a.triggerReindex()
	case "act_help":
		a.showHelp = true
		return nil
	case "act_quit":
		return a.requestQuit()
	}
	return nil
}

func (a *App) renderPaletteOverlay() string {
	p := a.styles.Palette
	boxW := min(68, max(38, a.width-6))
	innerW := max(30, boxW-6)
	a.paletteInput.Width = max(18, innerW-4)

	items := a.filteredPaletteActions()
	maxRows := min(10, max(4, a.height-10))

	startIdx := 0
	if a.paletteCursor >= maxRows {
		startIdx = a.paletteCursor - maxRows + 1
	}
	endIdx := min(len(items), startIdx+maxRows)

	var rows []string
	if len(items) == 0 {
		rows = append(rows, a.styles.Muted.Render("  No matching commands"))
	} else {
		for i := startIdx; i < endIdx; i++ {
			act := items[i]
			sub := a.styles.Muted.Render(act.subtitle)
			titleMax := max(14, innerW-lipgloss.Width(act.subtitle)-5)
			title := truncate(act.title, titleMax)
			gap := max(1, innerW-lipgloss.Width(title)-lipgloss.Width(act.subtitle)-4)

			if i == a.paletteCursor {
				line := "▸ " + title + strings.Repeat(" ", gap) + act.subtitle
				rows = append(rows, lipgloss.NewStyle().
					Bold(true).
					Foreground(lipgloss.Color(p.Bg)).
					Background(lipgloss.Color(p.Primary)).
					Width(innerW).
					Render(line))
			} else {
				line := "  " + lipgloss.NewStyle().Foreground(lipgloss.Color(p.Text)).Render(title) +
					strings.Repeat(" ", gap) + sub
				rows = append(rows, line)
			}
		}
	}

	header := a.styles.Title.Render("⌘ Command Palette") + "  " + a.styles.Muted.Render("↑/↓ move · Enter select · Esc close")
	searchLine := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("❯ ") + a.paletteInput.View()
	divider := a.styles.Muted.Render(strings.Repeat("─", innerW))

	content := lipgloss.JoinVertical(
		lipgloss.Left,
		truncate(header, innerW),
		"",
		searchLine,
		divider,
		strings.Join(rows, "\n"),
	)

	box := a.styles.PanelFocused.Width(boxW).Padding(1, 2).Render(content)
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, box)
}
