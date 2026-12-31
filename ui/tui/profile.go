// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tui

import (
	"cmp"
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// ProfileChoice is a profile to start on: its name, the friendly one to show
// if there is one, and its database type.
type ProfileChoice struct {
	Name, Label, Database string
}

func (c ProfileChoice) shown() string { return cmp.Or(c.Label, c.Name) }

// shownProfile is the friendly name of the profile o runs on, else its name.
func shownProfile(o Options) string {
	if o.Profiles == nil {
		return o.Profile
	}
	// an unreadable list tells why where one manages it
	ps, _ := o.Profiles.List()
	for _, p := range ps {
		if p.Name == o.Profile {
			return cmp.Or(p.Label, p.Name)
		}
	}
	return o.Profile
}

// profileLabel names the database in the header: "event · sqlite", or the
// type alone without a profile.
func profileLabel(profile, database string) string {
	if profile == "" {
		return database
	}
	return profile + " · " + database
}

// profilePicker asks which profile to start on.
type profilePicker struct {
	stack  *layout.Stack
	help   *widget.KeyHelp
	chosen string
}

// [profilePicker] implements [kit.Component]
var _ kit.Component = (*profilePicker)(nil)

// [profilePicker] implements [kit.Container]
var _ kit.Container = (*profilePicker)(nil)

// [profilePicker] implements [kit.Keyed]
var _ kit.Keyed = (*profilePicker)(nil)

func newProfilePicker(choices []ProfileChoice) *profilePicker {
	p := &profilePicker{help: widget.NewKeyHelp()}
	width := 0
	for _, ch := range choices {
		width = max(width, lipgloss.Width(ch.shown()))
	}
	list := widget.NewList(choices, func(ch ProfileChoice) string {
		return ch.shown() + strings.Repeat(" ", width-lipgloss.Width(ch.shown())+2) + ch.Database
	}, func(_ *kit.Ctx, items []ProfileChoice) tea.Cmd {
		p.chosen = items[0].Name
		return tea.Quit
	})
	p.stack = layout.NewStack(layout.Vertical,
		layout.Item{Comp: &header{logoTitle, "", "profile.pick"}, Size: layout.Func(headerHeight)},
		layout.Item{Comp: list, Size: layout.Flex(1)},
		layout.Item{Comp: &footer{p.help}, Size: layout.Fit()},
	)
	p.stack.Focus = 1
	return p
}

func (p *profilePicker) Children() []kit.Component   { return []kit.Component{p.stack} }
func (p *profilePicker) FocusedChild() kit.Component { return p.stack }

func (p *profilePicker) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(p.stack, 0, 0, w, h) }

func (p *profilePicker) Bindings(*kit.Ctx) []kit.Binding {
	quit := func(*kit.Ctx) tea.Cmd { return tea.Quit }
	return []kit.Binding{{Key: keys.Cancel(), Do: quit}, {Key: keys.Quit(), Do: quit}}
}

// PickProfile asks which profile to start on and returns its name; "" when
// the user quits without choosing.
func PickProfile(ctx context.Context, choices []ProfileChoice, prefs Prefs) (string, error) {
	p := newProfilePicker(choices)
	if err := kit.Run(ctx, p, appOptions(p.help, prefs.Theme, "")...); err != nil {
		return "", err
	}
	return p.chosen, nil
}
