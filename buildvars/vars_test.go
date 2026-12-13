// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package buildvars

import (
	"runtime/debug"
	"testing"
)

func TestResolve(t *testing.T) {
	vcs := func(rev, modified string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: rev}, {Key: "vcs.modified", Value: modified}}}
	}
	main := func(v string) *debug.BuildInfo { return &debug.BuildInfo{Main: debug.Module{Version: v}} }
	for _, tc := range []struct {
		name, injected string
		info           *debug.BuildInfo
		want           string
	}{
		{"goreleaser", "2.0.1", nil, "v2.0.1"},
		{"ci tag", "v2.0.1 (abcdef12)", nil, "v2.0.1"},
		{"ci branch", "abcdef12", nil, "abcdef12"},
		{"make dev falls through", "dev", vcs("0123456789abcdef", "false"), "0123456"},
		{"go install tag", "", main("v2.0.1"), "v2.0.1"},
		{"go install pseudo", "", main("v2.0.2-0.20261213120000-abcdef123456"), "abcdef1"},
		{"local tag dirty", "", main("v2.0.1+dirty"), "v2.0.1*"},
		{"local pseudo dirty", "", main("v2.0.2-0.20261213120000-abcdef123456+dirty"), "abcdef1*"},
		{"local clean", "", vcs("0123456789abcdef", "false"), "0123456"},
		{"local dirty", "", vcs("0123456789abcdef", "true"), "0123456*"},
		{"go run", "", main("(devel)"), "dev"},
		{"no info", "", nil, "dev"},
	} {
		if got := resolve(tc.injected, tc.info); got != tc.want {
			t.Errorf("%s: resolve(%q) = %q, want %q", tc.name, tc.injected, got, tc.want)
		}
	}
}
