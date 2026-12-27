// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests changing tags where they are shown.

package tags

import (
	"context"
	"slices"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

// A tag picked while the last one is saved or the list loads is saved too.
func TestTagsPickedInARowAreAllSaved(t *testing.T) {
	w := kittest.Window(t, nil, func(*gg.Window) gg.View { return gg.Row(gg.ContainerCfg{ID: "page"}) })
	saved, on, done := make(chan string, 3), make(chan struct{}), 0
	e := Editable{ID: "tags", Busy: func() bool { return true }, Risk: func(string) string { return "" },
		Save: func(_ context.Context, add, remove []string) error {
			<-on
			saved <- add[0]
			return nil
		}, Done: func(*gg.Window) { done++ }}
	for _, tag := range []string{"a", "b", "c"} {
		e.change(w, []string{tag}, nil)
	}
	e.remove(w, "a")
	close(on)
	kittest.Pump(t, w, func() bool { return done == 3 })
	close(saved)
	var got []string
	for tag := range saved {
		got = append(got, tag)
	}
	if !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("saved %v", got)
	}
}
