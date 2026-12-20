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
