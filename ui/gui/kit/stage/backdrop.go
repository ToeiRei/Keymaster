// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file makes and draws the background patterns that can lie behind the
// pages.

package stage

import (
	"math"
	"math/rand/v2"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Backdrops are the patterns there are for what is behind a page, first the
// one that is none. [Glyphs] is not among them.
var Backdrops = []string{"", "grain", "glow", "contour", "dots", "grid", "plus", "weave"}

// backdropTile is how wide and high a pattern is before it repeats; its
// picture has twice as many pixels.
const backdropTile = 256

// backdrops are the pictures made so far, by pattern and theme; only the
// frame thread uses them.
var backdrops = map[string][]byte{}

const inUse = "stage.backdrop"

// UseBackdrop makes the pattern name the one of w, behind its pages and its
// [Frame]s; the window's view calls it each frame.
func UseBackdrop(w *gg.Window, name string) {
	gg.StateMap[string, string](w, inUse, 1).Set(inUse, name)
}

// BackdropOf is the pattern of w.
func BackdropOf(w *gg.Window) string {
	if m := gg.StateMapRead[string, string](w, inUse); m != nil {
		name, _ := m.Get(inUse)
		return name
	}
	return ""
}

// How much of the pattern is covered, of 255, so that it stays behind: less on
// a page, whose content is on cards, than in a [Frame], where much of it is on
// the ground itself.
const (
	PageVeil  = 84
	frameVeil = 212
)

// Backdrop is v, width by height, in front of the pattern name, of which veil
// says how much is covered.
func (s *Stage) Backdrop(name string, veil uint8, width, height float32, v gg.View) gg.View {
	c := Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Spacing: gg.NoSpacing, Content: []gg.View{v}})
	if name == Glyphs {
		// a press that nothing else has used
		c.OnMouseDown = func(ctx gg.EventCtx) {
			Wave(ctx.Window, ctx.Layout.Shape.X+ctx.Event.MouseX, ctx.Layout.Shape.Y+ctx.Event.MouseY)
		}
	}
	under := s.pattern(name, width, height, false)
	if under == nil {
		return gg.Column(c)
	}
	c.Color, c.Radius = s.Back, gg.NoRadius
	c.Color.A = veil
	over := gg.Column(c)
	return gg.Canvas(Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Clip: true, Radius: gg.NoRadius, Content: []gg.View{under, At(0, 0, over)}}))
}

// BackdropPreview is a piece of the pattern name.
func (s *Stage) BackdropPreview(name string, width, height float32) gg.View {
	c := Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Color: gg.CurrentTheme().ColorBackground, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(6), Clip: true})
	if v := s.pattern(name, width, height, true); v != nil {
		c.Content = []gg.View{v}
	}
	return gg.Row(c)
}

// pattern is the pattern name over an area, nil for none; a preview is a piece
// of it.
func (s *Stage) pattern(name string, width, height float32, preview bool) gg.View {
	if name == Glyphs {
		if v := s.glyphs(width, height, preview); v != nil {
			return v
		}
		// the closest there is
		name = "glow"
	}
	tile, w, h := float32(backdropTile), 2*backdropTile, 2*backdropTile
	switch name {
	case "contour":
		// its lines would show that they repeat
		tile, w, h = 2*backdropTile, 4*backdropTile, 4*backdropTile
	case "glow":
		w, h = 640, 400
	}
	key := "backdrop:" + name
	if s.Dark {
		key += ":dark"
	}
	pix, ok := backdrops[key]
	if !ok {
		pix = drawBackdrop(name, w, h, s.Dark)
		backdrops[key] = pix
	}
	if pix == nil {
		return nil
	}
	image := func(width, height float32) gg.View {
		return gg.Image(gg.ImageCfg{Src: gg.UseImage(key, w, h, pix), Width: width, Height: height})
	}
	if name == "glow" {
		return At(0, 0, image(width, height))
	}
	var tiles []gg.View
	for y := float32(0); y < height; y += tile {
		for x := float32(0); x < width; x += tile {
			tiles = append(tiles, At(x, y, image(tile, tile)))
		}
	}
	return gg.Canvas(Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Clip: true, Radius: gg.NoRadius, Content: tiles}))
}

// drawBackdrop is the picture of the pattern name, w by h pixels of NRGBA,
// that goes on without a seam; nil if there is no such pattern.
func drawBackdrop(name string, w, h int, dark bool) []byte {
	// the ink is that of the text, and hardly there
	ink, strength := [3]byte{24, 38, 72}, 1.
	if dark {
		ink, strength = [3]byte{214, 224, 246}, .8
	}
	pix := make([]byte, 4*w*h)
	put := func(x, y int, c [3]byte, alpha float64) {
		i := 4 * (y*w + x)
		pix[i], pix[i+1], pix[i+2], pix[i+3] = c[0], c[1], c[2], byte(255*max(0, min(1, alpha))+.5)
	}
	each := func(alpha func(x, y int) float64) {
		for y := range h {
			for x := range w {
				put(x, y, ink, strength*alpha(x, y))
			}
		}
	}
	// the same picture each time
	random := rand.New(rand.NewPCG(7, 41))
	switch name {
	case "grain":
		raw := make([]float64, w*h)
		for i := range raw {
			raw[i] = random.NormFloat64()
		}
		for y := range h {
			for x := range w {
				at := func(dx, dy int) float64 { return raw[(y+dy)%h*w+(x+dx)%w] }
				// grains are larger than a pixel
				n := .6*at(0, 0) + .4*(at(1, 0)+at(0, 1)+at(1, 1))
				c := ink
				if n > 0 == !dark {
					c = [3]byte{255, 255, 255}
					if dark {
						c = [3]byte{0, 0, 0}
					}
				}
				put(x, y, c, .048*strength*math.Abs(n))
			}
		}
	case "glow":
		type light struct {
			x, y, size, alpha float64
			c                 [3]byte
		}
		lights := []light{{.92, .02, .62, .15, [3]byte{70, 120, 240}}, {.05, .98, .55, .12, [3]byte{140, 96, 230}}, {.6, 1.05, .4, .08, [3]byte{40, 180, 190}}}
		for y := range h {
			for x := range w {
				var sum float64
				var c [3]float64
				for _, l := range lights {
					d := math.Hypot(float64(x)/float64(w)-l.x, (float64(y)/float64(h)-l.y)*.75) / l.size
					a := l.alpha * math.Pow(max(0, 1-d*d), 2)
					sum += a
					for i := range c {
						c[i] += a * float64(l.c[i])
					}
				}
				if sum == 0 {
					continue
				}
				// noise keeps the steps between so few shades out of sight
				put(x, y, [3]byte{byte(c[0] / sum), byte(c[1] / sum), byte(c[2] / sum)}, sum+(random.Float64()-.5)/255)
			}
		}
	case "contour":
		// hills that repeat, and a line at each height
		type wave struct{ k, l, size, phase float64 }
		waves := []wave{{1, 0, 1, .4}, {0, 1, .9, 2.1}, {1, 1, .7, 4}, {2, -1, .45, 1.2}, {1, 2, .4, 5.2}, {3, 1, .2, .7}, {-2, 3, .18, 3.3}}
		hills := make([]float64, w*h)
		for y := range h {
			for x := range w {
				for _, v := range waves {
					hills[y*w+x] += v.size * math.Cos(2*math.Pi*(v.k*float64(x)/float64(w)+v.l*float64(y)/float64(h))+v.phase)
				}
			}
		}
		const lines = 3.2
		each(func(x, y int) float64 {
			at := hills[y*w+x] * lines
			slope := math.Hypot(hills[y*w+(x+1)%w]*lines-at, hills[(y+1)%h*w+x]*lines-at)
			off := math.Abs(at-math.Round(at)) / max(slope, .002)
			return .085 * max(0, min(1, 1.7-off))
		})
	case "dots":
		const step = 32
		each(func(x, y int) float64 {
			d := math.Hypot(float64(x%step)-step/2+.5, float64(y%step)-step/2+.5)
			return .15 * max(0, min(1, 2.4-d))
		})
	case "grid":
		const step = 64
		each(func(x, y int) float64 {
			if x%step == 0 || y%step == 0 {
				return .1
			}
			return 0
		})
	case "plus":
		const step, arm = 64, 6
		each(func(x, y int) float64 {
			// every other row is shifted
			dx, dy := (x+y/step%2*step/2)%step-step/2, y%step-step/2
			if (dx == 0 || dx == 1) && dy >= -arm && dy <= arm+1 || (dy == 0 || dy == 1) && dx >= -arm && dx <= arm+1 {
				return .13
			}
			return 0
		})
	case "weave":
		// short strokes, across and down in turn
		const step = 32
		each(func(x, y int) float64 {
			a, b := x%step, y%step
			if (x/step+y/step)%2 == 1 {
				a, b = b, a
			}
			if a >= 5 && a < step-5 && b%8 >= 3 && b%8 < 5 {
				return .055
			}
			return 0
		})
	default:
		return nil
	}
	return pix
}
