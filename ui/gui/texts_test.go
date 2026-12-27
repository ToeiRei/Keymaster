// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that every text the interface names is there and that none
// is left over.
package gui

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/locales"
	"gopkg.in/yaml.v3"
)

// A text that is only named in the code but not in the files would be shown as
// its ID, and one nobody names is translated for nothing.
func TestTheTextsOfTheInterfaceAreThere(t *testing.T) {
	data, err := locales.LocaleFS.ReadFile("active.en.yaml")
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	if err := yaml.Unmarshal(data, &texts); err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	literal := regexp.MustCompile(`"(gui\.[a-z][\w.]*)"`)
	err = filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		src, err := os.ReadFile(path)
		for _, m := range literal.FindAllStringSubmatch(string(src), -1) {
			named[m[1]] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// covers tells whether name is id, the start of it, or it without a number
	covers := func(name, id string) bool {
		return id == name || strings.TrimSuffix(strings.TrimSuffix(id, "_one"), "_many") == name ||
			(strings.HasSuffix(name, ".") || strings.HasSuffix(name, "_")) && strings.HasPrefix(id, name)
	}
	ids := make([]string, 0, len(texts))
	for id := range texts {
		if strings.HasPrefix(id, "gui.") {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for name := range named {
		if !slices.ContainsFunc(ids, func(id string) bool { return covers(name, id) }) {
			t.Errorf("%s has no text", name)
		}
	}
	for _, id := range ids {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(named)), func(name string) bool { return covers(name, id) }) {
			t.Errorf("nobody uses %s", id)
		}
	}
}
