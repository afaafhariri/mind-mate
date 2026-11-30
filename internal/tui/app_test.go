package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/afaafhariri/mind-mate/internal/config"
	"github.com/afaafhariri/mind-mate/internal/domain"
	"github.com/afaafhariri/mind-mate/internal/rag"
	"github.com/afaafhariri/mind-mate/internal/store"
	"github.com/afaafhariri/mind-mate/internal/voice"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestAppAllTabsRenderResponsivelyAcrossSizes(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	defer st.Close()

	// Seed sample entries so Journals and Dashboard exercise full charts, cards, and heatmap.
	now := time.Now().UTC()
	for i := 0; i < 4; i++ {
		_ = st.CreateJournal(&domain.Journal{
			Topic:          "Daily Reflection",
			Body:           "Took a calm walk outside and wrote down my thoughts.",
			MoodScore:      6 + (i % 4),
			AnxietyLevel:   3,
			SleepQuality:   7,
			PrimaryEmotion: "calm",
			Triggers:       []string{"nature", "work"},
			CreatedAt:      now.AddDate(0, 0, -i),
		})
	}

	cfg := config.DefaultConfig()
	cfg.DBPath = ":memory:"
	gemini := rag.NewGeminiClient("", cfg.ChatModel, cfg.EmbedModel)
	ragSvc := rag.NewService(st, gemini)
	tr := voice.NewGeminiTranscriber(gemini)

	app := NewApp(cfg, st, gemini, ragSvc, nil, tr, true)
	// Load seeded data synchronously into model.
	journals, _ := st.ListJournals(domain.SortNewest, "")
	app.journals = journals
	summary, _ := st.ComputeAnalytics(30)
	app.analytics = summary

	sizes := []struct {
		name   string
		width  int
		height int
	}{
		{"compact_64x20", 64, 20},
		{"standard_80x24", 80, 24},
		{"medium_100x30", 100, 30},
		{"wide_140x42", 140, 42},
	}

	tabs := []Tab{TabWrite, TabJournals, TabDashboard, TabChat, TabBreathe, TabSettings}

	for _, sz := range sizes {
		app.Update(tea.WindowSizeMsg{Width: sz.width, Height: sz.height})
		for _, tab := range tabs {
			app.switchTab(tab)
			view := app.View()
			if strings.TrimSpace(view) == "" {
				t.Fatalf("[%s] tab %d rendered empty view", sz.name, tab)
			}

			lines := strings.Split(view, "\n")
			if len(lines) > sz.height {
				t.Errorf("[%s] tab %s vertical overflow: got %d lines, max %d", sz.name, tabNames[tab], len(lines), sz.height)
			}
			for lnIdx, line := range lines {
				if w := lipgloss.Width(line); w > sz.width {
					t.Errorf("[%s] tab %s line %d horizontal overflow: got width %d, max %d", sz.name, tabNames[tab], lnIdx, w, sz.width)
					break
				}
			}
		}
	}
}

func newTestApp(t *testing.T) (*App, func()) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	cfg := config.DefaultConfig()
	cfg.DBPath = ":memory:"
	gemini := rag.NewGeminiClient("", cfg.ChatModel, cfg.EmbedModel)
	ragSvc := rag.NewService(st, gemini)
	tr := voice.NewGeminiTranscriber(gemini)
	app := NewApp(cfg, st, gemini, ragSvc, nil, tr, true)
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return app, func() { _ = st.Close() }
}

func TestFreeBidirectionalWriteNavigation(t *testing.T) {
	app, cleanup := newTestApp(t)
	defer cleanup()

	// Start at Title (0), move down freely through Body(1) -> Mood(2) -> ... -> Actions(7)
	if app.writeFocus != 0 {
		t.Fatalf("expected initial writeFocus=0, got %d", app.writeFocus)
	}
	for expected := 1; expected <= 7; expected++ {
		app.Update(tea.KeyMsg{Type: tea.KeyDown})
		if app.writeFocus != expected {
			t.Fatalf("down step: expected writeFocus=%d, got %d", expected, app.writeFocus)
		}
	}

	// Left/Right on Actions cycles Voice(0) -> Save(1) -> Copy(2) -> Voice(0)
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.writeActionIdx != 1 {
		t.Fatalf("expected writeActionIdx=1 (Save) after Right, got %d", app.writeActionIdx)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.writeActionIdx != 2 {
		t.Fatalf("expected writeActionIdx=2 (Copy) after second Right, got %d", app.writeActionIdx)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyLeft})
	if app.writeActionIdx != 1 {
		t.Fatalf("expected writeActionIdx=1 after Left, got %d", app.writeActionIdx)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyLeft})
	if app.writeActionIdx != 0 {
		t.Fatalf("expected writeActionIdx=0 (Voice) after second Left, got %d", app.writeActionIdx)
	}

	// Move freely back UP all the way to Title(0)
	for expected := 6; expected >= 0; expected-- {
		app.Update(tea.KeyMsg{Type: tea.KeyUp})
		if app.writeFocus != expected {
			t.Fatalf("up step: expected writeFocus=%d, got %d", expected, app.writeFocus)
		}
	}

	// One more Up from Title enters top-bar Nav Mode
	app.Update(tea.KeyMsg{Type: tea.KeyUp})
	if !app.navMode {
		t.Fatalf("expected Up from Title to enter Nav Mode")
	}

	// Down exits Nav Mode back to Write
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	if app.navMode {
		t.Fatalf("expected Down to exit Nav Mode")
	}

	// Shift+Tab moves backward wrapping from 0 -> 7
	app.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if app.writeFocus != 7 {
		t.Fatalf("expected Shift+Tab from 0 to wrap to 7, got %d", app.writeFocus)
	}
}

func TestNavModeAndCommandPalette(t *testing.T) {
	app, cleanup := newTestApp(t)
	defer cleanup()

	// Esc enters Nav Mode and Right/Left glides across tabs freely
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !app.navMode {
		t.Fatalf("expected Esc to enter Nav Mode")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.activeTab != TabJournals || !app.navMode {
		t.Fatalf("expected Right in Nav Mode to switch to Journals and stay in Nav Mode, got tab=%d nav=%v", app.activeTab, app.navMode)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyLeft})
	if app.activeTab != TabWrite {
		t.Fatalf("expected Left in Nav Mode to return to Write, got tab=%d", app.activeTab)
	}

	// Ctrl+K opens Command Palette, filter "breathe", Enter switches directly to TabBreathe
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	if !app.showPalette {
		t.Fatalf("expected Ctrl+K to open Command Palette")
	}
	for _, r := range "breathe" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.showPalette {
		t.Fatalf("expected Enter to close Command Palette")
	}
	if app.activeTab != TabBreathe {
		t.Fatalf("expected Command Palette to switch to TabBreathe, got %d", app.activeTab)
	}
}

func TestKeyboardFirstVoiceAndChatSources(t *testing.T) {
	app, cleanup := newTestApp(t)
	defer cleanup()

	// Ctrl+T attempts voice recording (prompts for API key when unset, rather than ignoring or colliding with F2)
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if !strings.Contains(app.toastText, "GEMINI_API_KEY") {
		t.Fatalf("expected Ctrl+T without API key to prompt for GEMINI_API_KEY, got toast %q", app.toastText)
	}

	// Ask RAG keyboard focus cycles Input(0) -> Voice(1) -> Sources(2) -> History(3)
	app.switchTab(TabChat)
	app.lastCitations = []domain.Citation{
		{Index: 1, JournalID: 42, Topic: "Morning Walk", Date: "2026-11-30"},
	}
	app.Update(tea.KeyMsg{Type: tea.KeyTab})
	if app.chatFocus != 1 {
		t.Fatalf("expected Tab from Chat Input to focus Voice(1), got %d", app.chatFocus)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyTab})
	if app.chatFocus != 2 {
		t.Fatalf("expected Tab from Voice to focus Sources(2), got %d", app.chatFocus)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if app.chatFocus != 1 {
		t.Fatalf("expected Shift+Tab from Sources to return to Voice(1), got %d", app.chatFocus)
	}
}

func TestUniversalQuitAndUnsavedDraftGuard(t *testing.T) {
	app, cleanup := newTestApp(t)
	defer cleanup()

	// 1. Clean state (no draft): Ctrl+Q quits immediately even while focused in Title input
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	if cmd == nil {
		t.Fatalf("expected Ctrl+Q with empty draft to return tea.Quit cmd")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg on clean Ctrl+Q")
	}

	// 2. Footer always advertises Ctrl+Q: quit on every tab
	for _, tab := range []Tab{TabWrite, TabJournals, TabDashboard, TabChat, TabBreathe, TabSettings} {
		app.switchTab(tab)
		if !strings.Contains(app.View(), "Ctrl+Q: quit") {
			t.Fatalf("tab %s footer missing 'Ctrl+Q: quit'", tabNames[tab])
		}
	}

	// 3. Unsaved draft guard: first Ctrl+Q warns, second Ctrl+Q quits cleanly
	app.switchTab(TabWrite)
	app.bodyInput.SetValue("Half-written journal entry")
	_, cmd1 := app.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	if cmd1 != nil {
		t.Fatalf("expected first Ctrl+Q with unsaved draft to warn instead of quitting immediately")
	}
	if !strings.Contains(app.toastText, "Unsaved draft") {
		t.Fatalf("expected unsaved draft warning toast, got %q", app.toastText)
	}

	_, cmd2 := app.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	if cmd2 == nil {
		t.Fatalf("expected second Ctrl+Q to quit")
	}
	if _, ok := cmd2().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg on second Ctrl+Q")
	}

	// 4. Command Palette "quit" triggers quit cleanly when draft is cleared
	app.resetWriteDraft()
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	for _, r := range "quit" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	_, cmdPal := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmdPal == nil {
		t.Fatalf("expected Command Palette 'Quit Mind Mate' to return quit cmd")
	}
	if _, ok := cmdPal().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg from Command Palette quit action")
	}
}

func TestVaultUnlockFlowInTUI(t *testing.T) {
	dbPath := t.TempDir() + "/locked.db"
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := st.EnableEncryption("vault-pass-42"); err != nil {
		t.Fatalf("enable encryption: %v", err)
	}
	_ = st.Close()

	// Reopen locked store and verify TUI renders unlock screen
	lockedStore, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen locked db: %v", err)
	}
	defer lockedStore.Close()

	cfg := config.DefaultConfig()
	cfg.DBPath = dbPath
	gemini := rag.NewGeminiClient("", cfg.ChatModel, cfg.EmbedModel)
	ragSvc := rag.NewService(lockedStore, gemini)
	tr := voice.NewGeminiTranscriber(gemini)

	app := NewApp(cfg, lockedStore, gemini, ragSvc, nil, tr, true)
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if !app.vaultLocked {
		t.Fatalf("expected TUI to launch locked when vault is encrypted")
	}
	if !strings.Contains(app.View(), "Mind Mate Vault") {
		t.Fatalf("expected Vault Unlock screen to render")
	}

	// Type passphrase and press Enter -> run returned unlock cmd -> feed vaultUnlockedMsg back
	for _, r := range "vault-pass-42" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	_, unlockCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if unlockCmd == nil {
		t.Fatalf("expected unlock cmd on Enter")
	}
	app.Update(unlockCmd())
	if app.vaultLocked {
		t.Fatalf("expected vault to be unlocked after valid passphrase")
	}
}
