// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage

import (
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// logoLoading is a round of the logo while something loads, t from 0 to 1: a
// large ring that runs closes, gets small and grows a shaft and teeth; the key
// becomes the K, and all of it goes back. Every step begins before the one
// ahead of it is over and the ring never stops to run, so that nothing halts.
func logoLoading(t float32) logoPose {
	const (
		// it runs four times around, with what its opening adds
		around, short = 1440, 100
		middle, large = 50, 30
	)
	closed, opened := glide(part(t, .08, .27)), glide(part(t, .84, 1))
	// there is how much of a step has been made that is taken back later
	there := func(from, to, back, gone float32) float32 {
		return glide(part(t, from, to)) * (1 - glide(part(t, back, gone)))
	}
	small, aside := there(.16, .42, .78, .98), there(.44, .64, .68, .84)
	p := logoPose{ink: 1, sweep: between(short, 360, closed-opened), width: between(9, logoKey.width, small), armWidth: logoKey.armWidth}
	// what the ring loses it loses at its end, so its head never runs back
	p.from = -90 + (around-360+short)*t + (360-short)*opened
	p.x = between(between(middle, logoKey.x, small), logoStill.x, aside)
	p.y = between(middle, logoKey.y, small)
	p.r = between(large, logoKey.r, small)
	p.foot = p.y + p.r + (logoKey.foot-logoKey.y-logoKey.r)*there(.24, .44, .73, .87)
	for i := range p.arms {
		late := .03 * float32(i)
		a, b := logoKey.arms[i], logoStill.arms[i]
		out, open := there(.32+late, .47+late, .69, .81), there(.45+late, .65+late, .67, .81)
		// a tooth stays at the shaft
		a.x += p.x - logoKey.x
		p.arms[i] = logoArm{between(a.x, b.x, open), min(between(a.y, b.y, open), p.foot), between(a.angle, b.angle, open), between(a.long, b.long, open) * out, open}
	}
	return p
}

// glide begins and ends without a jolt.
func glide(t float32) float32 { return t * t * t * (10 - 15*t + 6*t*t) }

// loadings are the [Stage.Loading] in sight, with how long they are.
const loadings = "stage.loadings"

type loadingLogo struct {
	at          time.Duration
	last, drawn time.Time
	runs        bool
}

const (
	loadingSize = 56
	// loadingRound is one round, loadingPatience how long it takes until there
	// is something to see: what loads fast is not to flash.
	loadingRound, loadingPatience = 4800 * time.Millisecond, 350 * time.Millisecond
)

// pose is that of now; there is none yet while it is patient.
func (l *loadingLogo) pose() (logoPose, bool) {
	over := l.at - loadingPatience
	if over <= 0 {
		return logoPose{}, false
	}
	p := logoLoading(float32(over%loadingRound) / float32(loadingRound))
	p.ink = part(float32(over), 0, float32(Swift))
	return p, true
}

// run moves l with every picture of the display, until it is out of sight.
func (l *loadingLogo) run(w *gg.Window, id string) {
	if l.runs {
		return
	}
	all := gg.StateMap[string, *loadingLogo](w, loadings, 0)
	all.Set(id, l)
	l.runs, l.last, l.drawn = true, w.Now(), w.Now()
	w.AnimationAdd(&gg.Animate{AnimID: loadings + ":" + id, Repeat: true, Delay: everyFrame, Refresh: gg.AnimationRefreshRenderOnly, Callback: func(_ *gg.Animate, w *gg.Window) {
		now := w.Now()
		l.at += min(now.Sub(l.last), 4*logoTick)
		l.last = now
		if now.Sub(l.drawn) > time.Second {
			l.runs = false
			w.AnimationRemove(loadings + ":" + id)
			all.Delete(id)
		}
	}})
}

// Loading stands where something large is still loading: the logo, which moves
// for as long as it is in sight, over text.
func (s *Stage) Loading(id, text string, width float32) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		mark := s.logo(id+"_logo", loadingSize, logoStill)
		if !Reduced(w) {
			l, ok := gg.StateMap[string, *loadingLogo](w, loadings, 0).Get(id)
			if !ok {
				l = &loadingLogo{}
			}
			l.run(w, id)
			mark = s.logoMoving(id+"_logo", loadingSize, func() (logoPose, bool) {
				l.drawn = w.Now()
				l.run(w, id)
				return l.pose()
			})
		}
		return gg.Column(Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(12), HAlign: gg.HAlignCenter, Content: []gg.View{mark, s.Centered(text, s.Muted, SizeText, false, width)}}))
	})
}
