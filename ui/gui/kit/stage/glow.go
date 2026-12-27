// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file fades hover colors and tooltips in and out.

package stage

import (
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Glow is gg.Row with the hover color of c fading in and out. It is for what
// is pressed, such as a button; the rows of a list, which the pointer runs
// along, have theirs at once. c needs an ID.
func Glow(c gg.ContainerCfg) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		if c.Hover.Color.IsSet() {
			id := w.EffID(c.ID)
			c.Color = Toward(c.Color, c.Hover.Color, near(w, id))
			c.Hover.Color = gg.Color{}
		}
		return gg.Row(c)
	})
}

// near is how far the control id has taken the look of being pointed at.
func near(w *gg.Window, id string) float32 { return nearIn(w, id, Quick) }

// nearIn is [near] for a look that takes d, such as one that moves something.
func nearIn(w *gg.Window, id string, d time.Duration) float32 {
	key, to := "glow:"+id, float32(0)
	if w.IsHovered(id) {
		to = 1
	}
	all := motionsOf(w)
	m, ok := all.Get(key)
	switch {
	case !ok && to == 0:
		return 0
	case !ok:
		Begin(w, key)
	case to == 0 && m.to == 0 && m.t >= 1:
		// most controls are never pointed at again soon
		all.Delete(key)
		return 0
	}
	return Move(w, key, to, d)
}

// Toward is a on its way to b; what is not seen has no color to come from.
func Toward(a, b gg.Color, p float32) gg.Color {
	if a.A == 0 {
		return Faint(b, p)
	}
	c := blend(a, b, p)
	c.A = uint8(between(float32(a.A), float32(b.A), p) + .5)
	return c
}

// Faint is c with the share p of its opacity.
func Faint(c gg.Color, p float32) gg.Color {
	return gg.RGBA(c.R, c.G, c.B, uint8(float32(c.A)*p+.5))
}

// tips is which tooltip shows, "" for none since left.
type tips struct {
	id   string
	left time.Time
}

const (
	tipState = "stage.tips"
	// tipWarm is how soon after one tooltip the next is there at once: who
	// looks along some controls compares them.
	tipWarm = 250 * time.Millisecond
	// tipApart is the room between a tooltip and its control.
	tipApart = 5
)

// tip is how far the tooltip id has come in, which is asked for each frame
// whether it shows or not.
func tip(w *gg.Window, id string, shown bool) float32 {
	all := gg.StateMap[string, *tips](w, tipState, 1)
	t, ok := all.Get(tipState)
	if !ok {
		if !shown {
			return 0
		}
		t = &tips{}
		all.Set(tipState, t)
	}
	switch {
	case !shown:
		if t.id == id {
			t.id, t.left = "", time.Now()
		}
		return 0
	case t.id != id:
		if t.id == "" && time.Since(t.left) > tipWarm {
			Begin(w, tipState)
		}
		t.id = id
	}
	return Move(w, tipState, 1, Quick)
}

// hint is a view of gg.WithTooltip whose tooltip fades in.
type hint struct {
	id string
	v  gg.View
	// says is in the tooltip in place of its text
	says gg.View
}

// GenerateLayout draws the view; the tooltip is what comes after it.
func (h hint) GenerateLayout(w *gg.Window) gg.Layout {
	l := h.v.GenerateLayout(w)
	shown := len(l.Children) > 1
	p := tip(w, w.EffID(h.id), shown)
	if shown {
		card := &l.Children[len(l.Children)-1]
		// it would lie over the end of what it explains
		card.Shape.FloatOffsetX, card.Shape.FloatOffsetY = 0, tipApart
		if h.says != nil {
			card.Children = []gg.Layout{gg.GenerateViewLayout(h.says, w)}
		}
		if p < 1 {
			fade(card, p)
		}
	}
	return l
}
