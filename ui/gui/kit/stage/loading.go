// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the moving logo shown while something large is still
// loading.

package stage

import (
	"math"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// logoLoading is a round of the logo while something loads, at ms: a large ring
// runs for one and a half turns, closes, gets small and grows a shaft and teeth, and the key becomes
// the K. Then its arms run off, tip first, and pull the key behind them, until
// both are the ring that runs. Every step begins before the one
// ahead of it is over, so that nothing halts.
func logoLoading(ms float32) logoPose {
	if ms >= loadingOff-loadingSwing {
		return logoRunning(ms)
	}
	const middle, late = 50, 144
	step := func(from, to float32) float32 { return glide(part(ms-loadingSpin, from, to)) }
	small, aside := step(770, 2020), step(2110, 3070)
	p := logoPose{ink: 1, from: -90 + loadingTurn*ms, sweep: between(loadingArc, 360, step(380, 1300)), width: between(loadingWidth, logoKey.width, small), armWidth: logoKey.armWidth}
	p.x = between(between(middle, logoKey.x, small), logoStill.x, aside)
	p.y = between(middle, logoKey.y, small)
	p.r = between(loadingRing, logoKey.r, small)
	p.foot = p.y + p.r + (logoKey.foot-logoKey.y-logoKey.r)*step(1150, 2110)
	for i := range p.arms {
		wait := late * float32(i)
		a, b := logoKey.arms[i], logoStill.arms[i]
		out, open := step(1540+wait, 2260+wait), step(2160+wait, 3120+wait)
		// a tooth stays at the shaft
		a.x += p.x - logoKey.x
		p.arms[i] = logoArm{between(a.x, b.x, open), min(between(a.y, b.y, open), p.foot), between(a.angle, b.angle, open), between(a.long, b.long, open) * out, open}
	}
	return p
}

const (
	// loadingSpin is how long the ring only runs, loadingLong one round; the
	// arms run off at loadingOff, after a swing.
	loadingSpin, loadingSwing = 2200, 240
	loadingOff, loadingLong   = loadingSpin + 3650, loadingSpin + 4770
	// the ring that runs: its radius and width, how much of it is there, and
	// how far it turns in a millisecond, in degrees
	loadingRing, loadingWidth, loadingArc, loadingTurn = 30, 9, 100, .246
	// loadingArms is the part of it that was the arms; the rest was the key.
	loadingArms = 40
)

// logoRunning is the end of the round, from the K to the ring. All lines are
// straight or arcs at any time, so there is no corner to be pulled around.
func logoRunning(ms float32) logoPose {
	step := func(from, to float32) float32 { return glide(part(ms, from, to)) }
	const follows, there = loadingLong - 790, loadingLong - 60
	still := logoStill
	tip := 360 + loadingArc - 90 + loadingTurn*(ms-loadingLong)
	p := logoPose{ink: 1, armWidth: between(still.armWidth, loadingWidth, step(loadingOff+300, loadingLong))}
	// the arms fold behind their tip, which goes to the ring
	f, spread := step(loadingOff, loadingOff+640), 1-step(loadingOff+60, loadingOff+560)
	back := 3 * step(loadingOff-loadingSwing, loadingOff) * (1 - step(loadingOff, loadingOff+300))
	x, y := onLoadingRing(tip)
	for _, a := range still.arms {
		b := bow{x: between(a.x+back, x, f), y: between(a.y, y, f), angle: between(360, tip+270, f) + a.angle*spread, bend: f / loadingRing, long: between(a.long, onRing(loadingArms), f)}
		p.loose = append(p.loose, logoThread{b.points(), 1 - step(loadingLong-520, loadingLong)})
	}
	// the key follows with its ring ahead, which goes into the line
	g := step(follows, there)
	x, y = onLoadingRing(tip - loadingArms)
	r := still.r * (1 - g)
	x, y = between(still.x, x, g), between(still.y, y, g)
	shaft := bow{x: x, y: y, angle: between(90, tip-loadingArms-90, g), bend: g / loadingRing, skip: r, long: between(still.foot-still.y, onRing(loadingArc-loadingArms), g)}
	p.loose = append(p.loose, logoThread{points: shaft.points()}, logoThread{points: ring(x, y, r, 0, 360)})
	return p
}

func onLoadingRing(degrees float32) (x, y float32) {
	sin, cos := math.Sincos(float64(degrees) * math.Pi / 180)
	return 50 + loadingRing*float32(cos), 50 + loadingRing*float32(sin)
}

// onRing is how long so many degrees of the ring are.
func onRing(degrees float32) float32 { return degrees * loadingRing * math.Pi / 180 }

// bow is a line from a point in the direction angle, in degrees, that bends
// alike all along: 0 is straight, 1 divided by a radius an arc. What is nearer
// to the point than skip is not there.
type bow struct{ x, y, angle, bend, skip, long float32 }

func (b bow) points() []float32 {
	const parts = 32
	at := func(far float32) (float32, float32) {
		// the chord to there
		half := float64(b.bend*far) / 2
		chord := float64(far)
		if half > 1e-4 {
			chord *= math.Sin(half) / half
		}
		sin, cos := math.Sincos(float64(b.angle)*math.Pi/180 - half)
		return b.x + float32(chord*cos), b.y + float32(chord*sin)
	}
	out := make([]float32, 0, 2*parts+2)
	for i := range parts + 1 {
		x, y := at(between(b.skip, b.long, float32(i)/parts))
		out = append(out, x, y)
	}
	return out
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
	loadingRound, loadingPatience = loadingLong * time.Millisecond, 350 * time.Millisecond
)

// pose is that of now; there is none yet while it is patient.
func (l *loadingLogo) pose() (logoPose, bool) {
	over := l.at - loadingPatience
	if over <= 0 {
		return logoPose{}, false
	}
	p := logoLoading(float32((over % loadingRound).Microseconds()) / 1000)
	// it grows out of a point
	grown := ease(part(float32(over), 0, float32(Gone)))
	p.r, p.width, p.foot = p.r*grown, p.width*grown, p.foot-p.r*(1-grown)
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
