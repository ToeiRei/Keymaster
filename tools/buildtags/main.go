// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Command buildtags prints the build tags for a profile in build/profiles.yaml:
// a no<part> tag for each part the profile leaves out.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// parts are what a build can contain, in tag order: the server with its admin
// UI, and the frontends, of which it needs one.
var parts = []string{"server", "admin", "cli", "tui", "gui"}

func main() {
	file := "build/profiles.yaml"
	if len(os.Args) == 3 {
		file = os.Args[2]
	} else if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: buildtags <profile> [profiles.yaml]")
		os.Exit(2)
	}
	profiles, err := load(file)
	if err == nil {
		var t string
		if t, err = tags(profiles, os.Args[1]); err == nil {
			fmt.Println(t)
			return
		}
	}
	fmt.Fprintln(os.Stderr, "buildtags:", err)
	os.Exit(1)
}

// load reads the profiles file.
func load(file string) (map[string][]string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var profiles map[string][]string
	if err := yaml.Unmarshal(data, &profiles); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return profiles, nil
}

// tags are the comma-separated tags that leave out what profile does not list.
func tags(profiles map[string][]string, profile string) (string, error) {
	include, ok := profiles[profile]
	if !ok {
		return "", fmt.Errorf("unknown profile %q", profile)
	}
	for _, p := range include {
		if !slices.Contains(parts, p) {
			return "", fmt.Errorf("profile %q: unknown part %q (known: %s)", profile, p, strings.Join(parts, ", "))
		}
	}
	if !slices.ContainsFunc(include, func(p string) bool { return p != "server" && p != "admin" }) {
		return "", fmt.Errorf("profile %q has no frontend", profile)
	}
	var out []string
	for _, p := range parts {
		if !slices.Contains(include, p) {
			out = append(out, "no"+p)
		}
	}
	return strings.Join(out, ","), nil
}
