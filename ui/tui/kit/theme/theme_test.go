// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package theme

import (
	"image/color"
	"reflect"
	"testing"
)

func TestBuiltinThemesAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, th := range Builtin() {
		if th.Name == "" || seen[th.Name] {
			t.Fatalf("missing or duplicate name %q", th.Name)
		}
		seen[th.Name] = true
		for _, dark := range []bool{false, true} {
			for _, name := range nilColors(reflect.ValueOf(th.Palette(dark)), "") {
				t.Errorf("%s (dark=%v): %s is nil", th.Name, dark, name)
			}
		}
	}
}

// nilColors are the unset colors in v, a struct of colors and of such
// structs, named by their field path after prefix.
func nilColors(v reflect.Value, prefix string) []string {
	var names []string
	for i := range v.NumField() {
		f, name := v.Field(i), prefix+v.Type().Field(i).Name
		switch {
		case f.Kind() == reflect.Struct:
			names = append(names, nilColors(f, name+".")...)
		case f.IsNil():
			names = append(names, name)
		}
	}
	return names
}

func TestDeriveCopies(t *testing.T) {
	red := c("#ff0000")
	d := Mono.Derive("red", func(p *Palette, dark bool) { p.Accent = red })
	if d.Name != "red" || d.Light.Accent != red || d.Dark.Accent != red {
		t.Fatalf("derive not applied: %+v", d)
	}
	if Mono.Name != "mono" || Mono.Dark.Accent == color.Color(red) {
		t.Fatalf("derive changed the original")
	}
}

func TestFind(t *testing.T) {
	if th, ok := Find(Builtin(), "mono"); !ok || th.Name != "mono" {
		t.Fatalf("mono not found")
	}
	if _, ok := Find(Builtin(), "nope"); ok {
		t.Fatalf("found a missing theme")
	}
}
