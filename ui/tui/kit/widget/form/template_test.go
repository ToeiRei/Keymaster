// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form_test

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

type schedule struct {
	At    time.Time     `form:"at"`
	Day   time.Time     `form:"day"`
	For   time.Duration `form:"for"`
	Code  string        `form:"code"`
	Addr  netip.Addr    `form:"addr"`
	Addr6 netip.Addr    `form:"addr6"`
}

func newSchedule() (*form.Form[schedule], *form.Template[time.Time]) {
	at := form.NewTime("at", i18n.RawText("At"))
	f := form.New[schedule](
		at,
		form.NewDate("day", i18n.RawText("Day")),
		form.NewDuration("for", i18n.RawText("For")),
		form.NewMask("code", i18n.RawText("Code"), `aa-dd\d`),
		form.NewIPv4("addr", i18n.RawText("Addr")),
		form.NewIPv6("addr6", i18n.RawText("Addr6")),
	)
	return f, at
}

func TestTemplateTypingSkipsLiterals(t *testing.T) {
	f, at := newSchedule()
	h := kittest.New(t, f)
	if s := ansi.Strip(h.View()); !strings.Contains(s, "> hh:mm") {
		t.Fatalf("placeholder missing:\n%s", s)
	}
	h.Type("1430")
	if at.Text() != "14:30" {
		t.Fatalf("text = %q", at.Text())
	}
	h.Press("backspace")
	h.Press("backspace")
	if at.Text() != "14:__" || !errors.Is(at.Check(), form.ErrIncomplete) {
		t.Fatalf("text = %q, check = %v", at.Text(), at.Check())
	}
	h.Type("q") // no slot takes it, and it must not reach outer keys
	h.Type("5")
	h.Type("9")
	d, _ := f.Get()
	if d.At.Hour() != 14 || d.At.Minute() != 59 || d.At.IsZero() {
		t.Fatalf("at = %v", d.At)
	}
}

func TestTimeAndDateTypedShort(t *testing.T) {
	f, at := newSchedule()
	h := kittest.New(t, f)
	h.Type("9:5")
	if at.Text() != "09:05" || at.Check() != nil {
		t.Fatalf("time text = %q check = %v", at.Text(), at.Check())
	}
	h.Press("tab")
	h.Type("2026-1-5")
	d, _ := f.Get()
	if d.At.Hour() != 9 || d.At.Minute() != 5 || d.Day.Month() != 1 || d.Day.Day() != 5 {
		t.Fatalf("at = %v day = %v", d.At, d.Day)
	}
	h.Press("tab")
	h.Type("1:3")
	if d, _ := f.Get(); d.For.Minutes() != 63 {
		t.Fatalf("duration = %v", d.For)
	}
}

func TestTemplateMidnightIsNotEmpty(t *testing.T) {
	f, at := newSchedule()
	kittest.New(t, f).Type("0000")
	d, _ := f.Get()
	if d.At.IsZero() || at.Empty() {
		t.Fatalf("00:00 must differ from empty: %v", d.At)
	}
}

func TestTemplateArrowsLeaveAtEdges(t *testing.T) {
	f, at := newSchedule()
	h := kittest.New(t, f)
	h.Type("12")
	h.Press("left")
	h.Press("left")
	h.Press("left")
	if f.FocusedChild() == kit.Component(at) {
		t.Fatalf("left at the first slot should leave the template")
	}
}

func TestPresetsRoundTrip(t *testing.T) {
	f, _ := newSchedule()
	want := schedule{
		At:    time.Date(0, 1, 1, 7, 5, 0, 0, time.UTC),
		Day:   time.Date(2026, 12, 12, 0, 0, 0, 0, time.Local),
		For:   90 * time.Minute,
		Code:  "ab-12d",
		Addr:  netip.MustParseAddr("10.0.0.1"),
		Addr6: netip.MustParseAddr("2001:db8::1"),
	}
	f.SetInitial(want)
	got, err := f.Get()
	if err != nil || got != want || f.Changed() {
		t.Fatalf("got %+v err %v changed %v", got, err, f.Changed())
	}
}

func TestDateRejectsImpossibleDays(t *testing.T) {
	f, _ := newSchedule()
	h := kittest.New(t, f)
	h.Press("tab")
	h.Type("20260231")
	if f.Validate() || !errors.Is(f.Elem("day").(*form.Template[time.Time]).Err(), form.ErrInvalid) {
		t.Fatalf("31 Feb should be invalid")
	}
}

func TestIPv4TypedShort(t *testing.T) {
	f, _ := newSchedule()
	h := kittest.New(t, f)
	for range 4 {
		h.Press("tab")
	}
	addr := f.Elem("addr").(*form.Template[netip.Addr])
	h.Type("10.q0.0.1")
	if addr.Text() != "010.000.000.001" || addr.Check() != nil {
		t.Fatalf("text = %q check = %v", addr.Text(), addr.Check())
	}
	if d, _ := f.Get(); d.Addr != netip.MustParseAddr("10.0.0.1") {
		t.Fatalf("addr = %v", d.Addr)
	}
	h.Press("tab")
	if s := ansi.Strip(h.View()); !strings.Contains(s, ">  10.  0.  0.  1") {
		t.Fatalf("filling zeros not blank:\n%s", s)
	}
	h.Press("shift+tab")
	h.Press("ctrl+u")
	h.Type("256.1.1.1")
	if !errors.Is(addr.Check(), form.ErrInvalid) {
		t.Fatalf("256 should be invalid")
	}
	h.Press("ctrl+u")
	h.Type("1.2")
	h.Press("tab")
	if !errors.Is(addr.Check(), form.ErrIncomplete) {
		t.Fatalf("two parts are incomplete: %v", addr.Check())
	}
}

func TestParsedFiltersAndValidates(t *testing.T) {
	f, _ := newSchedule()
	h := kittest.New(t, f)
	for range 5 {
		h.Press("tab")
	}
	addr6 := f.Elem("addr6").(*form.Parsed[netip.Addr])
	h.Type("2001:zdb8::")
	h.Send(tea.PasteMsg{Content: "x1"})
	if v := addr6.Text(); v != "2001:db8::1" || addr6.Check() != nil {
		t.Fatalf("text = %q check = %v", v, addr6.Check())
	}
	h.Press("ctrl+u")
	h.Type("10.0.0.1")
	if !errors.Is(addr6.Check(), form.ErrInvalid) {
		t.Fatalf("an IPv4 address is not IPv6")
	}
}

func TestIPv4PadShowsWhatCounts(t *testing.T) {
	f, _ := newSchedule()
	h := kittest.New(t, f)
	for range 4 {
		h.Press("tab")
	}
	addr := f.Elem("addr").(*form.Template[netip.Addr])
	h.Type("192.12")
	if s := ansi.Strip(h.View()); !strings.Contains(s, "> 192.12_.___.___") {
		t.Fatalf("typed run not drawn as typed:\n%s", s)
	}

	// a run with its first digit deleted pads like a short one
	h.Type(".32.112")
	for range 3 {
		h.Press("left")
	}
	h.Press("delete")
	if addr.Text() != "192.012.032.012" || addr.Check() != nil {
		t.Fatalf("text = %q check = %v", addr.Text(), addr.Check())
	}
	h.Press("tab")
	if s := ansi.Strip(h.View()); !strings.Contains(s, "> 192. 12. 32. 12") || addr.Err() != nil {
		t.Fatalf("err = %v\n%s", addr.Err(), s)
	}

	// typing after coming back does not land in the filling zeros
	h.Press("shift+tab")
	h.Press("ctrl+u")
	h.Type("192.12.32.1")
	h.Press("tab")
	h.Press("shift+tab")
	h.Type("2")
	if addr.Text() != "192.012.032.001" {
		t.Fatalf("text = %q", addr.Text())
	}
}

func TestIPv4ZerosStayVisibleWhileTyping(t *testing.T) {
	f, _ := newSchedule()
	h := kittest.New(t, f)
	for range 4 {
		h.Press("tab")
	}
	h.Type("10.0")
	if s := ansi.Strip(h.View()); !strings.Contains(s, "> 010.0__.___.___") {
		t.Fatalf("typed zero hidden while focused:\n%s", s)
	}
	h.Type(".0.1")
	h.Press("tab")
	if s := ansi.Strip(h.View()); !strings.Contains(s, ">  10.  0.  0.  1") {
		t.Fatalf("not formatted after leaving:\n%s", s)
	}
}
