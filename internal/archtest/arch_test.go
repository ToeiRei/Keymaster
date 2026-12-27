// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package archtest guards the dependency direction between layers.
package archtest_test

import (
	"os/exec"
	"strings"
	"testing"
)

const mod = "github.com/toeirei/keymaster/v2/"

var drivers = []string{"github.com/go-sql-driver/", "github.com/jackc/pgx", "modernc.org/sqlite"}

type rule struct {
	name      string
	packages  []string
	skip      []string
	forbidden []string
}

var rules = []rule{
	{
		"api, client and connectors have no presentation or persistence deps",
		[]string{mod + "api/...", mod + "client/...", mod + "connector/...", mod + "i18n", mod + "locales", mod + "util/..."},
		[]string{mod + "client/clienttest"}, // brings its own databases
		append([]string{mod + "ui/", mod + "config", mod + "core", "charm.land/", "github.com/charmbracelet/", "github.com/spf13/", "github.com/uptrace/bun"}, drivers...),
	},
	{
		"config has no presentation or persistence deps",
		[]string{mod + "config"},
		nil,
		append([]string{mod + "ui/", mod + "client", "charm.land/", "github.com/charmbracelet/", "github.com/uptrace/bun"}, drivers...),
	},
	{
		"connector does not know the contract or its users",
		[]string{mod + "connector/..."},
		nil,
		[]string{mod + "api", mod + "client", mod + "core"},
	},
	{
		"api knows neither side of it",
		[]string{mod + "api/..."},
		nil,
		[]string{mod + "client", mod + "core", mod + "server"},
	},
	{
		"the contract does not depend on its wire format",
		[]string{mod + "api"},
		nil,
		[]string{mod + "api/rpc", "connectrpc.com/", "google.golang.org/protobuf"},
	},
	{
		"server knows only the contract",
		[]string{mod + "server/..."},
		nil,
		append([]string{mod + "client", mod + "core", mod + "config", mod + "ui/", "github.com/uptrace/bun"}, drivers...),
	},
	{
		"a client of a server needs no connector",
		[]string{mod + "client/remote"},
		nil,
		[]string{mod + "connector/", mod + "server"},
	},
	{
		"core knows neither clients nor frontends",
		[]string{mod + "core/..."},
		nil,
		[]string{mod + "client", mod + "server", mod + "ui/", "charm.land/", "github.com/charmbracelet/"},
	},
	{
		"web only embeds what is built",
		[]string{mod + "web"},
		nil,
		[]string{mod},
	},
	{
		"errcat depends on the standard library only",
		[]string{mod + "internal/errcat"},
		nil,
		[]string{mod, "github.com/", "golang.org/", "gopkg.in/"},
	},
	{
		"tui talks to the client interface only",
		[]string{mod + "ui/tui/..."},
		[]string{mod + "ui/tui/maintest"},
		append([]string{mod + "ui/cli", mod + "core", mod + "server", "github.com/uptrace/bun", "github.com/spf13/", "github.com/go-gui-org/"}, drivers...),
	},
	{
		"gui talks to the client interface only",
		[]string{mod + "ui/gui/..."},
		nil,
		append([]string{mod + "ui/cli", mod + "ui/tui", mod + "core", mod + "server", "github.com/uptrace/bun", "github.com/spf13/", "charm.land/"}, drivers...),
	},
}

type ownership struct {
	libs   []string
	owners []string
}

var owned = []ownership{
	{
		[]string{"charm.land/", "github.com/charmbracelet/x/", "github.com/atotto/clipboard"},
		[]string{mod + "ui/tui"},
	},
	{
		[]string{"github.com/go-gui-org/"},
		[]string{mod + "ui/gui"},
	},
	{
		[]string{"github.com/spf13/cobra"},
		[]string{mod + "ui/cli"},
	},
	{
		// The console handler renders with charm; only the composition root
		// wires logging up, every other layer logs through log/slog.
		[]string{"github.com/charmbracelet/log", mod + "internal/logging"},
		[]string{mod + "internal/logging", mod + "ui/cli"},
	},
	{
		[]string{"connectrpc.com/", "google.golang.org/protobuf", mod + "api/rpc"},
		// core's tests run the scenarios through client and server
		[]string{mod + "api/rpc", mod + "server", mod + "client/remote", mod + "core"},
	},
	{
		[]string{"github.com/spf13/pflag", "github.com/spf13/viper"},
		[]string{mod + "ui/cli", mod + "config"},
	},
}

type allowlist struct {
	packages []string
	skip     []string
	allowed  []string
}

var internalImports = []allowlist{
	{
		[]string{mod + "ui/tui/..."},
		[]string{mod + "ui/tui/maintest"}, // a test program that opens the core
		[]string{mod + "ui/tui", mod + "util", mod + "client", mod + "i18n", mod + "buildvars"},
	},
	{
		[]string{mod + "ui/gui/..."},
		nil,
		[]string{mod + "ui/gui", mod + "util", mod + "client", mod + "i18n", mod + "buildvars"},
	},
	{
		// the kit knows no records, so every page can build on it
		[]string{mod + "ui/gui/kit/..."},
		nil,
		[]string{mod + "ui/gui/kit", mod + "util", mod + "i18n", mod + "buildvars"},
	},
}

// tagBuild lists what a binary built with tags must not contain.
type tagBuild struct {
	tags      string
	forbidden []string
}

var tagBuilds = []tagBuild{
	{"notui", []string{mod + "ui/tui", "charm.land/"}},
	// without the GUI the binary is static again: no purego
	{"nogui", []string{mod + "ui/gui", "github.com/go-gui-org/", "github.com/ebitengine/purego"}},
	{"notui,nogui", []string{mod + "ui/tui", "charm.land/", mod + "ui/gui", "github.com/go-gui-org/", "github.com/ebitengine/purego"}},
	// a client of servers opens no database and reaches no host
	{"noserver", append([]string{mod + "core", mod + "server", mod + "connector/", mod + "web", "github.com/uptrace/bun"}, drivers...)},
}

func TestBuildTags(t *testing.T) {
	root := strings.TrimSuffix(mod, "/")
	for _, b := range tagBuilds {
		t.Run(b.tags, func(t *testing.T) {
			for _, dep := range listPackagesTags(t, b.tags, transitiveDeps, []string{root})[root] {
				if hasPrefix(dep, b.forbidden) {
					t.Errorf("-tags %s binary depends on %s", b.tags, dep)
				}
			}
		})
	}
}

func TestDependencyRules(t *testing.T) {
	for _, r := range rules {
		t.Run(r.name, func(t *testing.T) {
			for pkg, deps := range listPackages(t, transitiveDeps, r.packages) {
				if hasPrefix(pkg, r.skip) {
					continue
				}
				for _, dep := range deps {
					if hasPrefix(dep, r.forbidden) {
						t.Errorf("%s depends on %s", pkg, dep)
					}
				}
			}
		})
	}
}

func TestLibraryOwnership(t *testing.T) {
	for pkg, imports := range listPackages(t, directImports, []string{mod + "..."}) {
		for _, imp := range imports {
			for _, o := range owned {
				if hasPrefix(imp, o.libs) && !hasPrefix(pkg, o.owners) {
					t.Errorf("%s imports %s, reserved for %v", pkg, imp, o.owners)
				}
			}
		}
	}
}

func TestInternalImports(t *testing.T) {
	for _, a := range internalImports {
		for pkg, imports := range listPackages(t, directImports, a.packages) {
			if hasPrefix(pkg, a.skip) {
				continue
			}
			for _, imp := range imports {
				if strings.HasPrefix(imp, mod) && !hasPrefix(imp, a.allowed) {
					t.Errorf("%s imports %s, allowed are %v", pkg, imp, a.allowed)
				}
			}
		}
	}
}

const (
	transitiveDeps = `{{.ImportPath}}{{range .Deps}} {{.}}{{end}}`
	directImports  = `{{.ImportPath}}{{range .Imports}} {{.}}{{end}}{{range .TestImports}} {{.}}{{end}}{{range .XTestImports}} {{.}}{{end}}`
)

// listPackages maps each package matched by patterns to the import paths tmpl lists for it.
func listPackages(t *testing.T, tmpl string, patterns []string) map[string][]string {
	t.Helper()
	return listPackagesTags(t, "", tmpl, patterns)
}

// listPackagesTags is listPackages for a build with tags.
func listPackagesTags(t *testing.T, tags, tmpl string, patterns []string) map[string][]string {
	t.Helper()
	args := append([]string{"list", "-tags", tags, "-f", tmpl}, patterns...)
	out, err := exec.Command("go", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	deps := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		deps[fields[0]] = fields[1:]
	}
	return deps
}

func hasPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
