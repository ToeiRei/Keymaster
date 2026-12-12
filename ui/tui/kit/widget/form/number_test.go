// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

type server struct {
	Port int64 `form:"port"`
}

func TestNumberTypeStepAndRange(t *testing.T) {
	port := form.NewNumber("port", i18n.RawText("Port")).Range(1, 65535)
	f := form.New[server](port)
	f.SetInitial(server{22})
	h := kittest.New(t, f)
	h.Press("end")
	h.Type("a2")
	if d, _ := f.Get(); d.Port != 222 {
		t.Fatalf("port = %d", d.Port)
	}
	h.Press("shift+up")
	h.Press("shift+up")
	if d, _ := f.Get(); d.Port != 224 {
		t.Fatalf("after steps port = %d", d.Port)
	}
	h.Type("000")
	if err := port.Check(); err == nil || !strings.Contains(err.Error(), "65535") {
		t.Fatalf("out of range not reported: %v", err)
	}
	h.Press("shift+down")
	if d, _ := f.Get(); d.Port != 65535 || port.Check() != nil {
		t.Fatalf("stepping should clamp into the range: %d", d.Port)
	}
	h.Send(tea.PasteMsg{Content: "x"})
	if d, _ := f.Get(); d.Port != 65535 {
		t.Fatalf("paste of letters should be dropped: %d", d.Port)
	}
}

func TestNumberRequiredWhenEmpty(t *testing.T) {
	n := form.NewNumber("count", i18n.RawText("Count")).Required()
	f := form.New[map[string]any](n)
	if f.Validate() {
		t.Fatalf("empty required number must fail")
	}
	n.SetValue(0)
	if !f.Validate() {
		t.Fatalf("0 is a value: %v", n.Err())
	}
}

// Chains keep the concrete element type.
var (
	_ *form.Number           = form.NewNumber("p", nil).Range(1, 2).Required().Hint(nil)
	_ *form.Text             = form.NewText("t", nil).Required().Placeholder(nil).Password()
	_ *form.Template[string] = form.NewMask("m", nil, "dd").Disable(true).Pad()
)
