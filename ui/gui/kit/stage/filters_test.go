// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage_test

import (
	"slices"
	"testing"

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
		views := []gg.View{s.FilterButton("filters", "Filter", filters)}
		if chips := s.FilterChips(600, filters); chips != nil {
			views = append(views, chips)
		}
		return stage.Column(600, 8, views...)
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
