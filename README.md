# Mind Mate

A colorful, animated **Terminal UI (TUI)** application written completely in **Go** for daily journaling and mental wellbeing — featuring **local-first SQLite storage**, **press-and-hold voice typing**, **interactive breathing animations**, **deterministic wellness analytics**, and **Gemini-powered RAG** over your personal journal history.

---

## Features

- **Colorful Animated TUI** — Built with Bubble Tea, Lip Gloss, Harmonica spring physics, and Glamour Markdown rendering with 4 adaptive TrueColor palettes (*Serene Dawn*, *Midnight Forest*, *Catppuccin Mocha*, *Sunset Bloom*).
- **Press-and-Hold Voice Typing** — Hold **`F2` / `Alt+V`** or **click & hold the `[ 🎙 Hold to Speak ]` pill** (with `Ctrl+R` toggle fallback) to dictate directly into your journal entry or RAG chat with a live animated audio equalizer waveform.
- **RAG-Only AI (Gemini API)** — Hybrid **in-memory cosine vector search + SQLite FTS5 BM25 (Reciprocal Rank Fusion)** powered by `gemini-embedding-001` and streaming `gemini-2.5-flash` answers with clickable source citations `[1]` that jump straight to the referenced journal entry. All non-RAG AI bloat (writing assistant, AI metric extraction, AI summaries) is removed.
- **Mindful Daily Check-In & Deterministic Dashboard** — Log Mood, Anxiety, Sleep (1–10), Primary Emotion, and Trigger tags in seconds. View your **14-week mood rhythm heatmap**, **streak counters**, **trend charts**, and **rule-based wellbeing insights** 100% locally and offline.
- **Guided Breathing Companion** — Spring-animated concentric breathing orb supporting **Box Breathing (4-4-4-4)**, **4-7-8 Deep Calm**, and **Coherent (5-5)**.
- **Zero-Config Local SQLite Storage** — Auto-creates `~/.local/share/mindmate/mindmate.db` (`0600` permissions) on first launch. No PostgreSQL, no Docker, no Ollama, no email OTP required.

---

## Quick Start

### 1. Run from source (Go 1.24+)

```bash
go build -o mindmate ./cmd/mindmate
./mindmate
```

### 2. Enable RAG & Voice Typing (Gemini API Key)

Export your Gemini API key once (or paste it inside the app in **`[6] Settings`**):

```bash
export GEMINI_API_KEY="your-gemini-api-key"
./mindmate
```

Everything else — journaling, check-ins, search, dashboard analytics, and breathing exercises — works immediately even without an API key.

---

## Keyboard & Mouse Controls

| Action | Shortcut |
| :--- | :--- |
| Switch tabs anywhere (even while typing) | `Alt+1` .. `Alt+6` or click tab |
| Switch tabs when input is blurred | `1` .. `6` |
| Blur text input | `Esc` |
| **Voice Typing (Press & Hold)** | **Click & hold `[ 🎙 Hold to Speak ]`** or **Hold `F2` / `Alt+V`** |
| Voice Typing (Toggle fallback) | `Ctrl+R` |
| Save journal entry / settings | `Ctrl+S` |
| Cycle themes | `t` (when not typing) or click `🎨` |
| Help overlay | `?` |
| Quit | `q` or `Ctrl+C` |

---

## CLI Flags

```bash
mindmate --theme catppuccin     # Override theme on launch
mindmate --no-splash            # Skip animated startup greeting
mindmate --db ./custom.db       # Use a custom SQLite database path
mindmate --export-json          # Export all journals as JSON to stdout
mindmate --version              # Show version
```

---

## Shipping & Releases

Mind Mate ships prebuilt native binaries via **GoReleaser** (`.goreleaser.yaml`):

- **macOS / Linux:** Homebrew Tap (`brew install afaafhariri/tap/mindmate`)
- **Windows:** Scoop (`scoop install mindmate`)
- **Direct binaries:** GitHub Releases (`tar.gz` / `zip` + `checksums.txt`)
- **Go developers:** `go install github.com/afaafhariri/mind-mate/cmd/mindmate@latest`
