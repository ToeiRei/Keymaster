// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the logo and the poses that turn a ring into a key and the
// key into a K.

package stage

import (
	"fmt"
	"math"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// logoBox is the side of the square the logo is drawn in. All its measures are
// in that unit; what is around the mark is cut to logoCut, so that it lines up
// with icons.
const logoBox, logoCut = 100, 11

// The logo is a key whose teeth have come off and are the arms of a K. A pose
// is where all of it is at one moment.
type logoPose struct {
	// turn in degrees around the middle; ink, 0 to 1, is how much of the color
	// is there
	turn, ink float32
	// the ring of the key, how much of it is there, and where its shaft ends
	x, y, r, width, foot float32
	from, sweep          float32
	// the teeth or arms: a line from a point, its angle and length, and how
	// much of the second color it has
	arms     [2]logoArm
	armWidth float32
	// loose is all of it, armWidth wide, when it has come apart
	loose []logoThread
}

// logoThread is a line along points, x and y in turn.
type logoThread struct {
	points []float32
	tint   float32
}

type logoArm struct{ x, y, angle, long, tint float32 }

var (
	logoStill = logoPose{ink: 1, x: 36.5, y: 30, r: 12, width: 11, foot: 81, sweep: 360, armWidth: 11,
		arms: [2]logoArm{armTo(54.5, 62, 74.5, 43), armTo(54.5, 62, 74.5, 81)}}
	// logoSmall has a wider hole and more room, for up to 24 pixels.
	logoSmall = logoPose{ink: 1, x: 34.375, y: 31.25, r: 12.5, width: 12.5, foot: 81.25, sweep: 360, armWidth: 12,
		arms: [2]logoArm{armTo(58, 62.5, 77, 43.5), armTo(58, 62.5, 77, 81.5)}}
	// logoKey is the key in the middle, with its teeth.
	logoKey = logoPose{ink: 1, x: logoMiddle, y: 30, r: 12, width: 11, foot: 81, sweep: 360, armWidth: 11,
		arms: [2]logoArm{{x: logoMiddle + 1, y: 59, long: 16}, {x: logoMiddle + 1, y: 75, long: 12}}}
)

const logoMiddle = 48.5

// armTo is an arm from one point to another.
func armTo(x, y, tx, ty float32) logoArm {
	dx, dy := float64(tx-x), float64(ty-y)
	return logoArm{x: x, y: y, angle: float32(math.Atan2(dy, dx) * 180 / math.Pi), long: float32(math.Hypot(dx, dy)), tint: 1}
}

func between(a, b, t float32) float32 { return a + (b-a)*t }

// toward is p on its way to q.
func (p logoPose) toward(q logoPose, t float32) logoPose {
	out := logoPose{turn: between(p.turn, q.turn, t), ink: between(p.ink, q.ink, t), x: between(p.x, q.x, t), y: between(p.y, q.y, t), r: between(p.r, q.r, t),
		width: between(p.width, q.width, t), foot: between(p.foot, q.foot, t), from: between(p.from, q.from, t), sweep: between(p.sweep, q.sweep, t), armWidth: between(p.armWidth, q.armWidth, t)}
	for i, a := range p.arms {
		b := q.arms[i]
		out.arms[i] = logoArm{between(a.x, b.x, t), between(a.y, b.y, t), between(a.angle, b.angle, t), between(a.long, b.long, t), between(a.tint, b.tint, t)}
	}
	return out
}

// part is how far t is between from and to, 0 to 1.
func part(t, from, to float32) float32 { return max(0, min(1, (t-from)/(to-from))) }

// snap ends a little too far and comes back, more of it with a larger much.
func snap(t, much float32) float32 {
	t--
	return 1 + (much+1)*t*t*t + much*t*t
}

func smooth(t float32) float32 { return t * t * (3 - 2*t) }

// logoTick is about the time between two pictures of a logo that moves.
const logoTick = 16 * time.Millisecond

// everyFrame is the delay of an animation that moves with every picture of the
// display. A delay as long as a picture misses every other one of them.
const everyFrame = 0

// logoKeyed is when the opening has a key, logoDone when that is a K.
const logoKeyed, logoDone = 740, 1300

// logoAt is the opening of the logo at ms: a ring grows out of a point and
// becomes a key, which takes a swing and moves to the left; its teeth stay
// behind and snap to the arms.
func logoAt(ms float32) logoPose {
	if ms < logoKeyed {
		return logoGrowing(ms)
	}
	p := logoKey
	ms -= 400
	swing := 2.5 * smooth(part(ms, 340, 480))
	p.x += swing
	if ms > 480 {
		p.x = between(logoMiddle+2.5, logoStill.x, snap(part(ms, 480, 860), 1))
	}
	for i, at := range [2][2]float32{{560, 800}, {620, 860}} {
		a, b := p.arms[i], logoStill.arms[i]
		a.x += swing
		t := part(ms, at[0], at[1])
		over := snap(t, 2)
		p.arms[i] = logoArm{between(a.x, b.x, ease(t)), between(a.y, b.y, ease(t)), b.angle * over, between(a.long, b.long, over), part(ms, 480, 640)}
	}
	return p
}

// logoGrowing is the way of the ring to the key.
func logoGrowing(ms float32) logoPose {
	const large, thin = 34.5, 9
	outer := large * snap(part(ms, 0, 340), 1.1)
	width := min(thin, outer)
	small := smooth(part(ms, 320, 580))
	p := logoKey
	p.y, p.r, p.width = between(50, p.y, small), between(outer-width/2, p.r, small), between(width, p.width, small)
	p.foot = p.y + p.r + (logoKey.foot-logoKey.y-logoKey.r)*smooth(part(ms, 400, 640))
	for i := range p.arms {
		late := 60 * float32(i)
		p.arms[i].long *= snap(part(ms, 530+late, 690+late), 1.2)
	}
	return p
}

// draw draws p in a square of size. The key has the color c, its arms arm; what
// is not there yet has that of the ground.
func (p logoPose) draw(dc *gg.DrawContext, size float32, c, arm, ground gg.Color) {
	k := size / (logoBox - 2*logoCut)
	sin, cos := math.Sincos(float64(p.turn) * math.Pi / 180)
	at := func(x, y float32) (float32, float32) {
		dx, dy := x-logoMiddle, y-50
		x, y = logoMiddle+dx*float32(cos)-dy*float32(sin), 50+dx*float32(sin)+dy*float32(cos)
		return (x - logoCut) * k, (y - logoCut) * k
	}
	round := gg.StrokeStyle{Cap: gg.StrokeRoundCap, Join: gg.StrokeRoundJoin}
	inked := func(c gg.Color) gg.Color { return blend(ground, c, p.ink) }
	for _, l := range p.loose {
		points := make([]float32, len(l.points))
		for i := 0; i < len(points); i += 2 {
			points[i], points[i+1] = at(l.points[i], l.points[i+1])
		}
		dc.PolylineStyled(points, inked(blend(c, arm, l.tint)), p.armWidth*k, round)
	}
	if p.loose != nil {
		return
	}
	for _, a := range p.arms {
		if a.long <= .5 {
			continue
		}
		s, co := math.Sincos(float64(a.angle) * math.Pi / 180)
		x, y := at(a.x, a.y)
		tx, ty := at(a.x+a.long*float32(co), a.y+a.long*float32(s))
		dc.LineStyled(x, y, tx, ty, inked(blend(c, arm, a.tint)), p.armWidth*k, round)
	}
	x, y := at(p.x, p.y)
	dc.PolylineStyled(ring(x, y, p.r*k, p.from, p.sweep), inked(c), p.width*k, round)
	// a shaft that is only beginning is in the ring still
	if p.foot > p.y+p.r {
		x, y = at(p.x, p.y+p.r)
		tx, ty := at(p.x, p.foot)
		dc.LineStyled(x, y, tx, ty, inked(c), p.width*k, round)
	}
}

// ring has the points of an arc, in degrees. The arcs of go-gui have so few that
// the corners show in a line this thick, most of all while it runs.
func ring(x, y, r, from, sweep float32) []float32 {
	n := max(2, int(math.Ceil(float64(sweep)/5)))
	points := make([]float32, 0, 2*n+2)
	for i := range n + 1 {
		sin, cos := math.Sincos(float64(from+sweep*float32(i)/float32(n)) * math.Pi / 180)
		points = append(points, x+r*float32(cos), y+r*float32(sin))
	}
	return points
}

func blend(a, b gg.Color, t float32) gg.Color {
	m := func(a, b uint8) uint8 { return uint8(math.Round(float64(between(float32(a), float32(b), t)))) }
	return gg.RGB(m(a.R, b.R), m(a.G, b.G), m(a.B, b.B))
}

// LogoDrawing is the logo as part of a [Picture], in a square of size at x, y.
func LogoDrawing(x, y, size float32, key, arm string) string {
	p := logoStill
	return fmt.Sprintf(`<g transform="translate(%g %g) scale(%g) translate(-%d -%d)" fill="none" stroke-width="%g" stroke-linecap="round" stroke-linejoin="round"><path d="M74.500 43L54.500 62L74.500 81" stroke="%s"/><path d="M36.500 42V81" stroke="%s"/><circle cx="36.500" cy="30" r="12" stroke="%s"/></g>`,
		x, y, size/(logoBox-2*logoCut), logoCut, logoCut, p.width, arm, key, key)
}

// LogoPicture is [LogoDrawing] in the colors of the theme.
func (s *Stage) LogoPicture(x, y, size float32) string {
	return LogoDrawing(x, y, size, s.Hex(s.Accent), s.Hex(s.arm()))
}

// arm is the color of the arms beside a key in [Colors.Accent].
func (s *Stage) arm() gg.Color {
	if s.Dark {
		return rgb(0x5b8cf0)
	}
	return rgb(0x6d94e8)
}

func (s *Stage) logo(id string, size float32, p logoPose) gg.View {
	return s.logoMoving(id, size, func() (logoPose, bool) { return p, true })
}

// logoMoving asks for the pose with every picture; without one it is empty.
func (s *Stage) logoMoving(id string, size float32, pose func() (logoPose, bool)) gg.View {
	c, arm, ground := s.Accent, s.arm(), s.Back
	return gg.DrawCanvas(gg.DrawCanvasCfg{ID: id, Width: size, Height: size, Sizing: gg.FixedFixed, Color: gg.ColorTransparent, AlwaysRedraw: true,
		OnDraw: func(dc *gg.DrawContext) {
			if p, ok := pose(); ok {
				p.draw(dc, size, c, arm, ground)
			}
		}})
}

// Logo is the logo, size wide.
func (s *Stage) Logo(id string, size float32) gg.View {
	p := logoStill
	if size <= 24 {
		p = logoSmall
	}
	return s.logo(id, size, p)
}

// LogoOnFill is [LogoDrawing] in the colors that are seen on [Stage.Fill].
func LogoOnFill(x, y, size float32) string { return LogoDrawing(x, y, size, OnFill, "#a9c4ff") }
