// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package demo holds the developer test menu: showcases for kit widgets on an
// in-memory store.
package demo

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
)

// Entry is one test menu entry: either a page or a popup.
type Entry struct {
	Name  string
	Page  func() kit.Component
	Popup func(c *kit.Ctx)
}

func page[T kit.Component](name string, fn func() T) Entry {
	return Entry{Name: name, Page: func() kit.Component { return fn() }}
}

func popup(name string, fn func(c *kit.Ctx)) Entry { return Entry{Name: name, Popup: fn} }

// Entries lists the demos in menu order.
func Entries() []Entry {
	return []Entry{
		popup("Message", func(c *kit.Ctx) {
			message.Open(c, message.Info, i18n.RawText("Popups stack, close themselves and restore title and key help."), nil)
		}),
		popup("Progress Spinner", func(c *kit.Ctx) {
			progress.New(progress.Spinner, i18n.RawText("Test Progress Spinner"), sleepWork(2*time.Second, 1)).Open(c, done(c))
		}),
		popup("Progress Bar", func(c *kit.Ctx) {
			progress.New(progress.Bar, i18n.RawText("Test Progress Bar"), sleepWork(25*time.Millisecond, 100)).
				Cancellable().
				Open(c, done(c))
		}),
		popup("Stacked Progress", func(c *kit.Ctx) {
			progress.New(progress.Bar, i18n.RawText("Lower: keeps running"), sleepWork(80*time.Millisecond, 50)).
				Cancellable().
				Open(c, done(c))
			progress.New(progress.Spinner, i18n.RawText("Upper: closes first"), sleepWork(2*time.Second, 1)).
				Open(c, func(error) tea.Cmd { return nil })
		}),
		popup("Form", openDemoForm),
		popup("Form elements", openDemoElements),
		page("CRUD", newDemoCrud),
		page("Read-only", newDemoReadOnly),
		page("Multiselect", newDemoMulti),
		page("Groups", newDemoGroups),
		page("Layout", newDemoLayout),
		page("Disabled", newDemoDisabled),
	}
}

// sleepWork simulates work in steps and honours cancellation.
func sleepWork(step time.Duration, steps int) func(ctx context.Context, report progress.Report) error {
	return func(ctx context.Context, report progress.Report) error {
		for i := range steps {
			select {
			case <-time.After(step):
			case <-ctx.Done():
				return ctx.Err()
			}
			if steps > 1 {
				status := i18n.RawText(fmt.Sprintf("%d / %d", i+1, steps))
				report(progress.Progress{Percent: float64(i+1) / float64(steps), Status: status})
			}
		}
		return nil
	}
}

func done(c *kit.Ctx) func(error) tea.Cmd {
	return func(err error) tea.Cmd {
		if err != nil {
			return notify(c, message.Warning, err.Error())
		}
		return notify(c, message.Success, "Done.")
	}
}
