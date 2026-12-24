// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func TestRequiredAndCheck(t *testing.T) {
	i18n.SetLang("en")
	var name, port string
	f := New(
		NewText("name", "Name", &name).Required(),
		NewText("port", "Port", &port).Check(func(s string) error {
			if s != "22" {
				return errors.New("only 22")
			}
			return nil
		}),
	)
	if f.Validate() {
		t.Fatal("empty required field passed")
	}
	name, port = "alpha", "23"
	if f.Validate() || f.fields[1].(*Text).msg != "only 22" {
		t.Fatalf("check not applied: %q", f.fields[1].(*Text).msg)
	}
	port = ""
	if !f.Validate() {
		t.Fatal("an empty optional field is fine")
	}
}

func TestDateParsesAndClears(t *testing.T) {
	i18n.SetLang("en")
	when := time.Date(2030, 5, 1, 12, 30, 0, 0, time.Local)
	d := Date("expires", "Expires", &when)
	if d.raw != "2030-05-01 12:30" {
		t.Fatalf("shown as %q", d.raw)
	}
	d.raw = "2031-01-02"
	if d.validate() != "" || !when.Equal(time.Date(2031, 1, 2, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("parsed %v", when)
	}
	d.raw = "soon"
	if d.validate() == "" {
		t.Fatal("garbage accepted")
	}
	d.raw = ""
	if d.validate() != "" || !when.IsZero() {
		t.Fatalf("empty should clear, got %v", when)
	}
}

func TestChoicesToggleAndAdd(t *testing.T) {
	tags := []string{"ops"}
	c := NewChoices("tags", "Tags", &tags, func() []string { return []string{"ops", "web"} }).
		New(func(s string) (string, error) {
			if strings.Contains(s, " ") {
				return "", errors.New("no spaces")
			}
			return strings.ToLower(s), nil
		})
	c.toggle("web")
	c.toggle("ops")
	if !slices.Equal(tags, []string{"web"}) {
		t.Fatalf("after toggles %v", tags)
	}
	c.input = "DB"
	if c.validate() != "" || !slices.Equal(tags, []string{"web", "db"}) {
		t.Fatalf("typed tag not added: %v", tags)
	}
	c.input = "a b"
	if c.validate() == "" || len(tags) != 2 {
		t.Fatalf("bad tag accepted: %v", tags)
	}
	if got := c.shown(); !slices.Equal(got, []string{"ops", "web", "db"}) {
		t.Fatalf("shown %v", got)
	}
}

func TestNumberRange(t *testing.T) {
	i18n.SetLang("en")
	port := 22
	n := Number("port", "Port", &port, 1, 65535)
	if n.raw != "22" {
		t.Fatalf("shown as %q", n.raw)
	}
	n.raw = "70000"
	if n.validate() != "must be between 1 and 65535" || port != 22 {
		t.Fatalf("out of range: %q, %d", n.text.msg, port)
	}
	n.raw = "2222"
	if n.validate() != "" || port != 2222 {
		t.Fatalf("parsed %d", port)
	}
}

func TestGroupFollowsItsFields(t *testing.T) {
	i18n.SetLang("en")
	var a, b string
	second := false
	g := Group(func() []Field {
		if second {
			return []Field{NewText("b", "B", &b).Required()}
		}
		return []Field{NewText("a", "A", &a)}
	})
	f := New(Note(func() string { return "hint" }), g)
	if f.First() != "a" || !f.Validate() {
		t.Fatalf("first %q", f.First())
	}
	second = true
	if f.First() != "b" || f.Validate() {
		t.Fatal("the changed group was not checked")
	}
	var on bool
	s := NewSelect("s", "S", &a, nil).Required()
	if a = ""; s.validate() == "" {
		t.Fatal("required select passed empty")
	}
	if NewCheck("c", "C", &on).validate() != "" {
		t.Fatal("checkbox has no message")
	}
}

// An option with the ID separator in it still gets a clickable toggle.
func TestChoicesToggleWithColon(t *testing.T) {
	var tags []string
	f := New(NewChoices("tags", "Tags", &tags, func() []string { return []string{"os:debian"} }))
	w := kittest.Window(t, nil, f.View)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, ChoiceID("tags", 0)) })
	kittest.Click(t, w, ChoiceID("tags", 0))
	if !slices.Equal(tags, []string{"os:debian"}) {
		t.Fatalf("tags %v", tags)
	}
}

func TestColorPicksChipsAndHex(t *testing.T) {
	color := "red"
	normalize := func(s string) (string, error) {
		if s != "" && !slices.Contains(kit.Hues, s) && (len(s) != 7 || s[0] != '#') {
			return "", errors.New("bad color")
		}
		return strings.ToLower(s), nil
	}
	f := New(NewColor("color", "Color", &color, "auto", func() string { return "blue" }).Normalize(normalize))
	w := kittest.Window(t, nil, f.View)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, ColorChipID("color", "green")) })
	kittest.Click(t, w, ColorChipID("color", "green"))
	if color != "green" {
		t.Fatalf("chip picked %q", color)
	}
	kittest.Click(t, w, ColorChipID("color", ""))
	if color != "" {
		t.Fatalf("auto chip picked %q", color)
	}
	c := f.fields[0].(*Color)
	color = "#ABCDEF"
	if !f.Validate() || color != "#abcdef" {
		t.Fatalf("hex normalized to %q", color)
	}
	color = "puce"
	if f.Validate() || c.msg != "bad color" {
		t.Fatalf("bad color accepted: %q", c.msg)
	}
}
