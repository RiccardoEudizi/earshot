package views

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// palette is the app's own colors, beyond what a theme names.
type palette struct {
	bg         ui.Color
	sidebar    ui.Color
	surface    ui.Color
	hover      ui.Color
	pressed    ui.Color
	border     ui.Color
	hairline   ui.Color
	text       ui.Color
	muted      ui.Color
	faint      ui.Color
	accent     ui.Color
	accentOn   ui.Color
	danger     ui.Color
	success    ui.Color
	wave       ui.Color
	wavePlayed ui.Color
	speakers   [8]ui.Color
}

func darkPalette() palette {
	return palette{
		bg:         ui.Hex("#0a0b0c"),
		sidebar:    ui.Hex("#0d0e10"),
		surface:    ui.Hex("#121316"),
		hover:      ui.Hex("#17181b"),
		pressed:    ui.Hex("#1d1e23"),
		border:     ui.Hex("#24262b"),
		hairline:   ui.RGBA(255, 255, 255, 0.055),
		text:       ui.Hex("#ecece7"),
		muted:      ui.Hex("#8b8e97"),
		faint:      ui.Hex("#565a63"),
		accent:     ui.Hex("#ff5a36"),
		accentOn:   ui.Hex("#fff7f3"),
		danger:     ui.Hex("#ff5a36"),
		success:    ui.Hex("#9be38b"),
		wave:       ui.RGBA(236, 236, 231, 0.16),
		wavePlayed: ui.Hex("#ff5a36"),
		speakers: [8]ui.Color{
			ui.Hex("#ff6a45"), // vermilion
			ui.Hex("#7fb2ff"), // blue
			ui.Hex("#9be38b"), // green
			ui.Hex("#e7b85c"), // amber
			ui.Hex("#c79bff"), // violet
			ui.Hex("#5fd3c4"), // teal
			ui.Hex("#ff8fb0"), // pink
			ui.Hex("#aab4c3"), // slate
		},
	}
}

func lightPalette() palette {
	return palette{
		bg:         ui.Hex("#f6f5f1"),
		sidebar:    ui.Hex("#efeee9"),
		surface:    ui.Hex("#ffffff"),
		hover:      ui.Hex("#eeece6"),
		pressed:    ui.Hex("#e6e3db"),
		border:     ui.Hex("#d9d6cd"),
		hairline:   ui.RGBA(0, 0, 0, 0.07),
		text:       ui.Hex("#17181a"),
		muted:      ui.Hex("#74757a"),
		faint:      ui.Hex("#a3a29b"),
		accent:     ui.Hex("#e2451f"),
		accentOn:   ui.Hex("#fffaf8"),
		danger:     ui.Hex("#d33a18"),
		success:    ui.Hex("#3f8f3a"),
		wave:       ui.RGBA(23, 24, 26, 0.18),
		wavePlayed: ui.Hex("#e2451f"),
		speakers: [8]ui.Color{
			ui.Hex("#d94a22"),
			ui.Hex("#2f6fd0"),
			ui.Hex("#3f8f3a"),
			ui.Hex("#9a6a12"),
			ui.Hex("#7a4ecb"),
			ui.Hex("#1f8a7d"),
			ui.Hex("#c2456e"),
			ui.Hex("#616875"),
		},
	}
}

// themeFor returns the app's theme in the dark or light appearance.
func themeFor(dark bool) *ui.Theme {
	var t *ui.Theme
	var p palette
	if dark {
		t = ui.DarkTheme()
		p = darkPalette()
	} else {
		t = ui.LightTheme()
		p = lightPalette()
	}
	t.Background = p.bg
	t.Surface = p.surface
	t.SurfaceHover = p.hover
	t.SurfacePressed = p.pressed
	t.Border = p.border
	t.Text = p.text
	t.TextMuted = p.muted
	t.Accent = p.accent
	t.AccentHover = mix(p.accent, ui.RGB(255, 255, 255), 0.12)
	t.AccentPressed = mix(p.accent, ui.RGB(0, 0, 0), 0.12)
	t.AccentText = p.accentOn
	t.Danger = p.danger
	t.Success = p.success
	t.Warning = ui.Hex("#e7b85c")
	t.Selection = ui.RGBA(255, 90, 54, 0.24)
	if !dark {
		t.Selection = ui.RGBA(226, 69, 31, 0.18)
		t.AccentHover = mix(p.accent, ui.RGB(0, 0, 0), 0.08)
		t.AccentPressed = mix(p.accent, ui.RGB(0, 0, 0), 0.18)
	}
	t.Font = fontFamily
	t.FontSize = 13
	t.Spacing = 4
	t.Radius = 8
	t.ScrollbarWidth = 8
	t.Scrollbar = p.faint
	t.TooltipDelay = 420 * time.Millisecond
	return t
}

func (p palette) warning() ui.Color {
	return ui.Hex("#e7b85c")
}

func mix(a, b ui.Color, t float32) ui.Color {
	return ui.RGBA(
		uint8(float32(a.R)*(1-t)+float32(b.R)*t),
		uint8(float32(a.G)*(1-t)+float32(b.G)*t),
		uint8(float32(a.B)*(1-t)+float32(b.B)*t),
		1,
	)
}

// Typography helpers. Everything in the app is one monospaced family, so
// hierarchy comes from size, weight, color and tracking rather than a
// second typeface.
const (
	fontFamily = "Geist Mono"

	sizeMicro = 9.5
	sizeSmall = 11
	sizeMeta  = 11.5
	sizeBody  = 13
	sizeTitle = 17
)

// Label is an uppercase section label.
func labelStyle(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).
		FontSize(sizeMicro).
		FontWeight(600).
		LetterSpacing(0.9).
		TextColor(c.Theme().TextMuted)
}

func metaStyle(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(sizeMeta).TextColor(c.Theme().TextMuted)
}
