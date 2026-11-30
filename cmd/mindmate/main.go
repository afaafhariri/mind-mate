package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/afaafhariri/mind-mate/internal/config"
	"github.com/afaafhariri/mind-mate/internal/domain"
	"github.com/afaafhariri/mind-mate/internal/rag"
	"github.com/afaafhariri/mind-mate/internal/store"
	"github.com/afaafhariri/mind-mate/internal/tui"
	"github.com/afaafhariri/mind-mate/internal/voice"
	tea "github.com/charmbracelet/bubbletea"
)

var (
	version = "dev"
	commit  = "none"
)

func main() {
	dbFlag := flag.String("db", "", "Custom path to SQLite database file")
	themeFlag := flag.String("theme", "", "Override theme (serene-dawn, midnight-forest, catppuccin, sunset-bloom)")
	noSplash := flag.Bool("no-splash", false, "Skip the animated splash intro")
	splashHold := flag.Bool("splash-hold", false, "Hold on the animated splash screen until a key is pressed (great for screenshots)")
	exportJSON := flag.Bool("export-json", false, "Export all journals to stdout as JSON and exit")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("mindmate %s (%s)\n", version, commit)
		return
	}

	cfg, err := config.Load(*dbFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mindmate: failed to load config: %v\n", err)
		os.Exit(1)
	}
	if *themeFlag != "" {
		cfg.Theme = *themeFlag
	}

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mindmate: failed to open SQLite database: %v\n", err)
		os.Exit(1)
	}
	defer st.Close()

	if *exportJSON {
		if st.IsLocked() {
			fmt.Fprintln(os.Stderr, "mindmate: vault is encrypted — disable encryption in Settings before exporting plaintext JSON")
			os.Exit(1)
		}
		journals, err := st.ListJournals(domain.SortOldest, "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "mindmate: export failed: %v\n", err)
			os.Exit(1)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(journals)
		return
	}

	gemini := rag.NewGeminiClient(cfg.GeminiAPIKey, cfg.ChatModel, cfg.EmbedModel)
	ragSvc := rag.NewService(st, gemini)
	rec := voice.NewRecorder()
	defer rec.Close()
	transcriber := voice.NewGeminiTranscriber(gemini)

	app := tui.NewApp(cfg, st, gemini, ragSvc, rec, transcriber, *noSplash)
	if *splashHold {
		app.SetSplashHold(true)
	}

	p := tea.NewProgram(
		app,
		tea.WithAltScreen(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "mindmate: TUI exited with error: %v\n", err)
		os.Exit(1)
	}
}
