// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package api_test

import (
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/api"
)

func TestChangeTags(t *testing.T) {
	for _, tc := range []struct {
		name              string
		have, add, remove []string
		want              []string
	}{
		{"add", []string{"a"}, []string{"b"}, nil, []string{"a", "b"}},
		{"add normalizes and dedupes", []string{"a"}, []string{" A ", "B"}, nil, []string{"a", "b"}},
		{"remove", []string{"a", "b"}, nil, []string{"a"}, []string{"b"}},
		{"remove absent", []string{"a"}, nil, []string{"x"}, []string{"a"}},
		{"both", []string{"a", "b"}, []string{"c"}, []string{"a"}, []string{"b", "c"}},
	} {
		got, err := api.ChangeTags(tc.have, tc.add, tc.remove)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v %v, want %v", tc.name, got, err, tc.want)
		}
	}
	if _, err := api.ChangeTags(nil, []string{"bad tag"}, nil); err == nil {
		t.Error("an invalid tag must fail")
	}
}
