package tui

import (
	"strings"
	"testing"

	"github.com/afaafhariri/mind-mate/internal/config"
	"github.com/afaafhariri/mind-mate/internal/rag"
	"github.com/afaafhariri/mind-mate/internal/store"
	"github.com/afaafhariri/mind-mate/internal/voice"
	tea "github.com/charmbracelet/bubbletea"
)

func TestAppAllTabsRenderCleanly(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	defer st.Close()

	cfg := config.DefaultConfig()
	cfg.DBPath = ":memory:"
	gemini := rag.NewGeminiClient("", cfg.ChatModel, cfg.EmbedModel)
	ragSvc := rag.NewService(st, gemini)
	tr := voice.NewGeminiTranscriber(gemini)

	app := NewApp(cfg, st, gemini, ragSvc, nil, tr, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})

	tabs := []Tab{TabWrite, TabJournals, TabDashboard, TabChat, TabBreathe, TabSettings}
	for _, tab := range tabs {
		app.switchTab(tab)
		view := app.View()
		if strings.TrimSpace(view) == "" {
			t.Fatalf("tab %d rendered empty view", tab)
		}
		if !strings.Contains(view, "Mind Mate") {
			t.Fatalf("tab %d missing brand header", tab)
		}
	}
}
