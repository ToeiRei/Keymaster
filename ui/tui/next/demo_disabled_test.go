// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package next

import (
	"testing"

	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/kit/kittest"
)

func TestDemoDisabled(t *testing.T) {
	d := newDemoDisabled()
	h := kittest.New(t, d)
	save := d.form.Elem("_save").(*form.Button)
	if !save.Disabled {
		t.Fatalf("save enabled without a name")
	}
	h.Press("tab")
	h.Type("a")
	if save.Disabled {
		t.Fatalf("save still disabled with a name")
	}

	h.Press("shift+tab")
	h.Press("space")
	if !d.form.Elem("name").(*form.Text).Disabled || d.form.FocusedChild() != d.form.Elem("lock") {
		t.Fatalf("lock did not disable name")
	}
	h.Press("tab")
	if d.form.FocusedChild() != d.form.Elem("labels") {
		t.Fatalf("tab did not skip the locked fields")
	}

	h.Press("ctrl+l")
	h.Type("x")
	if data, _ := d.form.Get(); data.Labels != nil || !d.form.Disabled {
		t.Fatalf("disabled form took input: %+v", data)
	}
	h.Press("ctrl+l")
	h.Type("x")
	h.Press("enter")
	if data, _ := d.form.Get(); len(data.Labels) != 1 {
		t.Fatalf("enabled form ignores input: %+v", data)
	}

	h.Press("ctrl+n")
	h.Press("ctrl+t")
	h.Press("down")
	if cur, _ := d.list.Current(); cur != "Alpha" {
		t.Fatalf("disabled list moved")
	}
	h.Press("ctrl+n")
	h.Press("right")
	if d.buttons.Focus != 2 {
		t.Fatalf("buttons did not skip the disabled one: %d", d.buttons.Focus)
	}
	h.View()
}
