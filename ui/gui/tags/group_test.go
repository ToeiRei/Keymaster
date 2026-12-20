// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"fmt"
	"testing"

	"github.com/toeirei/keymaster/v2/i18n"
)

func TestGroupingsPlaceTagsAndPrefixes(t *testing.T) {
	i18n.SetLang("en")
	gs := Groupings(func(ts []string) []string { return ts })
	for _, c := range []struct {
		g    int
		tags []string
		want string
	}{
		{0, []string{"os:debian", "lab"}, "[[{os:debian false}] [{lab false}]]"},
		{0, nil, "[[{Untagged true}]]"},
		{1, []string{"os:debian", "lab"}, "[[{os false} {debian false}] [{No prefix true} {lab false}]]"},
		{1, nil, "[[{Untagged true} {Untagged true}]]"},
	} {
		if got := fmt.Sprint(gs[c.g].Paths(c.tags)); got != c.want {
			t.Errorf("%s of %v: %s, want %s", gs[c.g].Label, c.tags, got, c.want)
		}
	}
}
