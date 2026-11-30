package tui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/afaafhariri/mind-mate/internal/config"
	"github.com/afaafhariri/mind-mate/internal/domain"
	"github.com/afaafhariri/mind-mate/internal/rag"
	"github.com/afaafhariri/mind-mate/internal/store"
	"github.com/afaafhariri/mind-mate/internal/tui/components"
	"github.com/afaafhariri/mind-mate/internal/tui/theme"
	"github.com/afaafhariri/mind-mate/internal/voice"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/harmonica"
	"github.com/charmbracelet/lipgloss"
	zone "github.com/lrstanley/bubblezone"
)

// Tab identifies the active top-level screen.
type Tab int

const (
	TabWrite Tab = iota
	TabJournals
	TabDashboard
	TabChat
	TabBreathe
	TabSettings
)

var tabNames = []string{
	"Write",
	"Journals",
	"Dashboard",
	"Ask RAG",
	"Breathe",
	"Settings",
}

// Custom Bubble Tea messages.
type animTickMsg time.Time
type clockTickMsg time.Time

type journalsLoadedMsg struct {
	journals []domain.Journal
	err      error
}

type analyticsLoadedMsg struct {
	summary *domain.AnalyticsSummary
	err     error
}

type journalSavedMsg struct {
	journal *domain.Journal
	isNew   bool
	err     error
}

type journalDeletedMsg struct {
	id  int64
	err error
}

type ragIndexedMsg struct {
	journalID int64
	count     int
	err       error
}

type voiceTranscribedMsg struct {
	text   string
	target Tab
	err    error
}

type ragStreamStartedMsg struct {
	citations []domain.Citation
	stream    <-chan rag.StreamDelta
	err       error
}

type ragStreamChunkMsg struct {
	delta  rag.StreamDelta
	stream <-chan rag.StreamDelta
}

// App is the root Bubble Tea model for Mind Mate.
type App struct {
	cfg         *config.Config
	store       *store.Store
	gemini      *rag.GeminiClient
	ragSvc      *rag.Service
	recorder    *voice.Recorder
	transcriber voice.Transcriber

	styles theme.Styles
	width  int
	height int

	// Splash & global animation state
	showSplash  bool
	splashHold  bool
	splashUntil time.Time
	animPhase   float64
	now         time.Time

	activeTab Tab
	navMode   bool
	toastText string
	toastErr  bool
	toastEnd  time.Time
	showHelp  bool

	// Command Palette state (Ctrl+K)
	showPalette   bool
	paletteInput  textinput.Model
	paletteCursor int

	// Voice Push-to-Talk state
	ptt          voice.PTTState
	transcribing bool
	voiceTarget  Tab
	smoothBars   [voice.WaveBarCount]float64
	barVels      [voice.WaveBarCount]float64
	barSpring    harmonica.Spring

	// Write / Editor state (TabWrite)
	editingID      int64 // 0 = creating new entry
	topicInput     textinput.Model
	bodyInput      textarea.Model
	writeFocus     int // 0=topic, 1=body, 2=mood, 3=anxiety, 4=sleep, 5=emotion, 6=triggers, 7=actions
	writeActionIdx int // 0=save, 1=copy
	draftMood      int
	draftAnxiety   int
	draftSleep     int
	draftEmotion   string
	draftTriggers  map[string]bool
	triggerCursor  int
	savingJournal  bool

	// Journals browser state (TabJournals)
	journals        []domain.Journal
	selectedIdx     int
	sortOrder       domain.SortOrder
	searchInput     textinput.Model
	searching       bool
	readerVP        viewport.Model
	confirmDeleteID int64

	// Dashboard state (TabDashboard)
	analytics       *domain.AnalyticsSummary
	dashboardPeriod int // 7, 14, 30, 90, 365, 0 (all)
	dashVP          viewport.Model

	// Ask RAG Chat state (TabChat)
	chatMessages  []domain.ChatMessage
	chatInput     textinput.Model
	chatVP        viewport.Model
	chatStreaming bool
	lastCitations []domain.Citation
	ragIndexing   bool

	// Breathe view state (TabBreathe)
	breatheMode    int // 0=Box(4-4-4-4), 1=4-7-8, 2=Coherent(5-5)
	breatheRunning bool
	breathePhase   int
	breatheElapsed time.Duration
	breatheCycles  int
	orbRadius      float64
	orbVel         float64
	orbSpring      harmonica.Spring

	// Settings view state (TabSettings)
	settingsFocus   int // 0=name, 1=apiKey, 2=chatModel, 3=embedModel
	setNameInput    textinput.Model
	setKeyInput     textinput.Model
	setChatInput    textinput.Model
	setEmbedInput   textinput.Model
}

// NewApp wires up the complete Bubble Tea application.
func NewApp(cfg *config.Config, st *store.Store, gemini *rag.GeminiClient, ragSvc *rag.Service, rec *voice.Recorder, tr voice.Transcriber, noSplash bool) *App {
	zone.NewGlobal()

	pal := theme.ByID(cfg.Theme)
	styles := theme.NewStyles(pal)

	topic := textinput.New()
	topic.Placeholder = "Give today's reflection a title..."
	topic.CharLimit = 180
	topic.Focus()

	body := textarea.New()
	body.Placeholder = "Write freely — or hold F2 / click & hold the mic button below to speak your thoughts..."
	body.ShowLineNumbers = false
	body.CharLimit = 20000

	search := textinput.New()
	search.Placeholder = "Search journals, emotions, #triggers..."
	search.CharLimit = 100

	chatIn := textinput.New()
	chatIn.Placeholder = "Ask your journals anything (e.g. 'What helped my anxiety last week?')..."
	chatIn.CharLimit = 500

	setName := textinput.New()
	setName.Placeholder = "Your name"
	setName.SetValue(cfg.UserName)

	setKey := textinput.New()
	setKey.Placeholder = "AIza... (paste Gemini API key)"
	setKey.EchoMode = textinput.EchoPassword
	setKey.EchoCharacter = '•'
	setKey.SetValue(cfg.GeminiAPIKey)

	setChat := textinput.New()
	setChat.Placeholder = config.DefaultChatModel
	setChat.SetValue(cfg.ChatModel)

	setEmbed := textinput.New()
	setEmbed.Placeholder = config.DefaultEmbedModel
	setEmbed.SetValue(cfg.EmbedModel)

	app := &App{
		cfg:             cfg,
		store:           st,
		gemini:          gemini,
		ragSvc:          ragSvc,
		recorder:        rec,
		transcriber:     tr,
		styles:          styles,
		width:           108,
		height:          32,
		showSplash:      !noSplash && !cfg.NoSplash,
		splashUntil:     time.Now().Add(950 * time.Millisecond),
		now:             time.Now(),
		activeTab:       TabWrite,
		paletteInput:    newPaletteInput(),
		barSpring:       harmonica.NewSpring(harmonica.FPS(20), 8.0, 0.72),
		topicInput:      topic,
		bodyInput:       body,
		writeFocus:      0,
		draftMood:       7,
		draftAnxiety:    3,
		draftSleep:      7,
		draftEmotion:    "calm",
		draftTriggers:   make(map[string]bool),
		sortOrder:       domain.SortNewest,
		searchInput:     search,
		readerVP:        viewport.New(60, 20),
		dashboardPeriod: 30,
		dashVP:          viewport.New(90, 22),
		chatInput:       chatIn,
		chatVP:          viewport.New(90, 18),
		orbRadius:       0.28,
		orbSpring:       harmonica.NewSpring(harmonica.FPS(20), 3.2, 0.92),
		setNameInput:    setName,
		setKeyInput:     setKey,
		setChatInput:    setChat,
		setEmbedInput:   setEmbed,
	}

	return app
}

// SetSplashHold keeps the animated splash screen visible until a key is pressed.
func (a *App) SetSplashHold(hold bool) {
	a.splashHold = hold
	if hold {
		a.showSplash = true
	}
}

// Init kicks off initial data loading, animations, and background RAG catch-up indexing.
func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{
		textinput.Blink,
		a.loadJournalsCmd(),
		a.loadAnalyticsCmd(),
		a.animTickCmd(),
		a.clockTickCmd(),
	}
	if a.ragSvc != nil && a.ragSvc.IsReady() {
		a.ragIndexing = true
		cmds = append(cmds, a.reindexMissingCmd())
	}
	return tea.Batch(cmds...)
}

func (a *App) animTickCmd() tea.Cmd {
	return tea.Tick(50*time.Millisecond, func(t time.Time) tea.Msg {
		return animTickMsg(t)
	})
}

func (a *App) clockTickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return clockTickMsg(t)
	})
}

func (a *App) needsFastAnim() bool {
	return a.showSplash || a.ptt.Active() || a.transcribing || a.chatStreaming || a.breatheRunning
}

// Update handles all keyboard, mouse, resize, animation, and async service events.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		a.resizeComponents()
		return a, nil

	case clockTickMsg:
		a.now = time.Time(msg)
		if a.toastText != "" && a.now.After(a.toastEnd) {
			a.toastText = ""
		}
		cmds = append(cmds, a.clockTickCmd())
		if a.needsFastAnim() {
			// Ensure fast loop is alive if needed
		}
		return a, tea.Batch(cmds...)

	case animTickMsg:
		now := time.Time(msg)
		a.animPhase += 0.05

		if a.showSplash && !a.splashHold && now.After(a.splashUntil) {
			a.showSplash = false
		}

		// Update waveform spring smoothing while recording.
		if a.recorder != nil && a.recorder.IsRecording() {
			raw := a.recorder.WaveBars()
			for i := 0; i < voice.WaveBarCount; i++ {
				a.smoothBars[i], a.barVels[i] = a.barSpring.Update(a.smoothBars[i], a.barVels[i], raw[i])
			}
			// Check keyboard-hold watchdog auto-release.
			if a.ptt.ShouldAutoRelease(now) {
				if cmd := a.stopVoiceAndTranscribe(); cmd != nil {
					cmds = append(cmds, cmd)
				}
			}
		} else {
			for i := 0; i < voice.WaveBarCount; i++ {
				if a.smoothBars[i] > 0.01 {
					a.smoothBars[i], a.barVels[i] = a.barSpring.Update(a.smoothBars[i], a.barVels[i], 0)
				}
			}
		}

		// Update guided breathing spring animation.
		if a.breatheRunning {
			a.stepBreathing(50 * time.Millisecond)
		}

		if a.needsFastAnim() {
			cmds = append(cmds, a.animTickCmd())
		} else {
			// Slow gentle tick so idle CPU stays tiny.
			cmds = append(cmds, tea.Tick(250*time.Millisecond, func(t time.Time) tea.Msg {
				return animTickMsg(t)
			}))
		}
		return a, tea.Batch(cmds...)

	case journalsLoadedMsg:
		if msg.err != nil {
			a.setToast("Failed to load journals: "+msg.err.Error(), true)
			return a, nil
		}
		a.journals = msg.journals
		if a.selectedIdx >= len(a.journals) {
			a.selectedIdx = max(0, len(a.journals)-1)
		}
		a.refreshReaderContent()
		return a, nil

	case analyticsLoadedMsg:
		if msg.err == nil {
			a.analytics = msg.summary
			a.refreshDashboardViewport()
		}
		return a, nil

	case journalSavedMsg:
		a.savingJournal = false
		if msg.err != nil {
			a.setToast("Save failed: "+msg.err.Error(), true)
			return a, nil
		}
		if msg.isNew {
			a.setToast("Journal saved! Indexing memory for RAG...", false)
			a.resetWriteDraft()
		} else {
			a.setToast("Journal updated! Refreshing RAG index...", false)
			a.editingID = 0
		}
		cmds = append(cmds, a.loadJournalsCmd(), a.loadAnalyticsCmd())
		if a.ragSvc != nil && a.ragSvc.IsReady() && msg.journal != nil {
			a.ragIndexing = true
			cmds = append(cmds, a.indexJournalCmd(msg.journal))
		}
		return a, tea.Batch(cmds...)

	case journalDeletedMsg:
		a.confirmDeleteID = 0
		if msg.err != nil {
			a.setToast("Delete failed: "+msg.err.Error(), true)
			return a, nil
		}
		a.setToast("Journal deleted.", false)
		return a, tea.Batch(a.loadJournalsCmd(), a.loadAnalyticsCmd())

	case ragIndexedMsg:
		a.ragIndexing = false
		if msg.err != nil {
			a.setToast("RAG index notice: "+msg.err.Error(), true)
		} else if msg.count > 0 {
			a.setToast(fmt.Sprintf("Indexed %d journal(s) for RAG!", msg.count), false)
		}
		return a, a.loadAnalyticsCmd()

	case voiceTranscribedMsg:
		a.transcribing = false
		if msg.err != nil {
			a.setToast("Voice: "+msg.err.Error(), true)
			return a, nil
		}
		txt := strings.TrimSpace(msg.text)
		if txt == "" {
			a.setToast("No speech detected — try speaking a bit closer to the mic.", true)
			return a, nil
		}
		a.insertTranscribedText(txt, msg.target)
		a.setToast("Voice text inserted!", false)
		return a, nil

	case ragStreamStartedMsg:
		if msg.err != nil {
			a.chatStreaming = false
			a.chatMessages = append(a.chatMessages, domain.ChatMessage{
				Role:      "assistant",
				Content:   "⚠ " + msg.err.Error(),
				Timestamp: time.Now(),
			})
			a.refreshChatViewport()
			return a, nil
		}
		a.lastCitations = msg.citations
		a.chatMessages = append(a.chatMessages, domain.ChatMessage{
			Role:      "assistant",
			Content:   "",
			Citations: msg.citations,
			Timestamp: time.Now(),
		})
		a.refreshChatViewport()
		return a, readNextStreamChunkCmd(msg.stream)

	case ragStreamChunkMsg:
		if msg.delta.Err != nil {
			a.chatStreaming = false
			if len(a.chatMessages) > 0 {
				a.chatMessages[len(a.chatMessages)-1].Content += "\n\n⚠ " + msg.delta.Err.Error()
			}
			a.refreshChatViewport()
			return a, nil
		}
		if msg.delta.Text != "" && len(a.chatMessages) > 0 {
			a.chatMessages[len(a.chatMessages)-1].Content += msg.delta.Text
			a.refreshChatViewport()
		}
		if msg.delta.Done {
			a.chatStreaming = false
			a.refreshChatViewport()
			return a, nil
		}
		return a, readNextStreamChunkCmd(msg.stream)

	case tea.MouseMsg:
		return a.handleMouse(msg)

	case tea.KeyMsg:
		return a.handleKey(msg)
	}

	return a, tea.Batch(cmds...)
}

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Splash screen handling (allow Ctrl+C quit, 't' to cycle themes in hold mode, any other key continues).
	if a.showSplash {
		if key == "ctrl+c" {
			if a.recorder != nil {
				_ = a.recorder.Close()
			}
			return a, tea.Quit
		}
		if a.splashHold && key == "t" {
			next := theme.Next(a.cfg.Theme)
			a.cfg.Theme = next.ID
			a.styles = theme.NewStyles(next)
			return a, nil
		}
		a.showSplash = false
		return a, nil
	}

	// Global hard quit.
	if key == "ctrl+c" {
		if a.recorder != nil {
			_ = a.recorder.Close()
		}
		return a, tea.Quit
	}

	// Command Palette toggle (Ctrl+K from anywhere).
	if a.showPalette {
		return a.updatePalette(msg)
	}
	if key == "ctrl+k" {
		a.openPalette()
		return a, nil
	}

	// Close help overlay if open.
	if a.showHelp {
		if key == "?" || key == "esc" || key == "q" {
			a.showHelp = false
		}
		return a, nil
	}

	// Universal tab cycling from anywhere (even while typing).
	switch key {
	case "ctrl+left":
		return a, a.switchTab(Tab((int(a.activeTab) - 1 + len(tabNames)) % len(tabNames)))
	case "ctrl+right":
		return a, a.switchTab(Tab((int(a.activeTab) + 1) % len(tabNames)))
	case "alt+1":
		return a, a.switchTab(TabWrite)
	case "alt+2":
		return a, a.switchTab(TabJournals)
	case "alt+3":
		return a, a.switchTab(TabDashboard)
	case "alt+4":
		return a, a.switchTab(TabChat)
	case "alt+5":
		return a, a.switchTab(TabBreathe)
	case "alt+6":
		return a, a.switchTab(TabSettings)
	}

	// Top-bar Navigation Mode (entered via Esc or ↑ from top control).
	if a.navMode {
		switch key {
		case "left", "h", "shift+tab", "backtab":
			prev := Tab((int(a.activeTab) - 1 + len(tabNames)) % len(tabNames))
			cmd := a.switchTab(prev)
			a.enterNavMode()
			return a, cmd
		case "right", "l", "tab":
			next := Tab((int(a.activeTab) + 1) % len(tabNames))
			cmd := a.switchTab(next)
			a.enterNavMode()
			return a, cmd
		case "down", "enter", "i", "esc":
			a.exitNavMode()
			return a, nil
		case "/":
			a.openPalette()
			return a, nil
		case "1":
			return a, a.switchTab(TabWrite)
		case "2":
			return a, a.switchTab(TabJournals)
		case "3":
			return a, a.switchTab(TabDashboard)
		case "4":
			return a, a.switchTab(TabChat)
		case "5":
			return a, a.switchTab(TabBreathe)
		case "6":
			return a, a.switchTab(TabSettings)
		case "?":
			a.showHelp = true
			return a, nil
		case "t":
			next := theme.Next(a.cfg.Theme)
			a.cfg.Theme = next.ID
			a.styles = theme.NewStyles(next)
			_ = a.cfg.Save()
			a.setToast("Theme: "+next.Name, false)
			a.refreshReaderContent()
			a.refreshDashboardViewport()
			a.refreshChatViewport()
			return a, nil
		case "q":
			if a.recorder != nil {
				_ = a.recorder.Close()
			}
			return a, tea.Quit
		}
		return a, nil
	}

	// Voice typing press-and-hold (F2 or Alt+V) & toggle fallback (Ctrl+R) work in Write & Ask RAG!
	if a.activeTab == TabWrite || a.activeTab == TabChat {
		if key == "f2" || key == "alt+v" {
			if a.ptt.OnKeyHoldBeat(time.Now()) {
				return a, a.startVoiceRecording(a.activeTab)
			}
			return a, nil
		}
		if key == "ctrl+r" {
			if a.ptt.Toggle() {
				return a, a.startVoiceRecording(a.activeTab)
			}
			return a, a.stopVoiceAndTranscribe()
		}
	}

	// Global shortcuts when NOT actively typing into a text input.
	if !a.isTypingInput() {
		switch key {
		case "[":
			return a, a.switchTab(Tab((int(a.activeTab) - 1 + len(tabNames)) % len(tabNames)))
		case "]":
			return a, a.switchTab(Tab((int(a.activeTab) + 1) % len(tabNames)))
		case "q":
			if a.recorder != nil {
				_ = a.recorder.Close()
			}
			return a, tea.Quit
		case "?":
			a.showHelp = true
			return a, nil
		case "t":
			next := theme.Next(a.cfg.Theme)
			a.cfg.Theme = next.ID
			a.styles = theme.NewStyles(next)
			_ = a.cfg.Save()
			a.setToast("Theme: "+next.Name, false)
			a.refreshReaderContent()
			a.refreshDashboardViewport()
			a.refreshChatViewport()
			return a, nil
		case "1":
			return a, a.switchTab(TabWrite)
		case "2":
			return a, a.switchTab(TabJournals)
		case "3":
			return a, a.switchTab(TabDashboard)
		case "4":
			return a, a.switchTab(TabChat)
		case "5":
			return a, a.switchTab(TabBreathe)
		case "6":
			return a, a.switchTab(TabSettings)
		}
	}

	// Delegate to active view handler.
	switch a.activeTab {
	case TabWrite:
		return a.updateWrite(msg)
	case TabJournals:
		return a.updateJournals(msg)
	case TabDashboard:
		return a.updateDashboard(msg)
	case TabChat:
		return a.updateChat(msg)
	case TabBreathe:
		return a.updateBreathe(msg)
	case TabSettings:
		return a.updateSettings(msg)
	}
	return a, nil
}

func (a *App) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if a.showSplash {
		if msg.Action == tea.MouseActionPress {
			a.showSplash = false
		}
		return a, nil
	}

	// True Mouse Press-and-Hold for the Voice Typing button!
	if msg.Action == tea.MouseActionRelease && a.ptt.Mode == voice.PTTMouseHold {
		return a, a.stopVoiceAndTranscribe()
	}

	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
		// Check Voice PTT button zones (Write & Chat).
		if a.activeTab == TabWrite && zone.Get("voice_write").InBounds(msg) {
			a.ptt.BeginMouseHold()
			return a, a.startVoiceRecording(TabWrite)
		}
		if a.activeTab == TabChat && zone.Get("voice_chat").InBounds(msg) {
			a.ptt.BeginMouseHold()
			return a, a.startVoiceRecording(TabChat)
		}

		// Check top navigation tabs.
		for i := range tabNames {
			if zone.Get(fmt.Sprintf("tab_%d", i)).InBounds(msg) {
				return a, a.switchTab(Tab(i))
			}
		}

		// Theme pill click.
		if zone.Get("theme_toggle").InBounds(msg) {
			next := theme.Next(a.cfg.Theme)
			a.cfg.Theme = next.ID
			a.styles = theme.NewStyles(next)
			_ = a.cfg.Save()
			a.setToast("Theme: "+next.Name, false)
			a.refreshReaderContent()
			a.refreshDashboardViewport()
			a.refreshChatViewport()
			return a, nil
		}

		// Write tab interactive pills (Emotions, Triggers, Save & Copy buttons).
		if a.activeTab == TabWrite {
			if zone.Get("btn_save").InBounds(msg) {
				return a, a.saveDraftCmd()
			}
			if zone.Get("btn_copy").InBounds(msg) {
				return a, a.copyBodyToClipboard()
			}
			for _, emo := range domain.DefaultEmotions {
				if zone.Get("emo_"+emo).InBounds(msg) {
					a.draftEmotion = emo
					return a, nil
				}
			}
			for _, trig := range domain.DefaultTriggers {
				if zone.Get("trig_"+trig).InBounds(msg) {
					a.draftTriggers[trig] = !a.draftTriggers[trig]
					return a, nil
				}
			}
		}

		// Dashboard period buttons.
		if a.activeTab == TabDashboard {
			for _, days := range []int{7, 14, 30, 90, 365, 0} {
				if zone.Get(fmt.Sprintf("period_%d", days)).InBounds(msg) {
					a.dashboardPeriod = days
					return a, a.loadAnalyticsCmd()
				}
			}
		}

		// Chat citation pills jump straight to that journal entry!
		if a.activeTab == TabChat {
			for _, cit := range a.lastCitations {
				if zone.Get(fmt.Sprintf("cit_%d", cit.Index)).InBounds(msg) {
					a.jumpToJournalByID(cit.JournalID)
					return a, nil
				}
			}
		}

		// Journals list click selection.
		if a.activeTab == TabJournals {
			for i := range a.journals {
				if zone.Get(fmt.Sprintf("journal_%d", i)).InBounds(msg) {
					a.selectedIdx = i
					a.confirmDeleteID = 0
					a.refreshReaderContent()
					return a, nil
				}
			}
		}
	}

	// Mouse wheel scrolling inside viewports.
	var cmd tea.Cmd
	switch a.activeTab {
	case TabJournals:
		a.readerVP, cmd = a.readerVP.Update(msg)
	case TabDashboard:
		a.dashVP, cmd = a.dashVP.Update(msg)
	case TabChat:
		a.chatVP, cmd = a.chatVP.Update(msg)
	}
	return a, cmd
}

func (a *App) isTypingInput() bool {
	switch a.activeTab {
	case TabWrite:
		return a.writeFocus == 0 || a.writeFocus == 1
	case TabJournals:
		return a.searching
	case TabChat:
		return a.chatInput.Focused()
	case TabSettings:
		return a.settingsFocus >= 0 && a.settingsFocus <= 3
	}
	return false
}

func (a *App) enterNavMode() {
	a.navMode = true
	a.topicInput.Blur()
	a.bodyInput.Blur()
	a.searchInput.Blur()
	a.searching = false
	a.chatInput.Blur()
	a.blurSettingsInputs()
}

func (a *App) exitNavMode() {
	a.navMode = false
	switch a.activeTab {
	case TabWrite:
		a.syncWriteFocus()
	case TabChat:
		a.chatInput.Focus()
	case TabSettings:
		if a.settingsFocus < 0 {
			a.settingsFocus = 0
		}
		a.focusSettingsInput(a.settingsFocus)
	}
}

func (a *App) switchTab(t Tab) tea.Cmd {
	a.activeTab = t
	a.navMode = false
	a.confirmDeleteID = 0
	a.searching = false
	a.searchInput.Blur()
	a.topicInput.Blur()
	a.bodyInput.Blur()
	a.chatInput.Blur()
	a.blurSettingsInputs()

	switch t {
	case TabWrite:
		a.syncWriteFocus()
	case TabJournals:
		a.refreshReaderContent()
		return a.loadJournalsCmd()
	case TabDashboard:
		return a.loadAnalyticsCmd()
	case TabChat:
		a.chatInput.Focus()
		a.refreshChatViewport()
	case TabSettings:
		if a.settingsFocus < 0 {
			a.settingsFocus = 0
		}
		a.focusSettingsInput(a.settingsFocus)
	}
	return nil
}

func (a *App) startVoiceRecording(target Tab) tea.Cmd {
	if a.transcribing {
		return nil
	}
	if !a.gemini.HasAPIKey() {
		a.ptt.Reset()
		a.setToast("Add your GEMINI_API_KEY in Settings [6] to enable voice typing.", true)
		return nil
	}
	if a.recorder == nil {
		a.ptt.Reset()
		a.setToast("Microphone recorder unavailable.", true)
		return nil
	}
	a.voiceTarget = target
	if err := a.recorder.Start(); err != nil {
		a.ptt.Reset()
		a.setToast("Mic error: "+err.Error(), true)
		return nil
	}
	return a.animTickCmd()
}

func (a *App) stopVoiceAndTranscribe() tea.Cmd {
	target := a.voiceTarget
	a.ptt.Reset()
	if a.recorder == nil || !a.recorder.IsRecording() {
		return nil
	}

	wavBytes, _, err := a.recorder.Stop()
	if err != nil {
		a.setToast(err.Error(), true)
		return nil
	}
	a.transcribing = true
	tr := a.transcriber
	return tea.Batch(
		a.animTickCmd(),
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			text, terr := tr.Transcribe(ctx, wavBytes)
			return voiceTranscribedMsg{text: text, target: target, err: terr}
		},
	)
}

func (a *App) insertTranscribedText(txt string, target Tab) {
	switch target {
	case TabChat:
		cur := strings.TrimSpace(a.chatInput.Value())
		if cur != "" {
			a.chatInput.SetValue(cur + " " + txt)
		} else {
			a.chatInput.SetValue(txt)
		}
		a.chatInput.CursorEnd()
		a.chatInput.Focus()
	default:
		if a.writeFocus == 0 && strings.TrimSpace(a.topicInput.Value()) == "" && len(txt) < 80 {
			a.topicInput.SetValue(txt)
			a.topicInput.CursorEnd()
		} else {
			cur := a.bodyInput.Value()
			if cur != "" && !strings.HasSuffix(cur, " ") && !strings.HasSuffix(cur, "\n") {
				cur += " "
			}
			a.bodyInput.SetValue(cur + txt)
			a.writeFocus = 1
			a.topicInput.Blur()
			a.bodyInput.Focus()
		}
	}
}

func (a *App) jumpToJournalByID(id int64) {
	a.activeTab = TabJournals
	a.chatInput.Blur()
	for i, j := range a.journals {
		if j.ID == id {
			a.selectedIdx = i
			a.refreshReaderContent()
			return
		}
	}
}

func (a *App) setToast(text string, isErr bool) {
	a.toastText = text
	a.toastErr = isErr
	a.toastEnd = time.Now().Add(4 * time.Second)
}

func (a *App) resizeComponents() {
	bodyH := max(6, a.height-19)
	contentW := max(40, a.width-8)

	a.topicInput.Width = max(30, contentW-12)
	a.bodyInput.SetWidth(max(36, contentW-4))
	a.bodyInput.SetHeight(bodyH)

	leftW := min(38, max(28, a.width/3))
	rightW := max(36, a.width-leftW-9)
	a.readerVP.Width = rightW
	a.readerVP.Height = max(10, a.height-11)
	a.searchInput.Width = leftW - 6

	a.dashVP.Width = max(50, a.width-6)
	a.dashVP.Height = max(10, a.height-9)

	a.chatVP.Width = max(50, a.width-6)
	a.chatVP.Height = max(8, a.height-14)
	a.chatInput.Width = max(30, a.width-18)

	setW := min(60, max(30, a.width-26))
	a.setNameInput.Width = setW
	a.setKeyInput.Width = setW
	a.setChatInput.Width = setW
	a.setEmbedInput.Width = setW

	a.refreshReaderContent()
	a.refreshDashboardViewport()
	a.refreshChatViewport()
}

// View renders the entire TUI wrapped in bubblezone.Scan for mouse interactions.
func (a *App) View() string {
	if a.width < 40 || a.height < 14 {
		return "Mind Mate needs a slightly larger terminal window (min 40×14)."
	}

	if a.showSplash {
		return a.renderSplash()
	}

	if a.showPalette {
		return zone.Scan(a.renderPaletteOverlay())
	}

	if a.showHelp {
		return zone.Scan(a.renderHelpOverlay())
	}

	header := a.renderHeader()
	footer := a.renderFooter()
	bodyHeight := max(8, a.height-lipgloss.Height(header)-lipgloss.Height(footer))

	var body string
	switch a.activeTab {
	case TabWrite:
		body = a.viewWrite(bodyHeight)
	case TabJournals:
		body = a.viewJournals(bodyHeight)
	case TabDashboard:
		body = a.viewDashboard(bodyHeight)
	case TabChat:
		body = a.viewChat(bodyHeight)
	case TabBreathe:
		body = a.viewBreathe(bodyHeight)
	case TabSettings:
		body = a.viewSettings(bodyHeight)
	}

	placedBody := lipgloss.NewStyle().
		Width(a.width).
		Height(bodyHeight).
		MaxWidth(a.width).
		MaxHeight(bodyHeight).
		Render(body)

	screen := lipgloss.JoinVertical(lipgloss.Left, header, placedBody, footer)
	return zone.Scan(screen)
}

func (a *App) renderSplash() string {
	p := a.styles.Palette
	var titleBlock string
	if a.width >= 54 {
		logo := []string{
			"  __  __ _           _   __  __       _       ",
			" |  \\/  (_)_ __   __| | |  \\/  | __ _| |_ ___ ",
			" | |\\/| | | '_ \\ / _` | | |\\/| |/ _` | __/ _ \\",
			" | |  | | | | | | (_| | | |  | | (_| | ||  __/",
			" |_|  |_|_|_| |_|\\__,_| |_|  |_|\\__,_|\\__\\___|",
		}
		var colored []string
		for i, line := range logo {
			colored = append(colored, p.GradientText(line, a.animPhase+float64(i)*0.08))
		}
		titleBlock = strings.Join(colored, "\n")
	} else {
		titleBlock = p.GradientText("✦  M I N D   M A T E  ✦", a.animPhase)
	}

	greeting := fmt.Sprintf("✦ %s, %s ✦", timeGreeting(a.now), a.cfg.UserName)
	sub := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(truncate("Your private terminal sanctuary for daily reflection", max(20, a.width-4)))
	greetStyled := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render(greeting)

	// Animated wave dots
	var dots strings.Builder
	for i := 0; i < 15; i++ {
		v := 0.5 + 0.5*math.Sin(a.animPhase*5+float64(i)*0.5)
		ch := "·"
		if v > 0.7 {
			ch = "●"
		} else if v > 0.4 {
			ch = "◦"
		}
		dots.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(p.GradientColor(float64(i)/14.0))).Render(ch + " "))
	}

	block := lipgloss.JoinVertical(
		lipgloss.Center,
		titleBlock,
		"",
		greetStyled,
		sub,
		"",
		dots.String(),
	)

	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, block)
}

func (a *App) renderHeader() string {
	p := a.styles.Palette
	innerW := max(20, a.width-2) // accounts for Header Padding(0, 1)

	shortTabNames := []string{"Write", "Log", "Stats", "RAG", "Calm", "Cfg"}
	tinyTabNames := []string{"W", "J", "D", "R", "B", "S"}

	var brand string
	var labels []string
	showStreak := false
	showClock := true
	showTheme := true

	switch {
	case innerW >= 106:
		brand = p.GradientText("✦ Mind Mate", a.animPhase*0.25)
		labels = make([]string, len(tabNames))
		for i, name := range tabNames {
			labels[i] = fmt.Sprintf("[%d] %s", i+1, name)
		}
		showStreak = true
	case innerW >= 74:
		brand = p.GradientText("✦ MM", a.animPhase*0.25)
		labels = make([]string, len(shortTabNames))
		for i, name := range shortTabNames {
			labels[i] = fmt.Sprintf("%d:%s", i+1, name)
		}
	default:
		brand = p.GradientText("✦", a.animPhase*0.25)
		labels = make([]string, len(tinyTabNames))
		for i, name := range tinyTabNames {
			labels[i] = fmt.Sprintf("%d:%s", i+1, name)
		}
		showTheme = false
	}

	var tabs []string
	for i, label := range labels {
		var rendered string
		if Tab(i) == a.activeTab {
			st := a.styles.TabActive
			if a.navMode {
				st = st.Background(lipgloss.Color(p.Secondary)).Underline(true)
				label = "▸" + label + "◂"
			}
			rendered = st.Render(label)
		} else if innerW < 74 {
			rendered = lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(label)
		} else {
			rendered = a.styles.TabInactive.Render(label)
		}
		tabs = append(tabs, zone.Mark(fmt.Sprintf("tab_%d", i), rendered))
	}

	var rightParts []string
	if showStreak && a.analytics != nil && a.analytics.CurrentStreak > 0 {
		rightParts = append(rightParts, lipgloss.NewStyle().Foreground(lipgloss.Color(p.Tertiary)).Bold(true).
			Render(fmt.Sprintf("🔥%dd", a.analytics.CurrentStreak)))
	}
	if showClock {
		rightParts = append(rightParts, lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(a.now.Format("15:04")))
	}
	if showTheme {
		rightParts = append(rightParts, zone.Mark("theme_toggle", lipgloss.NewStyle().Foreground(lipgloss.Color(p.Primary)).Render("🎨")))
	}

	tabSep := " "
	if innerW < 88 {
		tabSep = ""
	}
	left := brand + " " + strings.Join(tabs, tabSep)
	right := strings.Join(rightParts, " ")

	gap := innerW - lipgloss.Width(left) - lipgloss.Width(right)
	line := ""
	if gap >= 1 {
		line = left + strings.Repeat(" ", gap) + right
	} else if lipgloss.Width(left) <= innerW {
		line = left
	} else {
		line = lipgloss.NewStyle().MaxWidth(innerW).Render(left)
	}

	headerStyle := a.styles.Header
	if a.navMode {
		headerStyle = headerStyle.BorderForeground(lipgloss.Color(p.Secondary))
	}
	return headerStyle.Width(a.width).MaxWidth(a.width).MaxHeight(2).Render(line)
}

func (a *App) renderFooter() string {
	p := a.styles.Palette
	innerW := max(20, a.width-2) // accounts for Footer Padding(0, 1)

	var hints string
	if a.navMode {
		navBadge := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Bg)).Background(lipgloss.Color(p.Secondary)).Padding(0, 1).Render("NAV")
		hints = navBadge + " ←/→: switch tabs · 1-6: jump · ↓/Enter: enter view · /: commands · t: theme · q: quit"
	} else {
		switch a.activeTab {
		case TabWrite:
			hints = "↑/↓/Tab/Shift+Tab: navigate · ←/→: adjust · Ctrl+K: commands · Esc: nav bar · Alt+S/F5: save"
		case TabJournals:
			hints = "↑/↓: select · /: search · s: sort · n: new · e: edit · c: copy · d: delete · Ctrl+K: commands · Esc: nav"
		case TabDashboard:
			hints = "p: period · ↑/↓: scroll · [/]: switch tab · Ctrl+K: commands · Esc: nav bar · t: theme"
		case TabChat:
			hints = "Enter: ask RAG · ↑/↓: scroll/input · Ctrl+K: commands · Esc: nav bar · Ctrl+R: voice"
		case TabBreathe:
			hints = "Space: start/pause · m: pattern · [/]: switch tab · Ctrl+K: commands · Esc: nav bar"
		case TabSettings:
			hints = "↑/↓/Tab/Shift+Tab: move · ←/→: themes/buttons · Enter: select · Ctrl+K: commands · Esc: nav"
		}
	}

	// Right-side status pills.
	var statusParts []string
	if a.toastText != "" {
		st := a.styles.Toast
		if a.toastErr {
			st = st.Background(lipgloss.Color(p.Danger))
		}
		statusParts = append(statusParts, st.Render(truncate(a.toastText, max(16, innerW/2))))
	} else {
		if a.ragIndexing {
			statusParts = append(statusParts, a.styles.BadgeWarn.Render("⟳ Indexing"))
		} else if a.ragSvc != nil && a.ragSvc.IsReady() {
			chunks := a.store.IndexedChunkCount()
			statusParts = append(statusParts, a.styles.BadgeOK.Render(fmt.Sprintf("● RAG (%d)", chunks)))
		} else {
			statusParts = append(statusParts, a.styles.BadgeWarn.Render("○ API Key [6]"))
		}
	}

	right := strings.Join(statusParts, " ")
	rightW := lipgloss.Width(right)
	maxHintsW := innerW - rightW - 2
	if maxHintsW <= 0 {
		return a.styles.Footer.Width(a.width).MaxWidth(a.width).MaxHeight(1).Render(
			lipgloss.NewStyle().MaxWidth(innerW).Render(right),
		)
	}
	hints = truncate(hints, maxHintsW)
	gap := innerW - lipgloss.Width(hints) - rightW
	if gap < 1 {
		gap = 1
	}

	return a.styles.Footer.Width(a.width).MaxWidth(a.width).MaxHeight(1).Render(hints + strings.Repeat(" ", gap) + right)
}

func (a *App) renderHelpOverlay() string {
	p := a.styles.Palette
	content := strings.Join([]string{
		a.styles.Title.Render("✦ Mind Mate — Keyboard & Voice Guide"),
		"",
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("Navigation (Free Bidirectional)"),
		"  Esc              Enter Nav Mode (←/→ or 1–6 switches tabs, ↓/Enter re-enters)",
		"  Ctrl+K           Open Command Palette from anywhere (fuzzy jump to views & actions)",
		"  Ctrl+← / Ctrl+→  Switch tabs left/right from anywhere (even while typing)",
		"  ↑ / ↓ / Tab / Shift+Tab   Move freely up, down, forward, and backward through fields",
		"  [ / ]            Switch tabs left/right when not typing",
		"  t                Cycle colorful wellbeing themes",
		"  ?                Toggle this help guide",
		"  q / Ctrl+C       Quit Mind Mate cleanly",
		"",
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("Press-and-Hold Voice Typing"),
		"  Click & Hold     Press and hold the [ 🎙 Hold to Speak ] button with mouse",
		"  Hold F2 / Alt+V  Hold key while speaking; release to transcribe & insert",
		"  Ctrl+R           Tap-to-toggle recording fallback",
		"",
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).Render("Journaling & RAG"),
		"  Tab → Save / F5  Save journal entry or settings (or click Save button)",
		"  Ctrl+Y / c       Copy journal body to clipboard (Write / Journals)",
		"  Click [1]..[6]   Jump straight from a RAG citation pill to that journal",
		"",
		a.styles.Muted.Render("Press Esc or ? to close"),
	}, "\n")

	box := a.styles.PanelFocused.Width(min(78, a.width-6)).Padding(1, 3).Render(content)
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, box)
}

// Async commands.
func (a *App) loadJournalsCmd() tea.Cmd {
	sortBy := a.sortOrder
	query := a.searchInput.Value()
	st := a.store
	return func() tea.Msg {
		list, err := st.ListJournals(sortBy, query)
		return journalsLoadedMsg{journals: list, err: err}
	}
}

func (a *App) loadAnalyticsCmd() tea.Cmd {
	period := a.dashboardPeriod
	st := a.store
	return func() tea.Msg {
		sum, err := st.ComputeAnalytics(period)
		return analyticsLoadedMsg{summary: sum, err: err}
	}
}

func (a *App) indexJournalCmd(j *domain.Journal) tea.Cmd {
	svc := a.ragSvc
	copied := *j
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		err := svc.IndexJournal(ctx, &copied)
		return ragIndexedMsg{journalID: copied.ID, count: 1, err: err}
	}
}

func (a *App) reindexMissingCmd() tea.Cmd {
	svc := a.ragSvc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		n, err := svc.ReindexMissing(ctx)
		return ragIndexedMsg{count: n, err: err}
	}
}

func readNextStreamChunkCmd(ch <-chan rag.StreamDelta) tea.Cmd {
	return func() tea.Msg {
		delta, ok := <-ch
		if !ok {
			return ragStreamChunkMsg{delta: rag.StreamDelta{Done: true}, stream: ch}
		}
		return ragStreamChunkMsg{delta: delta, stream: ch}
	}
}

func timeGreeting(t time.Time) string {
	h := t.Hour()
	switch {
	case h < 12:
		return "Good morning"
	case h < 17:
		return "Good afternoon"
	default:
		return "Good evening"
	}
}

// unused import guard helper for components package usage across views
var _ = components.RenderGauge
