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
