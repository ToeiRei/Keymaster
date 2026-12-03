// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package linkselect

import (
	"slices"
	"testing"
)

func TestDiff(t *testing.T) {
	options := []Option{
		{ID: 10, Linked: true},  // stays linked
		{ID: 11, Linked: true},  // gets unchecked
		{ID: 12, Linked: false}, // gets checked
		{ID: 13, Linked: false}, // stays unlinked
	}
	in := map[string]bool{rowId(0): true, rowId(1): false, rowId(2): true, rowId(3): false}

	add, remove := Diff(options, in)
	if !slices.Equal(add, []int{12}) || !slices.Equal(remove, []int{11}) {
		t.Fatalf("add=%v remove=%v, want add=[12] remove=[11]", add, remove)
	}
}
