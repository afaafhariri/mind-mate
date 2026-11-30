package components

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/afaafhariri/mind-mate/internal/domain"
	"github.com/afaafhariri/mind-mate/internal/tui/theme"
	"github.com/afaafhariri/mind-mate/internal/voice"
	"github.com/charmbracelet/lipgloss"
)

var waveGlyphs = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// WrapPills lays out styled pills across multiple lines without splitting inside a pill.
func WrapPills(prefix string, pills []string, maxWidth int) string {
	if maxWidth < 20 {
		maxWidth = 20
	}
	prefixW := lipgloss.Width(prefix)
	indent := strings.Repeat(" ", min(prefixW, 12))

	var lines []string
	cur := prefix
	curW := prefixW
	hasItemOnLine := false

	for _, pill := range pills {
		pw := lipgloss.Width(pill)
		sep := ""
		sepW := 0
		if hasItemOnLine {
			sep = " "
			sepW = 1
		}

		if hasItemOnLine && curW+sepW+pw > maxWidth {
			lines = append(lines, cur)
			cur = indent + pill
			curW = lipgloss.Width(indent) + pw
			hasItemOnLine = true
		} else {
			cur += sep + pill
			curW += sepW + pw
			hasItemOnLine = true
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return strings.Join(lines, "\n")
}

// RenderGauge draws a colorful 10-step dot gauge (e.g. ●●●●●●●●○○ 8/10).
func RenderGauge(label string, val int, col lipgloss.Color, muted lipgloss.Color) string {
	filled := val
	if filled < 0 {
		filled = 0
	}
	if filled > 10 {
		filled = 10
	}
	on := lipgloss.NewStyle().Foreground(col).Render(strings.Repeat("●", filled))
	off := lipgloss.NewStyle().Foreground(muted).Render(strings.Repeat("○", 10-filled))
	valStr := "--"
	if val > 0 {
		valStr = fmt.Sprintf("%2d/10", val)
	}
	lbl := lipgloss.NewStyle().Bold(true).Foreground(col).Render(label)
	return fmt.Sprintf("%s %s%s %s", lbl, on, off, lipgloss.NewStyle().Foreground(col).Bold(true).Render(valStr))
}

// RenderWaveform renders an animated multi-color audio equalizer bar sized to barCount.
func RenderWaveform(bars [voice.WaveBarCount]float64, p theme.Palette, phase float64, barCount int) string {
	if barCount <= 0 || barCount > voice.WaveBarCount {
		barCount = voice.WaveBarCount
	}
	start := voice.WaveBarCount - barCount
	var sb strings.Builder
	for i := 0; i < barCount; i++ {
		lvl := bars[start+i]
		v := math.Max(lvl, 0.08+0.05*math.Sin(phase*6+float64(i)*0.45))
		idx := int(math.Round(v * float64(len(waveGlyphs)-1)))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(waveGlyphs) {
			idx = len(waveGlyphs) - 1
		}
		t := float64(i) / float64(max(1, barCount-1))
		col := p.GradientColor(t)
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Render(string(waveGlyphs[idx])))
	}
	return sb.String()
}

// RenderVoiceBar draws the keyboard-first voice control pill responsively within maxWidth.
func RenderVoiceBar(
	focused bool,
	recording bool,
	transcribing bool,
	elapsed time.Duration,
	bars [voice.WaveBarCount]float64,
	phase float64,
	styles theme.Styles,
	maxWidth int,
) string {
	p := styles.Palette
	compact := maxWidth > 0 && maxWidth < 60

	if transcribing {
		dots := strings.Repeat("·", (int(phase*8)%3)+1)
		txt := fmt.Sprintf("✨ Transcribing%s", dots)
		return styles.VoiceBusy.Render(txt)
	}

	if recording {
		dot := "●"
		if int(phase*6)%2 == 0 {
			dot = "◉"
		}
		recDot := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Danger)).Bold(true).Render(dot)
		barCount := voice.WaveBarCount
		if compact {
			barCount = 12
		}
		wave := RenderWaveform(bars, p, phase, barCount)
		timer := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Tertiary)).Bold(true).
			Render(fmt.Sprintf("%02d:%02d", int(elapsed.Minutes()), int(elapsed.Seconds())%60))
		content := fmt.Sprintf("%s REC %s  %s", recDot, timer, wave)
		if !compact {
			hint := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render("release to insert")
			content += "  " + hint
		}
		return styles.VoiceActive.Render(content)
	}

	mic := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Secondary)).Bold(true).Render("🎙")
	prefix := ""
	st := styles.VoiceIdle
	if focused {
		prefix = "▸ "
		st = st.Border(lipgloss.ThickBorder()).BorderForeground(lipgloss.Color(p.Primary))
	}
	hint := "[Hold Ctrl+T · Hold Space · Ctrl+R]"
	if compact {
		hint = "[Hold Ctrl+T]"
	}
	label := fmt.Sprintf("%s%s Hold to Speak %s",
		prefix,
		mic,
		lipgloss.NewStyle().Foreground(lipgloss.Color(p.Muted)).Render(hint),
	)
	return st.Render(label)
}

// RenderTrendChart draws a crisp, colorful terminal chart for a 0..10 metric series.
func RenderTrendChart(title string, points []domain.TrendPoint, extract func(domain.TrendPoint) float64, lineColor string, width, height int, p theme.Palette) string {
	if width < 22 {
		width = 22
	}
	if height < 5 {
		height = 5
	}

	header := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(lineColor)).Render("◈ " + title)
	if len(points) == 0 {
		empty := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Muted)).Render("  No check-in data in this period yet.")
		return header + "\n" + empty
	}

	plotW := width - 6
	if plotW < 10 {
		plotW = 10
	}

	// Sample or stretch points across plotW columns.
	vals := make([]float64, plotW)
	hasVal := make([]bool, plotW)
	for c := 0; c < plotW; c++ {
		idx := 0
		if plotW > 1 && len(points) > 1 {
			idx = int(math.Round(float64(c) * float64(len(points)-1) / float64(plotW-1)))
		}
		v := extract(points[idx])
		if v > 0 {
			vals[c] = v
			hasVal[c] = true
		}
	}

	grid := make([][]rune, height)
	for r := 0; r < height; r++ {
		grid[r] = make([]rune, plotW)
		for c := 0; c < plotW; c++ {
			grid[r][c] = ' '
		}
	}

	for c := 0; c < plotW; c++ {
		if !hasVal[c] {
			continue
		}
		norm := math.Max(0, math.Min(1, (vals[c]-1.0)/9.0))
		row := height - 1 - int(math.Round(norm*float64(height-1)))
		if row < 0 {
			row = 0
		}
		if row >= height {
			row = height - 1
		}
		grid[row][c] = '●'
		for rr := row + 1; rr < height; rr++ {
			grid[rr][c] = '│'
		}
	}

	var lines []string
	lines = append(lines, header)
	axisStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Muted))
	dotStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(lineColor)).Bold(true)
	stemStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.SurfaceHi))

	for r := 0; r < height; r++ {
		yVal := 10 - int(math.Round(float64(r)*9.0/float64(height-1)))
		label := "  "
		if r == 0 || r == height/2 || r == height-1 {
			label = fmt.Sprintf("%2d", yVal)
		}
		var rowStr strings.Builder
		rowStr.WriteString(axisStyle.Render(label + " ┤"))
		for c := 0; c < plotW; c++ {
			ch := grid[r][c]
			switch ch {
			case '●':
				rowStr.WriteString(dotStyle.Render("●"))
			case '│':
				rowStr.WriteString(stemStyle.Render("░"))
			default:
				rowStr.WriteRune(' ')
			}
		}
		lines = append(lines, rowStr.String())
	}

	lines = append(lines, axisStyle.Render("   └"+strings.Repeat("─", plotW)))
	firstDate := points[0].Date
	lastDate := points[len(points)-1].Date
	if len(firstDate) >= 10 {
		firstDate = firstDate[5:]
	}
	if len(lastDate) >= 10 {
		lastDate = lastDate[5:]
	}
	gap := plotW - len(firstDate) - len(lastDate)
	if gap < 1 {
		gap = 1
	}
	lines = append(lines, axisStyle.Render("    "+firstDate+strings.Repeat(" ", gap)+lastDate))
	return strings.Join(lines, "\n")
}

// RenderHeatmap renders a responsive journaling & mood activity heatmap sized to maxWidth.
func RenderHeatmap(dailyActivity map[string]int, dailyMood map[string]float64, p theme.Palette, maxWidth int) string {
	weeks := 14
	if maxWidth > 0 {
		fit := (maxWidth - 6) / 2
		if fit < weeks {
			weeks = max(6, fit)
		}
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := today.AddDate(0, 0, -(weeks*7 - 1))
	start = start.AddDate(0, 0, -int(start.Weekday()))

	dayNames := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	mutedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Muted))
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Primary)).
		Render(fmt.Sprintf("✦ %d-Week Mood Rhythm", weeks))

	var rows []string
	rows = append(rows, title)

	for dow := 0; dow < 7; dow++ {
		var sb strings.Builder
		lbl := "   "
		if dow == 1 || dow == 3 || dow == 5 {
			lbl = dayNames[dow]
		}
		sb.WriteString(mutedStyle.Render(lbl + " "))
		for w := 0; w < weeks; w++ {
			d := start.AddDate(0, 0, w*7+dow)
			if d.After(today) {
				sb.WriteString("  ")
				continue
			}
			key := d.Format("2006-01-02")
			cnt := dailyActivity[key]
			if cnt == 0 {
				sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(p.SurfaceHi)).Render("▪ "))
				continue
			}
			mood := int(math.Round(dailyMood[key]))
			var col lipgloss.Color
			if mood > 0 {
				col = p.MoodColor(mood)
			} else {
				col = lipgloss.Color(p.Primary)
			}
			glyph := "■ "
			if cnt >= 2 {
				glyph = "█ "
			}
			sb.WriteString(lipgloss.NewStyle().Foreground(col).Render(glyph))
		}
		rows = append(rows, sb.String())
	}

	legend := mutedStyle.Render("    Low ") +
		lipgloss.NewStyle().Foreground(lipgloss.Color(p.SurfaceHi)).Render("▪ ") +
		lipgloss.NewStyle().Foreground(lipgloss.Color(p.Danger)).Render("■ ") +
		lipgloss.NewStyle().Foreground(lipgloss.Color(p.Warning)).Render("■ ") +
		lipgloss.NewStyle().Foreground(lipgloss.Color(p.Secondary)).Render("■ ") +
		lipgloss.NewStyle().Foreground(lipgloss.Color(p.Success)).Render("█ ") +
		mutedStyle.Render("High")
	rows = append(rows, legend)

	return strings.Join(rows, "\n")
}

// RenderBreathingOrb renders a spring-animated concentric mandala scaled to fit maxW×maxH.
func RenderBreathingOrb(radius float64, phaseLabel string, secondsLeft int, p theme.Palette, animPhase float64, maxW, maxH int) string {
	gridH := min(17, max(7, maxH-3))
	gridW := min(44, max(20, min(maxW-4, gridH*2+6)))
	cx := float64(gridW-1) / 2.0
	cy := float64(gridH-1) / 2.0

	maxR := math.Min(float64(gridH-1)/2.0, (float64(gridW-1)/2.0)*0.48)
	rOuter := math.Max(1.3, radius*maxR)
	rMid := rOuter * 0.68
	rCore := rOuter * 0.35

	var lines []string
	for y := 0; y < gridH; y++ {
		var sb strings.Builder
		for x := 0; x < gridW; x++ {
			dx := (float64(x) - cx) * 0.48
			dy := float64(y) - cy
			dist := math.Sqrt(dx*dx + dy*dy)

			switch {
			case dist <= rCore:
				col := p.GradientColor(0.15 + 0.15*math.Sin(animPhase))
				sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render("✦"))
			case dist <= rMid:
				col := p.GradientColor(0.45 + 0.15*math.Sin(animPhase+1.2))
				sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Render("◦"))
			case dist <= rOuter:
				col := p.GradientColor(0.75 + 0.15*math.Sin(animPhase+2.4))
				if math.Abs(dist-rOuter) < 0.55 {
					sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render("•"))
				} else {
					sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Render("·"))
				}
			default:
				sb.WriteRune(' ')
			}
		}
		lines = append(lines, sb.String())
	}

	cue := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(p.Secondary)).
		Render(fmt.Sprintf("%s  ·  %ds", strings.ToUpper(phaseLabel), secondsLeft))

	return lipgloss.JoinVertical(lipgloss.Center, strings.Join(lines, "\n"), "", cue)
}
