// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file provides the animations of the window and turns them off when
// less motion is wanted.

package stage

import (
	"math"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// How long something moves. Motion explains where something came from or went;
// it never holds up a click, and nothing bounces.
const (
	// Quick is for what opens at the pointer.
	Quick = 120 * time.Millisecond
	// Swift is for what glides or makes room.
	Swift = 200 * time.Millisecond
	// Gone is for what leaves.
	Gone = 240 * time.Millisecond
	// Drawn is for a line that draws itself, Grown for the bars of a chart.
	Drawn = 500 * time.Millisecond
	Grown = 420 * time.Millisecond
)

// motion is a value on its way; t is the share of the time that is over, run
// counts its starts.
type motion struct {
	from, to, t float32
	run         int
}

const (
	// longFrame is the most a motion goes on between two frames. A page that
	// takes long to draw would else swallow the motion that leads to it.
	longFrame = 40 * time.Millisecond
	// late is by how much a motion may take longer for that.
	late = 2 * time.Second
)

func (m *motion) value() float32 { return m.from + (m.to-m.from)*ease(m.t) }

const (
	motions = "stage.motions"
	still   = "stage.still"
)

func motionsOf(w *gg.Window) *gg.BoundedMap[string, *motion] {
	return gg.StateMap[string, *motion](w, motions, 0)
}

func ease(t float32) float32 { return gg.EaseOutCubic(t) }

// Still turns motion off in w, or on again: tests look at what is there in the
// end.
func Still(w *gg.Window, on bool) { gg.StateMap[string, bool](w, still, 1).Set(still, on) }

// Reduced reports whether nothing is to move in w: the user asked the system
// for that, or [Still] did.
func Reduced(w *gg.Window) bool {
	if on, _ := gg.StateMap[string, bool](w, still, 1).Get(still); on {
		return true
	}
	p, ok := w.NativePlatformBackend().(interface{ PrefersReducedMotion() bool })
	return ok && p.PrefersReducedMotion()
}

func (m *motion) start(w *gg.Window, id string, from, to float32, d time.Duration) {
	m.from, m.to, m.t = from, to, 0
	m.run++
	if Reduced(w) {
		m.t = 1
		return
	}
	run, key, all, before := m.run, "motion:"+id, d+late, float32(0)
	w.AnimationAdd(&gg.TweenAnimation{AnimID: key, To: 1, Duration: all, Easing: gg.EaseLinear, OnValue: func(t float32, w *gg.Window) {
		if m.run != run {
			// it turned round meanwhile
			return
		}
		step := min((t-before)*float32(all), float32(longFrame))
		before = t
		if m.t += step / float32(d); m.t >= 1 || t >= 1 {
			m.t = 1
			w.AnimationRemove(key)
		}
	}})
}

// Move is the value called id on its way to to. It is there at once the first
// time; when to changes, it glides from where it is.
func Move(w *gg.Window, id string, to float32, d time.Duration) float32 {
	all := motionsOf(w)
	m, ok := all.Get(id)
	if !ok {
		all.Set(id, &motion{to: to, t: 1})
		return to
	}
	if m.to != to {
		m.start(w, id, m.value(), to, d)
	}
	return m.value()
}

// Begin puts the value called id at 0, so that the next [Move] starts there.
func Begin(w *gg.Window, id string) { motionsOf(w).Set(id, &motion{t: 1}) }

// Grow is the share to which part i of the chart called id has grown. A chart
// grows once, when it first comes in sight, each part a little after the one
// before. [Seen] on something in the chart tells when that is.
func Grow(w *gg.Window, id string, i int) float32 {
	if Reduced(w) {
		return 1
	}
	all := motionsOf(w)
	m, ok := all.Get("grow:" + id)
	if !ok {
		m = &motion{}
		all.Set("grow:"+id, m)
	}
	over := time.Duration(m.t*float32(growing)) - time.Duration(min(i, growMost))*growLate
	return ease(max(0, min(1, float32(over)/float32(Grown))))
}

// Part i of a chart begins growLate after the one before, up to growMost.
const (
	growLate, growMost = 35 * time.Millisecond, 10
	growing            = Grown + growMost*growLate
)

// Seen lets the chart called id grow once c, or the top of it, is in the
// window: a chart that is cut off is not to look empty.
func Seen(c *gg.ContainerCfg, id string) {
	before := c.AmendLayout
	c.AmendLayout = func(ctx gg.EventCtx) {
		if before != nil {
			before(ctx)
		}
		_, high := ctx.Window.WindowSize()
		m, ok := motionsOf(ctx.Window).Get("grow:" + id)
		if !ok || m.to == 1 || ctx.Layout.Shape.Y+min(ctx.Layout.Shape.Height, 24) > float32(high) {
			return
		}
		m.start(ctx.Window, "grow:"+id, 0, 1, growing)
	}
}

// Enter shows c as far as p, from 0 to 1, says: it fades in, comes from dy
// below and grows from the size scale.
func Enter(c *gg.ContainerCfg, p, dy, scale float32) {
	if p >= 1 {
		return
	}
	Fade(c, p)
	c.Transform = gg.Translate(0, dy*(1-p)).Scale(scale + (1-scale)*p)
}

// Fade draws c and all in it with the opacity p.
func Fade(c *gg.ContainerCfg, p float32) {
	if p >= 1 {
		return
	}
	before := c.AmendLayout
	c.AmendLayout = func(ctx gg.EventCtx) {
		if before != nil {
			before(ctx)
		}
		fade(ctx.Layout, p)
	}
}

func fade(l *gg.Layout, p float32) {
	if l.Shape != nil {
		l.Shape.Opacity *= p
	}
	for i := range l.Children {
		fade(&l.Children[i], p)
	}
}

// StayScrolled, put behind the virtual list called list, keeps it at the offset
// at while lines that have closed are taken out of it. The list itself keeps
// the number of its first line, and so would jump by those above it.
func StayScrolled(list string, at float32) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		// go-gui limits what is set here by a layout it is about to reuse, so
		// nothing is set that is right already
		if w.ScrollVerticalOffset(list) != at {
			w.ScrollVerticalTo(list, at)
		}
		return gg.Row(Bare(gg.ContainerCfg{}))
	})
}

// Between is where a mark at at lies, whose whole numbers are the parts that
// begin at starts; the last of these is where the last part ends.
func Between(starts []float32, at float32) (from, to float32) {
	i := max(0, min(int(at), len(starts)-2))
	next, share := min(i+1, len(starts)-2), at-float32(i)
	return starts[i] + (starts[next]-starts[i])*share, starts[i+1] + (starts[next+1]-starts[i+1])*share
}

// Rounds moves what runs along the lines of a picture. It ends with a whole
// round and not in the middle of one: what is on its way always arrives.
type Rounds struct {
	at, until float32
	last      time.Time
}

// roundTick is the time between two frames of a picture.
const roundTick = 33 * time.Millisecond

// Start runs most more rounds, 0 for as long as going says, each as long as
// round. late is the largest delay [Rounds.Pass] is asked for.
func (r *Rounds) Start(w *gg.Window, id string, round time.Duration, most int, late float32, going func(*gg.Window) bool) {
	if r.at >= r.until+late {
		r.at = 0
	}
	r.until, r.last = float32(math.Ceil(float64(r.at)))+float32(most), w.Now()
	if most == 0 {
		r.until = float32(math.Inf(1))
	}
	if Reduced(w) {
		r.Stop(w, id)
		return
	}
	w.AnimationAdd(&gg.Animate{AnimID: id, Repeat: true, Delay: roundTick, Callback: func(_ *gg.Animate, w *gg.Window) {
		now := w.Now()
		// a window that was hidden goes on where it was
		r.at += float32(min(now.Sub(r.last), 3*roundTick)) / float32(round)
		r.last = now
		if !going(w) || r.at >= r.until+late {
			r.Stop(w, id)
		}
	}})
}

// Stop ends it at once; nothing is on its way then.
func (r *Rounds) Stop(w *gg.Window, id string) {
	w.AnimationRemove(id)
	r.at, r.until = 0, 0
}

// Pass is how far what starts delay rounds later is on its way, from 0 to 1;
// on is false while nothing is.
func (r *Rounds) Pass(delay float32) (t float32, on bool) {
	x := r.at - delay
	if x < 0 || x >= r.until {
		return 0, false
	}
	return x - float32(int(x)), true
}
