// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage

import (
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// opening is the start of the window: the logo comes in its middle, and then
// goes to its place while the window comes up behind it.
type opening struct {
	ms    float32
	last  time.Time
	moves bool
	// x, y and size are the place of the logo in the window
	x, y, size float32
}

const openings = "stage.opening"

const (
	openingSize = 132
	// openingRest is how long the finished logo stands, openingHome how long it
	// takes to its place.
	openingRest, openingHome = 160, 460
	openingLong              = logoDone + openingRest + openingHome
)

func openingOf(w *gg.Window) *opening {
	if m := gg.StateMapRead[string, *opening](w, openings); m != nil {
		o, _ := m.Get(openings)
		return o
	}
	return nil
}

// BeginOpening lets the window start with [Opening].
func BeginOpening(w *gg.Window) {
	gg.StateMap[string, *opening](w, openings, 1).Set(openings, &opening{})
}

func (o *opening) end(w *gg.Window) {
	w.AnimationRemove(openings)
	gg.StateMap[string, *opening](w, openings, 1).Delete(openings)
	w.InvalidateLayout()
}

// SkipOpening goes on to the window at once: a click or a key does not wait.
func SkipOpening(w *gg.Window) {
	if o := openingOf(w); o != nil {
		o.end(w)
	}
}

// LogoHome is the [Stage.Logo] in its place at the head of the window, where
// the one of the [Opening] goes. It is empty until that is there.
func (s *Stage) LogoHome(id string, size float32) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		o := openingOf(w)
		if o == nil {
			return s.Logo(id, size)
		}
		return gg.Row(Bare(gg.ContainerCfg{Width: size, Height: size, Sizing: gg.FixedFixed, AmendLayout: func(ctx gg.EventCtx) {
			o.x, o.y, o.size = ctx.Layout.Shape.X, ctx.Layout.Shape.Y, size
		}}))
	})
}

// Opening is v, the whole of the window, behind the logo as long as that opens
// after [BeginOpening]. v is there from the start, so that it loads meanwhile.
func Opening(w *gg.Window, v gg.View) gg.View {
	o := openingOf(w)
	if o == nil {
		return v
	}
	if Reduced(w) {
		o.end(w)
		return v
	}
	if !o.moves {
		o.moves, o.last = true, w.Now()
		w.AnimationAdd(&gg.Animate{AnimID: openings, Repeat: true, Delay: everyFrame, Callback: func(_ *gg.Animate, w *gg.Window) {
			now := w.Now()
			// the first frames take longer; nothing is to be missed for that
			o.ms += float32(min(now.Sub(o.last), 2*logoTick).Microseconds()) / 1000
			o.last = now
			if o.ms >= openingLong {
				o.end(w)
			}
		}})
	}
	s := New(w)
	ww, wh := w.WindowSize()
	width, height := float32(ww), float32(wh)
	home := part(o.ms, logoDone+openingRest, openingLong)
	glide := smooth(home)
	size := openingSize*(1-glide) + o.size*glide
	pose := logoAt(o.ms)
	if home > 0 {
		to := logoStill
		if o.size <= 24 {
			to = logoSmall
		}
		pose = logoStill.toward(to, glide)
	}
	x, y := between((width-openingSize)/2, o.x, glide), between((height-openingSize)/2, o.y, glide)
	// the cover goes first, the window settles behind it
	cover := gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Color: s.Back, Radius: gg.NoRadius}
	Fade(&cover, max(.001, 1-smooth(part(home, .1, .8))))
	behind := Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{v}})
	if home < 1 {
		behind.Transform = gg.Translate(0, 10*(1-ease(home)))
	}
	layer := gg.Row(Bare(gg.ContainerCfg{Float: true, FloatAnchor: gg.FloatTopLeft, FloatTieOff: gg.FloatTopLeft, FloatZIndex: 1000, Width: width, Height: height, Sizing: gg.FixedFixed, Radius: gg.NoRadius,
		OnClick: func(ctx gg.EventCtx) { SkipOpening(ctx.Window); ctx.Consume() },
		Content: []gg.View{gg.Canvas(Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Content: []gg.View{
			gg.Row(Bare(cover)), At(x, y, s.logo("opening_logo", size, pose))}}))}}))
	return gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{gg.Row(behind), layer}}))
}
