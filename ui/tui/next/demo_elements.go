// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package next

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/next/crud"
	"github.com/toeirei/keymaster/ui/tui/next/popups/message"
)

// demoElements shows every form element with validation; "admin" as name
// is rejected after submit, like a server would.
type demoElements struct {
	Name     string        `form:"name"`
	IPv4     netip.Addr    `form:"ipv4"`
	IPv6     netip.Addr    `form:"ipv6"`
	At       time.Time     `form:"at"`
	Day      time.Time     `form:"day"`
	When     time.Time     `form:"when"`
	Duration time.Duration `form:"duration"`
	MAC      string        `form:"mac"`
	Code     string        `form:"code"`
	Port     int           `form:"port"`
	Size     string        `form:"size"`
	Level    string        `form:"level"`
	Days     []string      `form:"days"`
}

func newDemoElementsForm() *form.Form[demoElements] {
	name := form.NewText("name", i18n.RawText("Name")).Placeholder(i18n.RawText("not admin"))
	name.Required()
	name.Hint(i18n.RawText("letters only; \"admin\" is taken"))
	name.Validate(func(s string) error {
		if strings.IndexFunc(s, func(r rune) bool { return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z') }) >= 0 {
			return errors.New("use letters only")
		}
		return nil
	})
	day := form.NewDate("day", i18n.RawText("Day"))
	day.Hint(i18n.RawText("not in the past"))
	day.Validate(func(t time.Time) error {
		if t.Before(time.Now().Truncate(24 * time.Hour)) {
			return errors.New("in the past")
		}
		return nil
	})
	port := form.NewNumber("port", i18n.RawText("Port")).Range(1, 65535)
	port.Required()
	size := form.NewRadio("size", i18n.RawText("Size"), []string{"S", "M", "L", "XL"}, nil)
	size.Required()
	level := form.NewSelect("level", i18n.RawText("Level"), []string{"debug", "info", "warn", "error"}, nil)
	level.Placeholder(i18n.RawText("choose"))
	days := form.NewCheckGroup("days", i18n.RawText("Days"), []string{"Mon", "Tue", "Wed", "Thu", "Fri"}, nil)
	return form.New[demoElements](
		form.NewHeading(i18n.RawText("Text")),
		name,
		form.Row(
			form.NewIPv4("ipv4", i18n.RawText("IPv4")),
			form.NewIPv6("ipv6", i18n.RawText("IPv6")),
		),
		form.NewSeparator(),
		form.NewHeading(i18n.RawText("Templates")),
		form.Row(
			form.NewTime("at", i18n.RawText("Time")),
			day,
			form.NewDateTime("when", i18n.RawText("Date and time")),
		),
		form.Row(
			form.NewDuration("duration", i18n.RawText("Duration")),
			form.NewMAC("mac", i18n.RawText("MAC")),
			form.NewMask("code", i18n.RawText("Code"), "aa-dddd"),
		),
		form.NewSeparator(),
		form.NewHeading(i18n.RawText("Numbers and choices")),
		form.Row(port, level),
		size,
		days,
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()),
		).Right(),
	)
}

func openDemoElements(c *kit.Ctx) {
	f := newDemoElementsForm()
	f.WindowTitle(i18n.RawText("Form elements"))
	f.Compact()
	f.DiscardGuard(crud.DiscardGuard)
	f.OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil })
	f.OnSubmit(func(c *kit.Ctx, d demoElements, err error) tea.Cmd {
		if strings.EqualFold(d.Name, "admin") {
			f.SetError("name", errors.New("name is taken"))
			f.FocusID("name")
			return nil
		}
		if err != nil {
			message.Open(c, message.Error, i18n.RawText(err.Error()), nil)
			return nil
		}
		c.Close()
		message.Open(c, message.Success, i18n.RawText(fmt.Sprintf("%+v", d)), nil)
		return nil
	})
	c.Open(f)
}
