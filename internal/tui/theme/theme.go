package theme

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Palette defines a curated TrueColor theme for Mind Mate.
type Palette struct {
	ID        string
	Name      string
	Primary   string // Main brand accent
	Secondary string // Secondary soothing accent
	Tertiary  string // Warm highlight
	Success   string // High mood / ready
	Warning   string // Mid mood / caution
	Danger    string // Low mood / recording active / delete
	Text      string // Main foreground
	Subtext   string // Muted secondary foreground
	Muted     string // Borders / hints
	Surface   string // Elevated panel background
	SurfaceHi string // Highlighted pill / active row background
	Bg        string // Base subtle dark surface
	Gradient  []string
}

// All returns all built-in Mind Mate wellbeing themes.
func All() []Palette {
	return []Palette{
		{
			ID:        "serene-dawn",
			Name:      "Serene Dawn",
			Primary:   "#A78BFA", // Soft Lavender
			Secondary: "#5EEAD4", // Calm Mint Teal
			Tertiary:  "#FDBA74", // Warm Peach
			Success:   "#34D399", // Emerald Sage
			Warning:   "#FBBF24", // Golden Amber
			Danger:    "#FB7185", // Soft Rose Coral
			Text:      "#F8FAFC",
			Subtext:   "#CBD5E1",
			Muted:     "#64748B",
			Surface:   "#1E1B2E",
			SurfaceHi: "#2E2947",
			Bg:        "#13111C",
			Gradient:  []string{"#5EEAD4", "#818CF8", "#A78BFA", "#F472B6", "#FDBA74"},
		},
		{
			ID:        "midnight-forest",
			Name:      "Midnight Forest",
			Primary:   "#34D399", // Moss Emerald
			Secondary: "#38BDF8", // Creek Sky
			Tertiary:  "#FCD34D", // Firefly Gold
			Success:   "#4ADE80",
			Warning:   "#FBBF24",
			Danger:    "#F87171",
			Text:      "#ECFDF5",
			Subtext:   "#A7F3D0",
			Muted:     "#52796F",
			Surface:   "#132620",
			SurfaceHi: "#1D3B31",
			Bg:        "#0B1713",
			Gradient:  []string{"#34D399", "#2DD4BF", "#38BDF8", "#818CF8", "#FCD34D"},
		},
		{
			ID:        "catppuccin",
			Name:      "Catppuccin Mocha",
			Primary:   "#CBA6F7", // Mauve
			Secondary: "#89DCEB", // Sky
			Tertiary:  "#FAB387", // Peach
			Success:   "#A6E3A1", // Green
			Warning:   "#F9E2AF", // Yellow
			Danger:    "#F38BA8", // Red
			Text:      "#CDD6F4",
			Subtext:   "#BAC2DE",
			Muted:     "#6C7086",
			Surface:   "#1E1E2E",
			SurfaceHi: "#313244",
			Bg:        "#181825",
			Gradient:  []string{"#89DCEB", "#89B4FA", "#CBA6F7", "#F5C2E7", "#FAB387"},
		},
		{
			ID:        "sunset-bloom",
			Name:      "Sunset Bloom",
			Primary:   "#F472B6", // Rose Pink
			Secondary: "#FB923C", // Tangerine
			Tertiary:  "#C084FC", // Violet Dusk
			Success:   "#2DD4BF", // Turquoise
			Warning:   "#FACC15",
			Danger:    "#FB7185",
			Text:      "#FFF1F2",
			Subtext:   "#FECDD3",
			Muted:     "#885570",
			Surface:   "#261624",
			SurfaceHi: "#3D2239",
			Bg:        "#190E18",
			Gradient:  []string{"#C084FC", "#F472B6", "#FB7185", "#FB923C", "#FACC15"},
		},
	}
}

// ByID returns the matching palette or the default Serene Dawn palette.
func ByID(id string) Palette {
	for _, p := range All() {
		if p.ID == id {
			return p
		}
	}
	return All()[0]
}

// Next returns the next palette in rotation.
func Next(currentID string) Palette {
	all := All()
	for i, p := range all {
		if p.ID == currentID {
			return all[(i+1)%len(all)]
		}
	}
	return all[0]
}

// Styles holds pre-built Lip Gloss styles derived from a Palette.
type Styles struct {
	Palette      Palette
	Header       lipgloss.Style
	Logo         lipgloss.Style
	TabActive    lipgloss.Style
	TabInactive  lipgloss.Style
	Panel        lipgloss.Style
	PanelFocused lipgloss.Style
	Title        lipgloss.Style
	Subtitle     lipgloss.Style
	Muted        lipgloss.Style
	Tag          lipgloss.Style
	TagActive    lipgloss.Style
	BadgeOK      lipgloss.Style
	BadgeWarn    lipgloss.Style
	BadgeErr     lipgloss.Style
	VoiceIdle    lipgloss.Style
	VoiceActive  lipgloss.Style
	VoiceBusy    lipgloss.Style
	Card         lipgloss.Style
	CardSelected lipgloss.Style
	Footer       lipgloss.Style
	Toast        lipgloss.Style
	UserBubble   lipgloss.Style
	AIBubble     lipgloss.Style
	CitationPill lipgloss.Style
}

// NewStyles constructs all Lip Gloss styles for a palette.
func NewStyles(p Palette) Styles {
	return Styles{
		Palette: p,
		Header: lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(lipgloss.Color(p.Muted)).
			Padding(0, 1),
		Logo: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Primary)),
		TabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Bg)).
			Background(lipgloss.Color(p.Primary)).
			Padding(0, 1),
		TabInactive: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Subtext)).
			Padding(0, 1),
		Panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Muted)).
			Padding(0, 1),
		PanelFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Primary)).
			Padding(0, 1),
		Title: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Primary)),
		Subtitle: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Secondary)).
			Bold(true),
		Muted: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Muted)),
		Tag: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Subtext)).
			Background(lipgloss.Color(p.Surface)).
			Padding(0, 1),
		TagActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Bg)).
			Background(lipgloss.Color(p.Secondary)).
			Padding(0, 1),
		BadgeOK: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Success)).
			Bold(true),
		BadgeWarn: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Warning)).
			Bold(true),
		BadgeErr: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Danger)).
			Bold(true),
		VoiceIdle: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Text)).
			Background(lipgloss.Color(p.SurfaceHi)).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Secondary)).
			Padding(0, 2),
		VoiceActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Text)).
			Background(lipgloss.Color(p.SurfaceHi)).
			Border(lipgloss.ThickBorder()).
			BorderForeground(lipgloss.Color(p.Danger)).
			Padding(0, 2),
		VoiceBusy: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Bg)).
			Background(lipgloss.Color(p.Tertiary)).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Tertiary)).
			Padding(0, 2),
		Card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Muted)).
			Padding(0, 1),
		CardSelected: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Secondary)).
			Background(lipgloss.Color(p.SurfaceHi)).
			Padding(0, 1),
		Footer: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Subtext)).
			Background(lipgloss.Color(p.Surface)).
			Padding(0, 1),
		Toast: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Bg)).
			Background(lipgloss.Color(p.Success)).
			Padding(0, 1),
		UserBubble: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Secondary)).
			Padding(0, 1),
		AIBubble: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Primary)).
			Padding(0, 1),
		CitationPill: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Bg)).
			Background(lipgloss.Color(p.Tertiary)).
			Bold(true).
			Padding(0, 1),
	}
}

// MoodColor maps a 1-10 mood score to a soothing semantic color.
func (p Palette) MoodColor(score int) lipgloss.Color {
	switch {
	case score <= 0:
		return lipgloss.Color(p.Muted)
	case score <= 3:
		return lipgloss.Color(p.Danger)
	case score <= 5:
		return lipgloss.Color(p.Warning)
	case score <= 7:
		return lipgloss.Color(p.Secondary)
	default:
		return lipgloss.Color(p.Success)
	}
}

// AnxietyColor maps a 1-10 anxiety level (lower is calmer).
func (p Palette) AnxietyColor(level int) lipgloss.Color {
	switch {
	case level <= 0:
		return lipgloss.Color(p.Muted)
	case level <= 3:
		return lipgloss.Color(p.Success)
	case level <= 6:
		return lipgloss.Color(p.Warning)
	default:
		return lipgloss.Color(p.Danger)
	}
}

// GradientText colors each rune of text smoothly across the palette gradient with optional animation phase.
func (p Palette) GradientText(text string, phase float64) string {
	runes := []rune(text)
	if len(runes) == 0 || len(p.Gradient) == 0 {
		return text
	}
	var sb strings.Builder
	for i, r := range runes {
		if r == ' ' || r == '\n' {
			sb.WriteRune(r)
			continue
		}
		t := float64(i)/math.Max(1, float64(len(runes)-1)) + phase
		t = t - math.Floor(t)
		hex := sampleGradient(p.Gradient, t)
		sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(hex)).Render(string(r)))
	}
	return sb.String()
}

// GradientColor returns an interpolated hex color at position t in [0, 1].
func (p Palette) GradientColor(t float64) string {
	if len(p.Gradient) == 0 {
		return p.Primary
	}
	t = math.Max(0, math.Min(1, t))
	return sampleGradient(p.Gradient, t)
}

func sampleGradient(stops []string, t float64) string {
	if len(stops) == 1 {
		return stops[0]
	}
	scaled := t * float64(len(stops)-1)
	idx := int(math.Floor(scaled))
	if idx >= len(stops)-1 {
		return stops[len(stops)-1]
	}
	frac := scaled - float64(idx)
	r1, g1, b1 := parseHex(stops[idx])
	r2, g2, b2 := parseHex(stops[idx+1])
	r := uint8(float64(r1) + (float64(r2)-float64(r1))*frac)
	g := uint8(float64(g1) + (float64(g2)-float64(g1))*frac)
	b := uint8(float64(b1) + (float64(b2)-float64(b1))*frac)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

func parseHex(h string) (uint8, uint8, uint8) {
	h = strings.TrimPrefix(h, "#")
	if len(h) != 6 {
		return 167, 139, 250
	}
	var r, g, b uint8
	_, _ = fmt.Sscanf(h, "%02x%02x%02x", &r, &g, &b)
	return r, g, b
}
