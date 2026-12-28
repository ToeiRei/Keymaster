// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package buildvars

import (
	"runtime/debug"
	"strings"
	"time"

	"golang.org/x/mod/module"
)

// Version, Commit and Date may be set at link time via
// `-ldflags -X github.com/toeirei/keymaster/v2/buildvars.<Name>=...`.
// init fills in what is missing from the build info and normalizes them.
var (
	// Version is the short version for tight spaces: a tag (with * for a
	// modified tree), else the short commit, else "dev".
	Version = "2.2.0-dev"
	// Full is the version as built: a tag, a pseudo-version or the short
	// commit, with +dirty for a modified tree, else "dev".
	Full string
	// Commit is the short commit with * for a modified tree; empty if unknown.
	Commit string
	// Date is the commit or build time (RFC 3339); empty if unknown.
	Date string
)

func init() {
	info, _ := debug.ReadBuildInfo()
	b := resolve(build{Version, "", Commit, Date}, info)
	Version, Full, Commit, Date = b.version, b.full, b.commit, b.date
}

type build struct {
	version, full, commit, date string
}

// resolve takes the injected version, commit and date (full is ignored) and
// fills in the rest from info, which may be nil. Injected values win.
func resolve(injected build, info *debug.BuildInfo) build {
	var b build
	b.full = known(injected.version)
	if b.full != "" {
		b.full = withV(b.full)
	}
	if c := known(injected.commit); c != "" {
		b.commit = shortRev(c)
	}
	b.date = injected.date

	var rev, revTime string
	var modified bool
	if info != nil {
		if b.full == "" {
			b.full = moduleVersion(info)
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.time":
				revTime = s.Value
			case "vcs.modified":
				modified = s.Value == "true"
			}
		}
	}
	// A pseudo-version (go install module@branch or @sha) names its commit and time.
	if v, dirty := strings.CutSuffix(b.full, "+dirty"); rev == "" && module.IsPseudoVersion(v) {
		rev, _ = module.PseudoVersionRev(v)
		modified = dirty
		if t, err := module.PseudoVersionTime(v); err == nil {
			revTime = t.UTC().Format(time.RFC3339)
		}
	}
	if b.commit == "" && rev != "" {
		b.commit = shortRev(rev)
		if modified {
			b.commit += "*"
		}
	}
	if b.date == "" {
		b.date = revTime
	}

	switch {
	case b.full != "":
		b.version = shortVersion(b.full)
	case b.commit != "":
		b.full, b.version = b.commit, b.commit
	default:
		b.full, b.version = "dev", "dev"
	}
	return b
}

// known returns the first word of an injected value, or "" for none, "dev"
// or "unknown".
func known(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 || f[0] == "dev" || f[0] == "unknown" {
		return ""
	}
	return f[0]
}

// moduleVersion returns the version go build or go install recorded for
// keymaster, or "" for none.
func moduleVersion(info *debug.BuildInfo) string {
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	for _, dep := range info.Deps {
		if dep.Path == "github.com/toeirei/keymaster/v2" && dep.Version != "" {
			return dep.Version
		}
	}
	return ""
}

// shortVersion turns a pseudo-version into its short commit and +dirty into *.
func shortVersion(full string) string {
	v, dirty := strings.CutSuffix(full, "+dirty")
	if module.IsPseudoVersion(v) {
		if rev, err := module.PseudoVersionRev(v); err == nil {
			v = shortRev(rev)
		}
	}
	if dirty {
		v += "*"
	}
	return v
}

func shortRev(rev string) string { return rev[:min(7, len(rev))] }

func withV(v string) string {
	if v != "" && v[0] >= '0' && v[0] <= '9' {
		return "v" + v
	}
	return v
}
