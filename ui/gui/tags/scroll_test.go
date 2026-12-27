// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that the rule list keeps its place while a rule opens and
// closes.

package tags

import (
	"context"
	"fmt"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

// The list stays where it is while a rule opens and closes, however few groups
// it has and wherever the rule is.
func TestOpeningARuleKeepsThePlace(t *testing.T) {
	for _, groups := range []int{1, 5, 40} {
		cl := testui.NewClient()
		for i := range 40 {
			if _, err := cl.CreateRule(context.Background(), client.Rule{PublicKeyTag: fmt.Sprintf("k:%02d", i%groups), AccountTag: fmt.Sprintf("a:%02d", i)}); err != nil {
				t.Fatal(err)
			}
		}
		p := NewRules(cl)
		w := rulePage(t, p)
		list := kittest.ID(t, w, ruleRows)
		for _, share := range []float32{.5, 1} {
			w.ScrollVerticalToPct(list, share)
			w.TestRender(nil)
			w.TestRender(nil)
			at := w.ScrollVerticalOffset(list)
			if at >= 0 {
				t.Fatalf("%d groups: nothing to scroll", groups)
			}
			clicked := 0
			for _, r := range p.shown() {
				row := ruleRowID(r.rule.Id)
				// open and closed again; what is out of sight cannot be clicked
				for kittest.Shown(w, row) && w.TestClick(kittest.ID(t, w, row)) == nil {
					for i := range 12 {
						w.TestRender(nil)
						if now := w.ScrollVerticalOffset(list); now != at {
							t.Fatalf("%d groups, %s, frame %d: at %g, was %g", groups, row, i, now, at)
						}
					}
					if clicked++; clicked%2 == 0 {
						break
					}
				}
			}
			if clicked < 2 {
				t.Fatalf("%d groups: no rule in sight", groups)
			}
		}
	}
}
