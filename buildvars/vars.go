// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package buildvars contains variables injected at build time.
package buildvars

import (
	"runtime/debug"
	"strings"

	"golang.org/x/mod/module"
)

// Version is set at link time via `-ldflags -X github.com/toeirei/keymaster/v2/buildvars.Version=...`.
// init replaces it with the short form [resolve] gives.
var Version string

func init() {
	info, _ := debug.ReadBuildInfo()
	Version = resolve(Version, info)
}

// resolve returns a short version: the injected one (first word, with a
// leading v), else the module version `go install` records (a tag, or the
// commit of a pseudo-version), else the VCS commit of a local build with *
// for a modified tree, else "dev".
func resolve(injected string, info *debug.BuildInfo) string {
	if f := strings.Fields(injected); len(f) > 0 && f[0] != "dev" && f[0] != "unknown" {
		return withV(f[0])
	}
	if info == nil {
		return "dev"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		v, dirty := strings.CutSuffix(v, "+dirty")
		if module.IsPseudoVersion(v) {
			if rev, err := module.PseudoVersionRev(v); err == nil {
				v = short(rev)
			}
		}
		if dirty {
			v += "*"
		}
		return v
	}
	var rev string
	var modified bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if rev == "" {
		return "dev"
	}
	if modified {
		return short(rev) + "*"
	}
	return short(rev)
}

func short(rev string) string { return rev[:min(7, len(rev))] }

func withV(v string) string {
	if v != "" && v[0] >= '0' && v[0] <= '9' {
		return "v" + v
	}
	return v
}
