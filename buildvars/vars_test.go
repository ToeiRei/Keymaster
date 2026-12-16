// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package buildvars

import (
	"runtime/debug"
	"testing"
)

func TestResolve(t *testing.T) {
	const sha = "60469d87016d3947a2842bcb79f46febace60bb0"
	const pseudo = "v2.1.1-0.20261201120000-abcdef123456"
	info := func(version string, settings ...string) *debug.BuildInfo {
		bi := &debug.BuildInfo{Main: debug.Module{Version: version}}
		for i := 0; i+1 < len(settings); i += 2 {
			bi.Settings = append(bi.Settings, debug.BuildSetting{Key: settings[i], Value: settings[i+1]})
		}
		return bi
	}
	vcs := func(version, modified string) *debug.BuildInfo {
		return info(version, "vcs.revision", sha, "vcs.time", "2026-12-16T11:59:10Z", "vcs.modified", modified)
	}
	for _, tc := range []struct {
		name     string
		injected build
		info     *debug.BuildInfo
		want     build
	}{
		{"goreleaser", build{"2.1.0", "", "60469d8", "2026-12-16T12:00:00Z"}, nil, build{"v2.1.0", "v2.1.0", "60469d8", "2026-12-16T12:00:00Z"}},
		{"injected wins", build{"2.1.0", "", "abc123", "2026-01-01T00:00:00Z"}, vcs("v9.9.9", "true"), build{"v2.1.0", "v2.1.0", "abc123", "2026-01-01T00:00:00Z"}},
		{"ci tag", build{"v2.1.0 (60469d87)", "", "60469d87", ""}, nil, build{"v2.1.0", "v2.1.0", "60469d8", ""}},
		{"ci branch", build{"", "", "60469d87", ""}, nil, build{"60469d8", "60469d8", "60469d8", ""}},
		{"make dev falls through", build{"dev", "", "dev", ""}, vcs("(devel)", "false"), build{"60469d8", "60469d8", "60469d8", "2026-12-16T11:59:10Z"}},
		{"go build tag", build{}, vcs("v2.1.0", "false"), build{"v2.1.0", "v2.1.0", "60469d8", "2026-12-16T11:59:10Z"}},
		{"go build tag dirty", build{}, vcs("v2.1.0+dirty", "true"), build{"v2.1.0*", "v2.1.0+dirty", "60469d8*", "2026-12-16T11:59:10Z"}},
		{"go build untagged", build{}, vcs(pseudo, "false"), build{"abcdef1", pseudo, "60469d8", "2026-12-16T11:59:10Z"}},
		{"go install tag", build{}, info("v2.1.0"), build{"v2.1.0", "v2.1.0", "", ""}},
		{"go install pseudo", build{}, info(pseudo), build{"abcdef1", pseudo, "abcdef1", "2026-12-01T12:00:00Z"}},
		{"dependency", build{}, &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Deps: []*debug.Module{{Path: "github.com/toeirei/keymaster/v2", Version: "v2.1.0"}}}, build{"v2.1.0", "v2.1.0", "", ""}},
		{"go run", build{}, info("(devel)"), build{"dev", "dev", "", ""}},
		{"no info", build{}, nil, build{"dev", "dev", "", ""}},
	} {
		if got := resolve(tc.injected, tc.info); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
