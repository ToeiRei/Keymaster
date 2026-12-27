// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file plays the opening animation of the window and the logo that
// reacts to the pointer.

package stage

import (
	"math"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// opening is the start of the window: a ring in its middle becomes a key and
// that the logo, dots come up behind it and into focus, and then the logo goes
// to its place while the window shows.
type opening struct {
	ms    float32
	last  time.Time
	moves bool
	// sound starts its sound with the first picture; clock is where that is,
	// and began when it was started
	sound func() func() (time.Duration, bool)
	clock func() (time.Duration, bool)
	began time.Time
	// x, y and size are the place of the logo in the window
	x, y, size float32
	// tris and colors are kept for the next picture of the dots
	tris   []float32
	colors []gg.Color
}

const openings = "stage.opening"

// The opening in milliseconds: when the dots come, when they get into focus,
// when the logo leaves for its place and when it is there.
const openingDots, openingFocus, openingHome, openingLong = 1230, 1530, 1800, 2420

func openingOf(w *gg.Window) *opening {
	if m := gg.StateMapRead[string, *opening](w, openings); m != nil {
		o, _ := m.Get(openings)
		return o
	}
	return nil
}

// BeginOpening lets the window start with [Opening]. The function sound, which
// may be nil, starts a sound with the first picture. It returns a clock that
// tells what was heard of it so far, which the pictures then follow, or nil.
func BeginOpening(w *gg.Window, sound func() func() (time.Duration, bool)) {
	gg.StateMap[string, *opening](w, openings, 1).Set(openings, &opening{sound: sound})
}

// soundLate is how long the pictures wait for a sound to begin.
const soundLate = 400 * time.Millisecond

// tick moves the opening on to now.
func (o *opening) tick(now time.Time) {
	gone := now.Sub(o.last)
	o.last = now
	if o.sound != nil {
		o.clock, o.sound, o.began = o.sound(), nil, now
		return
	}
	if o.clock != nil {
		if at, ok := o.clock(); ok && (at > 0 || now.Sub(o.began) < soundLate) {
			o.ms = max(o.ms, float32(at.Microseconds())/1000)
			return
		}
		o.clock = nil
	}
	// the first frames take longer; nothing is to be missed for that
	o.ms += float32(min(gone, 2*logoTick).Microseconds()) / 1000
}

func (o *opening) end(w *gg.Window) {
	w.AnimationRemove(openings)
	gg.StateMap[string, *opening](w, openings, 1).Delete(openings)
	w.InvalidateLayout()
}

// Opened tells how far the window shows behind its [Opening], from 0 to 1.
func Opened(w *gg.Window) float32 {
	if o := openingOf(w); o != nil {
		return o.gone()
	}
	return 1
}

func (o *opening) gone() float32 {
	return smooth(part(o.ms, openingHome+60, openingHome+520))
}

// tooSoon is how long nothing skips the opening, in milliseconds: what is
// pressed then was meant for the window that was in front before.
const tooSoon = 300

// SkipOpening goes on to the window at once: a click or a key does not wait.
func SkipOpening(w *gg.Window) {
	if o := openingOf(w); o != nil && o.ms >= tooSoon {
		o.end(w)
	}
}

// LogoHome is the logo in its place at the head of the window, where
// the one of the [Opening] goes. It is empty until that is there.
func (s *Stage) LogoHome(id string, size float32, clicked func(w *gg.Window, times int)) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		o := openingOf(w)
		if o == nil {
			return s.lively(w, id, size, clicked)
		}
		return gg.Row(Bare(gg.ContainerCfg{Width: size, Height: size, Sizing: gg.FixedFixed, AmendLayout: func(ctx gg.EventCtx) {
			o.x, o.y, o.size = ctx.Layout.Shape.X, ctx.Layout.Shape.Y, size
		}}))
	})
}

// lively is the logo that notices the pointer: under it, it leans and lets go of
// its arms a little; on a click they are the teeth of the key for a moment.
func (s *Stage) lively(w *gg.Window, id string, size float32, clicked func(w *gg.Window, times int)) gg.View {
	const lean, loose, click = -7, 3, 900 * time.Millisecond
	path, over := w.EffID(id), float32(0)
	if w.IsHovered(path) {
		over = 1
	}
	over = Move(w, path+":over", over, Swift)
	since := Move(w, path+":click", 1, click)
	p := logoStill
	if size <= 24 {
		p = logoSmall
	}
	key := p
	for i, a := range logoKey.arms {
		a.x += p.x - logoKey.x
		key.arms[i] = a
	}
	p = p.toward(key, smooth(part(since, 0, .55))*(1-smooth(part(since, .7, 1))))
	p.turn = lean * over
	for i := range p.arms {
		p.arms[i].x += loose * over * p.arms[i].tint
	}
	return gg.Row(Bare(gg.ContainerCfg{ID: id, Width: size, Height: size, Sizing: gg.FixedFixed, Spacing: gg.NoSpacing, Content: []gg.View{s.logo(id+"_mark", size, p)}, OnClick: func(ctx gg.EventCtx) {
		Begin(ctx.Window, path+":click")
		if times := inARow(ctx.Window, path); clicked != nil {
			clicked(ctx.Window, times)
		}
		ctx.Window.InvalidateLayout()
		ctx.Consume()
	}}))
}

// clicks are those on one thing, soon after each other.
type clicks struct {
	times int
	last  time.Time
}

// inARow counts a click on path: how many there were without a pause.
func inARow(w *gg.Window, path string) int {
	const pause = time.Second
	all := gg.StateMap[string, clicks](w, "stage.clicks", 8)
	c, _ := all.Get(path)
	if now := w.Now(); now.Sub(c.last) > pause {
		c = clicks{1, now}
	} else {
		c = clicks{c.times + 1, now}
	}
	all.Set(path, c)
	return c.times
}

// Opening is v, the whole of the window, behind the logo as long as that opens
// after [BeginOpening]. v is there from the start, so that it loads meanwhile.
func Opening(w *gg.Window, v gg.View) gg.View {
	o := openingOf(w)
	if o == nil {
		return v
	}
	if Reduced(w) {
		if o.sound != nil {
			o.sound()
		}
		o.end(w)
		return v
	}
	if !o.moves {
		o.moves, o.last = true, w.Now()
		w.AnimationAdd(&gg.Animate{AnimID: openings, Repeat: true, Delay: everyFrame, Callback: func(_ *gg.Animate, w *gg.Window) {
			o.tick(w.Now())
			if o.ms >= openingLong {
				o.end(w)
			}
		}})
	}
	s := New(w)
	ww, wh := w.WindowSize()
	width, height := float32(ww), float32(wh)
	home := inOut(part(o.ms, openingHome, openingLong))
	middle := min(width, height) * .52
	middle *= 1 + .08*smooth(part(o.ms, openingFocus-80, openingHome+100))
	size := between(middle, o.size, home)
	pose := logoAt(o.ms)
	if home > 0 {
		to := logoStill
		if o.size <= 24 {
			to = logoSmall
		}
		pose = logoStill.toward(to, home)
	}
	// on its way it swings up a little
	x := between((width-middle)/2, o.x, home)
	y := between((height-middle)/2, o.y, home) - 24*float32(math.Sin(math.Pi*float64(home)))
	ground := gg.DrawCanvas(gg.DrawCanvasCfg{ID: "opening_ground", Width: width, Height: height, Sizing: gg.FixedFixed, Color: gg.ColorTransparent, AlwaysRedraw: true,
		OnDraw: func(dc *gg.DrawContext) { o.ground(dc, s, width, height) }})
	behind := Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{v}})
	layer := gg.Row(Bare(gg.ContainerCfg{Float: true, FloatAnchor: gg.FloatTopLeft, FloatTieOff: gg.FloatTopLeft, FloatZIndex: 1000, Width: width, Height: height, Sizing: gg.FixedFixed, Radius: gg.NoRadius,
		OnClick: func(ctx gg.EventCtx) { SkipOpening(ctx.Window); ctx.Consume() },
		Content: []gg.View{gg.Canvas(Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Content: []gg.View{
			ground, At(x, y, s.logo("opening_logo", size, pose))}}))}}))
	return gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{gg.Row(behind), layer}}))
}

func inOut(t float32) float32 {
	if t < .5 {
		return 4 * t * t * t
	}
	t = 2 - 2*t
	return 1 - t*t*t/2
}

// ground draws what is behind the logo and covers the window: a slow gradient
// and the dots.
func (o *opening) ground(dc *gg.DrawContext, s *Stage, width, height float32) {
	there := 1 - o.gone()
	if there <= 0 {
		return
	}
	mid, deep := rgb(0xeef2fb), rgb(0xd5e0f8)
	if s.Dark {
		mid, deep = rgb(0x1b2030), rgb(0x283857)
	}
	// all is measured in a window of 1120 by 640
	unit := max(1, width/1120, height/640)
	x, y := width/2, height/2
	turned := smooth(part(o.ms, 650, 2300))
	sin, cos := math.Sincos(.6 + float64(o.ms)/3000)
	dx, dy := 640*unit*float32(cos), 640*unit*float32(sin)
	dc.FilledRectGradient(0, 0, width, height, &gg.CanvasGradient{X1: x - dx, Y1: y - dy, X2: x + dx, Y2: y + dy, Stops: []gg.GradientStop{
		{Pos: 0, Color: faint(blend(s.Back, mid, turned), there)}, {Pos: 1, Color: faint(blend(mid, deep, turned), there)}}})
	if o.ms > openingDots {
		o.dots(dc, s, x, y, unit, there)
	}
}

// dots draws the dots around x, y. They come from there, yield as the arms
// snap in, draw together as the logo comes nearer, and get into focus.
func (o *opening) dots(dc *gg.DrawContext, s *Stage, x, y, unit, there float32) {
	const apart, corners = 38, 10
	near := part(o.ms, openingFocus, openingFocus+800)
	zoom := float64(1 + .22*smooth(part(o.ms, openingFocus-80, openingHome+500)))
	spread, grown := float32(math.Pow(zoom, .6)), float32(math.Pow(zoom, .3))
	pull := smooth(part(o.ms, openingFocus-170, openingFocus+30)) * (1 - smooth(part(near, 0, .3)))
	push := smooth(part(near, .05, .6))
	blur := 1 - smooth(part(near, .02, .42))
	wave := (o.ms - openingDots) * .8
	fades := 1 - part(wave, 350, 950)
	c, arm := s.Accent, s.arm()
	var rim [corners + 1][2]float32
	for i := range rim {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / corners)
		rim[i] = [2]float32{float32(cos), float32(sin)}
	}
	o.tris, o.colors = o.tris[:0], o.colors[:0]
	across, down := int(x/unit/apart)+4, int(y/unit/apart)+4
	for i := -across; i <= across; i++ {
		for j := -down; j <= down; j++ {
			wx, wy := float32(i*apart), float32(j*apart)
			far := max(1, float32(math.Hypot(float64(wx), float64(wy))))
			seen := smooth(part(o.ms, openingDots+far*.3, openingDots+far*.3+320))
			if seen <= 0 {
				continue
			}
			nearby := float32(math.Exp(-float64(far) / 250))
			crest := float32(math.Exp(-math.Pow(float64(far-wave)/95, 2))) * fades
			at := (far + crest*13 - pull*nearby*14 + push*nearby*70) / far * spread * unit
			px, py := x+wx*at, y+wy*at
			r := (1.9 + 1.5*crest + .5*(1-blur)) * grown * unit
			// a soft edge of a pixel when it is in focus, all of it when not
			inner, outer := max(0, r*(1-blur)-.5), r*(1+3.6*blur)+.5
			if px < -outer || px > 2*x+outer || py < -outer || py > 2*y+outer {
				continue
			}
			ink := faint(blend(arm, c, min(1, crest*1.4)), min(1, .34+.4*crest+.38*(1-blur))*seen*there*between(1, .42, blur))
			gone := faint(ink, 0)
			for n := range corners {
				a, b := rim[n], rim[n+1]
				ax, ay, bx, by := px+a[0]*inner, py+a[1]*inner, px+b[0]*inner, py+b[1]*inner
				ox, oy, qx, qy := px+a[0]*outer, py+a[1]*outer, px+b[0]*outer, py+b[1]*outer
				if inner > 0 {
					o.tris = append(o.tris, px, py, ax, ay, bx, by)
					o.colors = append(o.colors, ink, ink, ink)
				}
				o.tris = append(o.tris, ax, ay, ox, oy, qx, qy, ax, ay, qx, qy, bx, by)
				o.colors = append(o.colors, ink, gone, gone, ink, gone, ink)
			}
		}
	}
	dc.FillTrianglesColors(o.tris, o.colors)
}

// faint is c with the share a of it there.
func faint(c gg.Color, a float32) gg.Color {
	c.A = uint8(math.Round(float64(max(0, min(1, a)) * 255)))
	return c
}
