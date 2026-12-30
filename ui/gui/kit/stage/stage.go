// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package stage draws tasks that take the whole window: a head with the
// steps, content in the middle, a foot with what comes next. It has the
// finer look such a page needs, hairline borders and soft shadows, in light
// and dark. Like kit it knows nothing of Keymaster's records.
package stage

import (
	"fmt"
	"math"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Text sizes.
const (
	SizeSmall = 13
	SizeText  = 14
	SizeTitle = 22
)

// Colors are the stage's colors in the window's theme.
type Colors struct {
	// Dark tells which of the two palettes this is.
	Dark bool
	// Back is behind everything, Card a surface on it, Soft a quiet fill
	// and Hover a surface under the pointer.
	Back, Card, Soft, Hover gg.Color
	// Side is behind the navigation, SideHover behind what is under the
	// pointer there, Track behind bars and
	// what stands in for something.
	Side, SideHover, Track gg.Color
	// Line is a hairline, Field the outline of a field and Control that of
	// something small like a checkbox.
	Line, Field, Control gg.Color
	Text, Muted          gg.Color
	// Accent is for text and focus, Fill for areas with white text on them,
	// Mark for shapes, Selected behind what is selected.
	Accent, Fill, Mark, Selected gg.Color
	// Good, Warn and Bad are texts, the others the areas behind them.
	Good, GoodArea, Warn, WarnArea, Bad, BadArea gg.Color
	// Shadow falls from cards, Lift from buttons.
	Shadow, Lift gg.Color
	// Dim darkens the window behind a dialog.
	Dim gg.Color
}

func rgb(v uint32) gg.Color { return gg.RGB(uint8(v>>16), uint8(v>>8), uint8(v)) }

var light = Colors{
	Back: rgb(0xfbfbfc), Card: rgb(0xffffff), Soft: rgb(0xf2f4f7), Hover: rgb(0xf5f6f8),
	Side: rgb(0xf4f5f7), SideHover: rgb(0xe6e9ee), Track: rgb(0xe9ecf1),
	Line: gg.RGBA(24, 32, 44, 36), Field: gg.RGBA(24, 32, 44, 80), Control: rgb(0x828c9c), Text: rgb(0x18202c), Muted: rgb(0x586273),
	Accent: rgb(0x2857c5), Fill: rgb(0x2857c5), Mark: rgb(0x2857c5), Selected: rgb(0xe6edfb),
	Good: rgb(0x1c6b47), GoodArea: rgb(0xe3f3ea), Warn: rgb(0x8a5a00), WarnArea: rgb(0xfdf1d6), Bad: rgb(0xb3261e), BadArea: rgb(0xfbe5e3),
	Shadow: gg.RGBA(24, 32, 44, 15), Lift: gg.RGBA(24, 32, 44, 20), Dim: gg.RGBA(24, 32, 44, 100),
}

var dark = Colors{
	Dark: true,
	Back: rgb(0x17191d), Card: rgb(0x1e2126), Soft: rgb(0x262b33), Hover: rgb(0x272b32),
	Side: rgb(0x131519), SideHover: rgb(0x23272e), Track: rgb(0x111316),
	Line: gg.RGBA(255, 255, 255, 33), Field: gg.RGBA(255, 255, 255, 72), Control: rgb(0x7d8796), Text: rgb(0xe9ecf1), Muted: rgb(0xa9b2bf),
	Accent: rgb(0x97b8ff), Fill: rgb(0x3767d6), Mark: rgb(0x5b8cf0), Selected: rgb(0x283857),
	Good: rgb(0x8fd3ae), GoodArea: rgb(0x1f3a2d), Warn: rgb(0xf3c667), WarnArea: rgb(0x42341a), Bad: rgb(0xffa49b), BadArea: rgb(0x4a2826),
	Shadow: gg.RGBA(0, 0, 0, 70), Lift: gg.RGBA(0, 0, 0, 90), Dim: gg.RGBA(0, 0, 0, 150),
}

// white is the text on Fill.
var white = gg.RGB(255, 255, 255)

// Stage draws for one frame of a window. Colors are embedded.
type Stage struct {
	Colors
	W *gg.Window
	// Width and Height are the window's.
	Width, Height float32
}

// New is the stage for this frame of w.
func New(w *gg.Window) *Stage {
	ww, wh := w.WindowSize()
	s := &Stage{light, w, float32(ww), float32(wh)}
	if bg := gg.CurrentTheme().ColorBackground; int(bg.R)+int(bg.G)+int(bg.B) < 3*128 {
		s.Colors = dark
	}
	return s
}

// Narrow reports whether the window has no room for texts beside symbols.
func (s *Stage) Narrow() bool { return s.Width < 640 }

// style is the text style of the theme's font in the given look.
func style(c gg.Color, size float32, heavy bool) gg.TextStyle {
	t := gg.CurrentTheme().TextStyleDef
	if heavy {
		t = bold(t)
	}
	t.Color, t.Size = c, size
	return t
}

// Text is a single line. Its capitals are in the middle of its height, so it
// lines up with icons and in buttons; fonts leave more room below than above.
func (s *Stage) Text(text string, c gg.Color, size float32, bold bool) gg.View {
	st := style(c, size, bold)
	line := gg.Text(gg.TextCfg{Text: text, TextStyle: st, Mode: gg.TextModeSingleLine})
	above := s.above(st)
	if above < .5 {
		return line
	}
	return gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.NewPadding(above, 0, 0, 0), Content: []gg.View{line}}))
}

// above is the room a line needs above it for its capitals to be centered.
func (s *Stage) above(st gg.TextStyle) float32 {
	const capitals = .72
	m := s.W.TextMeasurer()
	if m == nil {
		return 0
	}
	return min(m.FontHeight(st)-2*m.FontAscent(st)+capitals*st.Size, st.Size/2)
}

// TextWidth is the width of a line of text.
func (s *Stage) TextWidth(text string, size float32, bold bool) float32 {
	return s.measure(text, style(s.Colors.Text, size, bold))
}

func (s *Stage) measure(text string, st gg.TextStyle) float32 {
	if m := s.W.TextMeasurer(); m != nil {
		return m.TextWidth(text, st)
	}
	return float32(len([]rune(text))) * st.Size * .55
}

// Short cuts text with an ellipsis to fit width.
func (s *Stage) Short(text string, size float32, bold bool, width float32) string {
	if s.TextWidth(text, size, bold) <= width {
		return text
	}
	r := []rune(text)
	n := fit(len(r)-1, func(n int) bool { return s.TextWidth(string(r[:n])+"…", size, bold) <= width })
	return string(r[:n]) + "…"
}

// fit is the largest n up to most, at least 1, that ok holds for.
func fit(most int, ok func(int) bool) int {
	lo, hi := 1, max(1, most)
	for lo < hi {
		if mid := (lo + hi + 1) / 2; ok(mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// Lines breaks text to fit width: after spaces, hyphens, slashes and at
// signs, and inside a word that is wider still. Host names and keys need
// that; the toolkit's wrapping breaks at spaces only. The lines text already
// has stay lines.
func (s *Stage) Lines(text string, size float32, bold bool, width float32) []string {
	if strings.Contains(text, "\n") {
		var all []string
		for l := range strings.SplitSeq(text, "\n") {
			all = append(all, s.Lines(l, size, bold, width)...)
		}
		return all
	}
	var lines []string
	line, word := "", ""
	flush := func() {
		if line != "" && s.TextWidth(strings.TrimRight(line+word, " "), size, bold) > width {
			lines, line = append(lines, strings.TrimRight(line, " ")), ""
		}
		for s.TextWidth(strings.TrimRight(word, " "), size, bold) > width {
			r := []rune(word)
			if len(r) < 2 {
				break
			}
			n := fit(len(r)-1, func(n int) bool { return s.TextWidth(string(r[:n]), size, bold) <= width })
			lines, word = append(lines, string(r[:n])), string(r[n:])
		}
		line, word = line+word, ""
	}
	for _, r := range text {
		word += string(r)
		if strings.ContainsRune(" -/@", r) {
			flush()
		}
	}
	flush()
	return append(lines, strings.TrimRight(line, " "))
}

// Paragraph is text broken to fit width.
func (s *Stage) Paragraph(text string, c gg.Color, size float32, bold bool, width float32) gg.View {
	return s.paragraph(s.Lines(text, size, bold, width), c, size, bold, gg.HAlignLeft)
}

// Centered is a [Stage.Paragraph] in the middle, its lines about as long.
func (s *Stage) Centered(text string, c gg.Color, size float32, bold bool, width float32) gg.View {
	lines := s.Lines(text, size, bold, width)
	for q := width - 8; len(lines) > 1 && q > width/2; q -= 8 {
		closer := s.Lines(text, size, bold, q)
		if len(closer) != len(lines) {
			break
		}
		lines = closer
	}
	return s.paragraph(lines, c, size, bold, gg.HAlignCenter)
}

func (s *Stage) paragraph(lines []string, c gg.Color, size float32, bold bool, align gg.HorizontalAlign) gg.View {
	views := make([]gg.View, len(lines))
	for i, l := range lines {
		views[i] = s.Text(l, c, size, bold)
	}
	return gg.Column(Bare(gg.ContainerCfg{Sizing: gg.FitFit, HAlign: align, Spacing: gg.SpacingPx(2), Content: views}))
}

// Bare is c without border, and without background and padding unless set.
func Bare(c gg.ContainerCfg) gg.ContainerCfg {
	c.SizeBorder = gg.NoBorder
	if c.Color == (gg.Color{}) {
		c.Color = gg.ColorTransparent
	}
	if !c.Padding.IsSet() {
		c.Padding = gg.NoPadding
	}
	return c
}

// At puts v at x and y of the [gg.Canvas] it is in. Unlike a float it is cut
// where the page scrolls.
func At(x, y float32, v gg.View) gg.View {
	return gg.Row(Bare(gg.ContainerCfg{X: x, Y: y, Content: []gg.View{v}}))
}

// Row lines views up, centered vertically; width 0 fits them.
func Row(width, spacing float32, views ...gg.View) gg.View {
	return gg.Row(Bare(gg.ContainerCfg{Width: width, Sizing: across(width), VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(spacing), Content: views}))
}

// Column stacks views; width 0 fits them.
func Column(width, spacing float32, views ...gg.View) gg.View {
	return gg.Column(Bare(gg.ContainerCfg{Width: width, Sizing: across(width), Spacing: gg.SpacingPx(spacing), Content: views}))
}

func across(width float32) gg.Sizing {
	if width == 0 {
		return gg.FitFit
	}
	return gg.FixedFit
}

// Gap takes the room left in a row.
func Gap() gg.View { return gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFit})) }

// Divider is the color of every line that divides something. The edge of a
// card is half as thick, so a divider is fainter to look as strong.
func (s *Stage) Divider() gg.Color { return Faint(s.Colors.Line, .6) }

// Line is a divider across a surface.
func (s *Stage) Line() gg.View {
	return gg.Row(Bare(gg.ContainerCfg{Height: 1, Sizing: gg.FillFixed, Color: s.Divider(), Radius: gg.NoRadius}))
}

// LineDown is a divider between what is side by side; height 0 fills the row.
func (s *Stage) LineDown(height float32) gg.View {
	c := Bare(gg.ContainerCfg{Width: 1, Height: height, Sizing: gg.FixedFixed, Color: s.Divider(), Radius: gg.NoRadius})
	if height == 0 {
		c.Sizing = gg.FixedFill
	}
	return gg.Row(c)
}

// Card is a surface with a hairline border and a soft shadow.
func (s *Stage) Card(width float32, views ...gg.View) gg.ContainerCfg {
	return gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(CardRadius),
		Shadow: &gg.BoxShadow{Color: s.Shadow, OffsetY: 1, BlurRadius: 3}, Padding: gg.NoPadding, Spacing: gg.NoSpacing, Clip: true, ClipContents: true, Content: views}
}

// over is c as it looks on ground; SVG takes solid colors only.
func over(c, ground gg.Color) gg.Color {
	mix := func(a, b uint8) uint8 { return uint8((int(a)*int(c.A) + int(b)*(255-int(c.A))) / 255) }
	return gg.RGB(mix(c.R, ground.R), mix(c.G, ground.G), mix(c.B, ground.B))
}

// Hex is c on a card as #rrggbb, for a [Picture].
func (s *Stage) Hex(c gg.Color) string {
	c = over(c, s.Colors.Card)
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// Picture is an SVG drawing with a view box of vw by vh, width wide.
func Picture(drawing string, vw, vh, width float32) gg.View {
	return gg.Svg(gg.SvgCfg{SvgData: fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g">%s</svg>`, vw, vh, drawing), Width: width, Height: width * vh / vw})
}

// The icons.
const (
	IconAccount = "M5.5 3.5h13a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2z M5.5 13.5h13a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2z M7.5 7h.01 M7.5 17h.01 M13 7h4 M13 17h4"
	IconKey     = "M13.400 8.700a4.700 4.700 0 1 1-9.400 0 4.700 4.700 0 0 1 9.400 0z M12 12l8 8 M16.500 16.500l2.500-2.500"
	IconUpload  = "M12 19V6 M6 11l6-6 6 6 M5 21h14"
	IconCheck   = "M5 12l5 5 9-10"
	IconDash    = "M6 12h12"
	IconWarn    = "M12 4l9 16H3z M12 10v4 M12 17h.01"
	IconReload  = "M20 11a8 8 0 0 0-14-4L4 9 M4 4v5h5 M4 13a8 8 0 0 0 14 4l2-2 M20 20v-5h-5"
	IconDown    = "M6 9l6 6 6-6"
	IconSidebar = "M6.3 5.1h11.4a3 3 0 0 1 3 3v7.8a3 3 0 0 1-3 3H6.3a3 3 0 0 1-3-3V8.1a3 3 0 0 1 3-3z M7.8 9v6"
	IconUpDown  = "M8 9.5l4-4 4 4M8 14.5l4 4 4-4"
	IconUp      = "M6 15l6-6 6 6"
	IconCross   = "M6 6l12 12 M18 6L6 18"
	IconTag     = "M4 6a2 2 0 0 1 2-2h5.2a2 2 0 0 1 1.4.6l7 7a2 2 0 0 1 0 2.8l-5.2 5.2a2 2 0 0 1-2.8 0l-7-7A2 2 0 0 1 4 11.200z M8.500 8.500h.01"
	IconCopy    = "M10 9h8a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2h-8a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2z M16 9V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h2"
	IconHome    = "M4 10.500l8-6.500 8 6.500V18a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z M9.500 20v-6h5v6"
	IconRule    = "M4 5.500h7a4.500 4.500 0 0 1 4.500 4.500v9 M11.500 15l4 4 4-4 M4 2.800v5.400"
	IconLock    = "M7 11h10a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2z M8 11V8a4 4 0 0 1 8 0v3"
	IconVerify  = "M12 3l8 3v6c0 5-4 8-8 9-4-1-8-4-8-9V6z M9 12l2 2 4-4"
	IconChart   = "M4 20h16 M6.500 16v-5 M12 16V5 M17.500 16V8.500"
	IconLog     = "M12 7v5l3 2 M12 3a9 9 0 1 0 9 9 9 9 0 0 0-9-9z"
	IconData    = "M4 6c0-4 16-4 16 0v12c0 4-16 4-16 0z M4 6c0 4 16 4 16 0 M4 12c0 4 16 4 16 0"
	IconSliders = "M4 7h10 M18 7h2 M4 17h2 M10 17h10 M16 5v4 M8 15v4"
	IconUser    = "M12 4a4 4 0 1 0 4 4 4 4 0 0 0-4-4z M5 20a7 7 0 0 1 14 0"
	IconHelp    = "M9 9a3 3 0 1 1 4 3c-1 .5-1 1-1 2 M12 17h.01 M12 3a9 9 0 1 0 9 9 9 9 0 0 0-9-9z"
	IconInfo    = "M12 3a9 9 0 1 0 9 9 9 9 0 0 0-9-9z M12 11v5 M12 8h.01"
	IconPlus    = "M12 5v14 M5 12h14"
	IconMinus   = "M5 12h14"
	IconOff     = "M5.600 5.600l12.800 12.800 M12 3a9 9 0 1 0 9 9 9 9 0 0 0-9-9z"
	IconRight   = "M9 6l6 6-6 6"
	IconLeft    = "M15 6l-6 6 6 6"
	IconFirst   = "M11 6l-6 6 6 6M19 6l-6 6 6 6"
	IconLast    = "M13 6l6 6-6 6M5 6l6 6-6 6"
	IconSearch  = "M11 4a7 7 0 1 0 7 7 7 7 0 0 0-7-7z M16 16l4 4"
	IconEdit    = "M4 20l4-1 11-11-3-3L5 16z"
	IconTrash   = "M4 7h16 M9 7V4h6v3 M6 7l1 13h10l1-13"
	IconDevice  = "M5 4h12a2 2 0 0 1 2 2v3 M12 16H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2 M8 20h4 M10.500 16v4 M16.500 11h3a1.500 1.500 0 0 1 1.500 1.500v6a1.500 1.500 0 0 1-1.500 1.500h-3a1.500 1.500 0 0 1-1.500-1.500v-6a1.500 1.500 0 0 1 1.500-1.500z M18 17.500h.01"
	IconDate    = "M4 6h16v14H4z M4 10h16 M8 3v4 M16 3v4"
	IconFilter  = "M4 5h16l-6 8v6l-4-2v-4z"
	IconColumns = "M4 5h16v14H4z M10 5v14 M15 5v14"
	IconPower   = "M12 4v8 M7 7a7 7 0 1 0 10 0"
	IconMove    = "M4 8h14l-3-3 M20 16H6l3 3"
	IconLink    = "M14 4h6v6 M20 4l-9 9 M18 14v6H4V6h6"
	IconSun     = "M12 8a4 4 0 1 0 4 4 4 4 0 0 0-4-4z M12 2v3 M12 19v3 M2 12h3 M19 12h3 M5 5l2 2 M17 17l2 2 M19 5l-2 2 M7 17l-2 2"
	IconMoon    = "M20 14A8 8 0 1 1 10 4a7 7 0 0 0 10 10z"
	IconBug     = "M8 8h8v8a4 4 0 0 1-8 0z M9 8a3 3 0 0 1 6 0 M4 12h4 M16 12h4 M5 19l3-2 M19 19l-3-2"
	IconFolder  = "M3 6a1.500 1.500 0 0 1 1.500-1.500H9L11.500 7H19.500A1.500 1.500 0 0 1 21 8.500V18A1.500 1.500 0 0 1 19.500 19.500H4.500A1.500 1.500 0 0 1 3 18z"
	IconFile    = "M6 3h8l4 4v14H6z M14 3v4h4"
	IconEye     = "M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z M12 9a3 3 0 1 0 0 6a3 3 0 0 0 0-6z"
	IconHidden  = "M4 4l16 16 M10 6.200A10 10 0 0 1 12 6c6 0 10 6 10 6a17 17 0 0 1-3 3.500 M6.500 8A17 17 0 0 0 2 12s4 6 10 6a10 10 0 0 0 4-.8"
	IconArrow   = "M5 12h14 M13 6l6 6-6 6"
	IconGlobe   = "M12 3a9 9 0 1 0 9 9 9 9 0 0 0-9-9z M3.500 12h17 M12 3c-5 4.500-5 13.500 0 18 M12 3c5 4.500 5 13.500 0 18"
	IconMore    = "M5 12h.01 M12 12h.01 M19 12h.01"
)

// Icon is one of the icons as an outline.
func (s *Stage) Icon(icon string, size float32, c gg.Color) gg.View {
	return s.icon(icon, size, 1.75, c)
}

func (s *Stage) icon(icon string, size, stroke float32, c gg.Color) gg.View {
	return Picture(fmt.Sprintf(`<path d="%s" fill="none" stroke="%s" stroke-width="%g" stroke-linecap="round" stroke-linejoin="round"/>`, icon, s.Hex(c), stroke), 24, 24, size)
}

// Tile is an icon on a rounded square, for the start of a row. The color is
// that of the icon, area what is behind it.
func (s *Stage) Tile(icon string, size float32, c, area gg.Color) gg.View {
	return gg.Row(Edged(Bare(gg.ContainerCfg{Width: size, Height: size, Sizing: gg.FixedFixed, Color: area, Radius: gg.RadiusPx(8), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle,
		Content: []gg.View{s.icon(icon, size*.6, 1.6, c)}}), c))
}

// Dot is a small circle.
func Dot(c gg.Color) gg.View {
	return gg.Row(Bare(gg.ContainerCfg{Width: 8, Height: 8, Sizing: gg.FixedFixed, Color: c, Radius: gg.RadiusPx(4)}))
}

// Cell centers v in a square.
func Cell(size float32, v gg.View) gg.View {
	return gg.Row(Bare(gg.ContainerCfg{Width: size, Height: size, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: []gg.View{v}}))
}

// Spinner turns with phase, 0 to 1.
func (s *Stage) Spinner(id string, phase float32) gg.View {
	c := s.Accent
	return gg.DrawCanvas(gg.DrawCanvasCfg{ID: id, Width: 18, Height: 18, Sizing: gg.FixedFixed, Color: gg.ColorTransparent, Version: uint64(math.Float32bits(phase)), OnDraw: func(dc *gg.DrawContext) {
		dc.Arc(9, 9, 6.5, 6.5, phase*4*math.Pi, 1.5*math.Pi, c, 2)
	}})
}
