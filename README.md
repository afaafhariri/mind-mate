# Mind Mate

A colorful, animated terminal UI app written in Go for daily journaling and mental wellbeing.

![Mind Mate Splash Screen](docs/splash.png)

## Features

- Colorful TUI with multiple adaptive themes and smooth animations
- Daily journaling with Markdown preview, search, and mindful check-ins
- Press-and-hold voice typing
- Gemini-powered RAG chat over your past journal entries
- Local wellness dashboard with streaks, mood heatmap, and trend charts
- Guided breathing exercises
- Local-first SQLite storage

## Install

Homebrew (macOS and Linux):

```bash
brew install afaafhariri/tap/mindmate
```

Install script (macOS and Linux):

```bash
curl -fsSL https://raw.githubusercontent.com/afaafhariri/mind-mate/master/scripts/install.sh | sh
```

Or build from source (Go 1.24+):

```bash
go build -o mindmate ./cmd/mindmate
./mindmate
```

## Quick Start

Set your Gemini API key (or paste it inside Settings) to enable RAG chat and voice typing:

```bash
export GEMINI_API_KEY="your-gemini-api-key"
mindmate
```

## CLI Flags

```bash
mindmate --theme catppuccin     # Override theme on launch
mindmate --no-splash            # Skip animated startup greeting
mindmate --splash-hold          # Hold on the splash screen until a key is pressed
mindmate --db ./custom.db       # Use a custom SQLite database path
mindmate --export-json          # Export all journals as JSON to stdout
mindmate --version              # Show version
```
