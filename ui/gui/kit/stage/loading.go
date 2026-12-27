// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage

import (
	"math"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// logoLoading is a round of the logo while something loads, t from 0 to 1: a
// large ring that runs gets small and grows a shaft and teeth, the key becomes
// the K, and all of it goes back.
func logoLoading(t float32) logoPose {
	const runs, key, opens, open, shuts = .26, .44, .66, .76, .90
	ring := logoPose{ink: 1, x: 50, y: 50, r: 30, width: 9, foot: 50, from: -90, sweep: 100, armWidth: 11,
		arms: [2]logoArm{{x: 50, y: 59}, {x: 50, y: 75}}}
	switch {
	case t < runs:
		p := ring
		// it begins and ends at the top, as long as it was
		u := t / runs
		p.from += 720 * u
		p.sweep += 160 * float32(math.Sin(math.Pi*float64(u)))
		return p
	case t < key:
		p, q := ring, logoKey
		q.from = -90
		return grown(p.toward(q, smooth(part(t, runs, key))), part(t, runs+.09, key))
	case t < open:
		return logoAt(between(340, logoDone, part(t, key, opens)))
	case t < shuts:
		p := logoStill
		q := logoKey
		return p.toward(q, smooth(part(t, open, shuts)))
	default:
		p, q := logoKey, ring
		p.from = -90
		return grown(p.toward(q, smooth(part(t, shuts, 1))), 1-part(t, shuts, .95))
	}
}

// grown is the key p with its teeth as far out as t says: the shaft has to be
// there first.
func grown(p logoPose, t float32) logoPose {
	for i := range p.arms {
		p.arms[i].long = logoKey.arms[i].long * smooth(t)
		if p.foot < p.arms[i].y {
			p.arms[i].long = 0
		}
	}
	return p
}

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
	loadingRound, loadingPatience = 2800 * time.Millisecond, 350 * time.Millisecond
)

// Loading stands where something large is still loading: the logo, which moves
// for as long as it is in sight, over text.
func (s *Stage) Loading(id, text string, width float32) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		all := gg.StateMap[string, *loadingLogo](w, loadings, 0)
		l, ok := all.Get(id)
		if !ok {
			l = &loadingLogo{}
			all.Set(id, l)
		}
		l.drawn = w.Now()
		if !l.runs && !Reduced(w) {
			l.runs, l.last = true, w.Now()
			w.AnimationAdd(&gg.Animate{AnimID: loadings + ":" + id, Repeat: true, Delay: logoTick, Callback: func(_ *gg.Animate, w *gg.Window) {
				now := w.Now()
				l.at += min(now.Sub(l.last), 4*logoTick)
				l.last = now
				if now.Sub(l.drawn) > time.Second {
					w.AnimationRemove(loadings + ":" + id)
					all.Delete(id)
				}
			}})
		}
		mark := gg.Row(Bare(gg.ContainerCfg{Width: loadingSize, Height: loadingSize, Sizing: gg.FixedFixed}))
		switch over := l.at - loadingPatience; {
		case !l.runs:
			mark = s.logo(id+"_logo", loadingSize, logoStill)
		case over > 0:
			p := logoLoading(float32(over%loadingRound) / float32(loadingRound))
			p.ink = part(float32(over), 0, float32(Swift))
			mark = s.logo(id+"_logo", loadingSize, p)
		}
		return gg.Column(Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(12), HAlign: gg.HAlignCenter, Content: []gg.View{mark, s.Centered(text, s.Muted, SizeText, false, width)}}))
	})
}
