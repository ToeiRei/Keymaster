// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Command buildtags prints the build tags for a profile in build/profiles.yaml:
// a no<frontend> tag for each frontend the profile leaves out.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// frontends are the frontends a build can contain, in tag order.
var frontends = []string{"cli", "tui", "gui"}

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
	if len(include) == 0 {
		return "", fmt.Errorf("profile %q has no frontend", profile)
	}
	for _, f := range include {
		if !slices.Contains(frontends, f) {
			return "", fmt.Errorf("profile %q: unknown frontend %q (known: %s)", profile, f, strings.Join(frontends, ", "))
		}
	}
	var out []string
	for _, f := range frontends {
		if !slices.Contains(include, f) {
			out = append(out, "no"+f)
		}
	}
	return strings.Join(out, ","), nil
}
