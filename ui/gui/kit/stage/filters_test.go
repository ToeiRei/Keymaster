// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that the filter menu stays open and that filter chips
// appear and go as expected.

package stage_test

import (
	"slices"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

func TestFiltersStayOpenAndEndFromTheirChip(t *testing.T) {
	var state, tag []string
	filters := func() []stage.Picker {
		return []stage.Picker{
			{ID: "state", Label: "State", Values: state, Many: true, Options: []stage.Option{{Value: "ok", Label: "OK"}, {Value: "bad", Label: "Bad"}}, Pick: func(_ *gg.Window, vs []string) { state = vs }},
			{ID: "tag", Label: "Tag", Values: tag, Many: true, Options: []stage.Option{{Value: "ci", Label: "ci"}}, Pick: func(_ *gg.Window, vs []string) { tag = vs }},
		}
	}
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		s := stage.New(w)
		return s.WithChips("list", 600, s.FilterButton("filters", "Filter", filters), filters)
	})
	w.TestRender(nil)
	kittest.Click(t, w, "filters")
	w.TestRender(nil)
	kittest.Click(t, w, stage.FilterRowID("state"))
	w.TestRender(nil)
	kittest.Click(t, w, stage.OptionID(0))
	w.TestRender(nil)
	kittest.Click(t, w, stage.OptionID(1))
	w.TestRender(nil)
	if !slices.Equal(state, []string{"ok", "bad"}) || tag != nil {
		t.Fatalf("state %v, tag %v", state, tag)
	}
	stage.ClosePopups(w)
	w.TestRender(nil)
	kittest.Click(t, w, stage.FilterOffID("state"))
	w.TestRender(nil)
	if len(state) != 0 || kittest.Shown(w, stage.FilterChipID("state")) {
		t.Fatalf("still filtered by %v", state)
	}
}

// The list below glides down for the first filter and up after the last one.
func TestTheLineOfFiltersMakesRoom(t *testing.T) {
	set := map[string]bool{}
	filters := func() []stage.Picker {
		var out []stage.Picker
		for _, id := range []string{"state", "tag"} {
			p := stage.Picker{ID: id, Label: id, Many: true, Options: []stage.Option{{Value: "a", Label: "A long name"}}, Pick: func(*gg.Window, []string) { delete(set, id) }}
			if set[id] {
				p.Values = []string{"a"}
			}
			out = append(out, p)
		}
		return out
	}
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		row := func(id string) gg.View {
			return gg.Row(stage.Bare(gg.ContainerCfg{ID: id, Width: 20, Height: 20, Sizing: gg.FixedFixed}))
		}
		return stage.Column(600, 0, stage.New(w).WithChips("list", 600, row("bar"), filters, row("more")), row("below"))
	})
	stage.Still(w, false)
	at := func(id string) (x, y float32) {
		l, ok := w.TestRender(nil).FindByID(kittest.ID(t, w, id))
		if !ok {
			t.Fatalf("no %s", id)
		}
		return l.Shape.X, l.Shape.Y
	}
	// glides tells where value was before, on the way and in the end
	glides := func(what string, value func() float32, change func()) (from, to float32) {
		t.Helper()
		from = value()
		change()
		last, between := value(), 0
		steps := []float32{last}
		for range 24 {
			w.TestStep(16 * time.Millisecond)
			last = value()
			steps = append(steps, last)
		}
		for _, v := range steps {
			if v > min(from, last)+1 && v < max(from, last)-1 {
				between++
			}
		}
		for i := 1; i < len(steps); i++ {
			if d := (steps[i] - steps[i-1]) * (last - from); d < -.01 {
				t.Errorf("%s goes back: %v", what, steps)
				break
			}
		}
		if between < 3 {
			t.Errorf("%s jumps from %v: %v", what, from, steps)
		}
		return from, last
	}
	below := func() float32 { _, y := at("below"); return y }
	more := func() float32 { x, _ := at("more"); return x }
	closed, open := glides("the line", below, func() { set["state"] = true })
	one, two := glides("a second chip", more, func() { set["tag"] = true })
	if got := below(); got != open || open <= closed || two <= one {
		t.Fatalf("line %v to %v, now %v; chips %v to %v", closed, open, got, one, two)
	}
	if _, end := glides("without the first chip", more, func() { delete(set, "state") }); end >= two {
		t.Errorf("no room taken back: %v", end)
	}
	if _, end := glides("the closing line", below, func() { delete(set, "tag") }); end != closed {
		t.Errorf("ends at %v, not %v", end, closed)
	}
	if kittest.Shown(w, stage.FilterChipID("tag")) {
		t.Error("the chip is still there")
	}
}
