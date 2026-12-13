// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package demo

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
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
	Format   string        `form:"format"`
	Days     []string      `form:"days"`
}

func newDemoElementsForm() *form.Form[demoElements] {
	return form.New[demoElements](
		form.NewHeading(i18n.RawText("Text")),
		form.NewText("name", i18n.RawText("Name")).
			Placeholder(i18n.RawText("not admin")).
			Required().
			Hint(i18n.RawText(`letters only; "admin" is taken`)).
			Validate(lettersOnly),
		form.Row(
			form.NewIPv4("ipv4", i18n.RawText("IPv4")),
			form.NewIPv6("ipv6", i18n.RawText("IPv6")),
		),
		form.NewSeparator(),
		form.NewHeading(i18n.RawText("Templates")),
		form.Row(
			form.NewTime("at", i18n.RawText("Time")),
			form.NewDate("day", i18n.RawText("Day")).Hint(i18n.RawText("not in the past")).Validate(notInPast),
			form.NewDateTime("when", i18n.RawText("Date and time")),
		),
		form.Row(
			form.NewDuration("duration", i18n.RawText("Duration")),
			form.NewMAC("mac", i18n.RawText("MAC")),
			form.NewMask("code", i18n.RawText("Code"), "aa-dddd"),
		),
		form.NewSeparator(),
		form.NewHeading(i18n.RawText("Numbers and choices")),
		form.Row(
			form.NewNumber("port", i18n.RawText("Port")).Range(1, 65535).Required(),
			form.NewSelect("level", i18n.RawText("Level"), []string{"debug", "info", "warn", "error"}, nil).
				Placeholder(i18n.RawText("choose")),
			form.NewChoice("format", i18n.RawText("Format"), []string{"text", "json", "yaml"}, nil),
		),
		form.NewRadio("size", i18n.RawText("Size"), []string{"S", "M", "L", "XL"}, nil).Required(),
		form.NewCheckGroup("days", i18n.RawText("Days"), []string{"Mon", "Tue", "Wed", "Thu", "Fri"}, nil),
		form.Row(cancelSaveButtons()...).Right(),
	)
}

func lettersOnly(s string) error {
	if strings.ContainsFunc(s, func(r rune) bool { return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') }) {
		return errors.New("use letters only")
	}
	return nil
}

func notInPast(t time.Time) error {
	if t.Before(time.Now().Truncate(24 * time.Hour)) {
		return errors.New("in the past")
	}
	return nil
}

func openDemoElements(c *kit.Ctx) {
	f := popupForm(newDemoElementsForm(), "Form elements")
	f.OnSubmit(func(c *kit.Ctx, d demoElements, err error) tea.Cmd {
		if strings.EqualFold(d.Name, "admin") {
			f.SetError("name", errors.New("name is taken"))
			f.FocusID("name")
			return nil
		}
		if err != nil {
			return notify(c, message.Error, err.Error())
		}
		c.Close()
		return notify(c, message.Success, fmt.Sprintf("%+v", d))
	})
	c.Open(f)
}
