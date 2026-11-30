package tui

import (
	"fmt"
	"math"
	"time"

	"github.com/afaafhariri/mind-mate/internal/tui/components"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type breatheStep struct {
	label        string
	duration     time.Duration
	targetRadius float64
}

type breathePattern struct {
	name  string
	desc  string
	steps []breatheStep
}

var breathePatterns = []breathePattern{
	{
		name: "Box Breathing (4-4-4-4)",
		desc: "Steadies your nervous system and restores calm focus.",
		steps: []breatheStep{
			{"Inhale gently", 4 * time.Second, 0.98},
			{"Hold softly", 4 * time.Second, 0.98},
			{"Exhale slowly", 4 * time.Second, 0.25},
			{"Hold empty", 4 * time.Second, 0.25},
		},
	},
	{
		name: "4-7-8 Deep Calm",
		desc: "Eases evening anxiety and prepares your mind for restful sleep.",
		steps: []breatheStep{
			{"Inhale through nose", 4 * time.Second, 0.98},
			{"Hold peacefully", 7 * time.Second, 0.98},
			{"Exhale completely", 8 * time.Second, 0.24},
		},
	},
	{
		name: "Coherent Breathing (5-5)",
		desc: "Balanced heart-rate rhythm for quick midday grounding.",
		steps: []breatheStep{
			{"Inhale smoothly", 5 * time.Second, 0.96},
			{"Exhale smoothly", 5 * time.Second, 0.26},
		},
	},
}

func (a *App) updateBreathe(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "up":
		a.enterNavMode()
		return a, nil
	case " ", "enter":
		a.breatheRunning = !a.breatheRunning
		if a.breatheRunning {
			return a, a.animTickCmd()
		}
		return a, nil
	case "left", "h":
		a.breatheMode = (a.breatheMode - 1 + len(breathePatterns)) % len(breathePatterns)
		a.breathePhase = 0
		a.breatheElapsed = 0
		a.orbRadius = 0.28
		a.orbVel = 0
		return a, nil
	case "right", "l", "m":
		a.breatheMode = (a.breatheMode + 1) % len(breathePatterns)
		a.breathePhase = 0
		a.breatheElapsed = 0
		a.orbRadius = 0.28
		a.orbVel = 0
		return a, nil
	case "r":
		a.breathePhase = 0
		a.breatheElapsed = 0
		a.breatheCycles = 0
		a.orbRadius = 0.28
		a.orbVel = 0
		return a, nil
	}
	return a, nil
}

func (a *App) stepBreathing(dt time.Duration) {
	pat := breathePatterns[a.breatheMode]
	step := pat.steps[a.breathePhase]
	a.breatheElapsed += dt

	if a.breatheElapsed >= step.duration {
		a.breatheElapsed -= step.duration
		a.breathePhase = (a.breathePhase + 1) % len(pat.steps)
		if a.breathePhase == 0 {
			a.breatheCycles++
		}
		step = pat.steps[a.breathePhase]
	}

	a.orbRadius, a.orbVel = a.orbSpring.Update(a.orbRadius, a.orbVel, step.targetRadius)
}

func (a *App) viewBreathe(availHeight int) string {
	p := a.styles.Palette
	pat := breathePatterns[a.breatheMode]
	step := pat.steps[a.breathePhase]

	secsLeft := int(math.Ceil((step.duration - a.breatheElapsed).Seconds()))
	if secsLeft < 1 {
		secsLeft = 1
	}

	label := step.label
	if !a.breatheRunning {
		label = "Press Space to Begin"
	}

	cardW := min(76, max(36, a.width-6))
	innerW := max(28, cardW-6)

	title := p.GradientText("✦ "+pat.name, a.animPhase*0.2)
	desc := lipgloss.NewStyle().Width(innerW).Align(lipgloss.Center).Foreground(lipgloss.Color(p.Muted)).Render(pat.desc)

	status := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Subtext)).Render(
		truncate(fmt.Sprintf("Cycles: %d · [Space] %s · [m] Switch Pattern",
			a.breatheCycles,
			ternary(a.breatheRunning, "Pause", "Start"),
		), innerW),
	)

	var stepPills []string
	for i, s := range pat.steps {
		st := a.styles.Tag
		if i == a.breathePhase && a.breatheRunning {
			st = a.styles.TagActive
		}
		stepPills = append(stepPills, st.Render(fmt.Sprintf("%s (%ds)", s.label, int(s.duration.Seconds()))))
	}
	stepsRow := components.WrapPills("", stepPills, innerW)

	chromeH := lipgloss.Height(title) + lipgloss.Height(desc) + lipgloss.Height(stepsRow) + lipgloss.Height(status) + 6
	orbMaxH := max(8, availHeight-chromeH)
	orb := components.RenderBreathingOrb(a.orbRadius, label, secsLeft, p, a.animPhase, innerW, orbMaxH)

	card := a.styles.PanelFocused.Width(cardW).Padding(0, 2).Render(
		lipgloss.JoinVertical(
			lipgloss.Center,
			title,
			desc,
			orb,
			stepsRow,
			status,
		),
	)

	return lipgloss.Place(a.width, availHeight, lipgloss.Center, lipgloss.Center, card)
}

func ternary(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
