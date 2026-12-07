// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package next is the TUI built on the kit runtime. It runs beside the old
// TUI until every view is migrated.
package next

import (
	"context"
	"fmt"
	"log"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/buildvars"
	"github.com/toeirei/keymaster/client"
	bun "github.com/toeirei/keymaster/client/bunrewrite"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

type Root struct {
	stack  *layout.Stack
	help   *widget.KeyHelp
	header header
}

// [Root] implements [kit.Component]
var _ kit.Component = (*Root)(nil)

// [Root] implements [kit.Container]
var _ kit.Container = (*Root)(nil)

// New builds the root; test adds the developer "Test" menu.
func New(c client.Client, test bool) *Root {
	r := &Root{help: widget.NewKeyHelp(), header: header{logoTitle}}
	r.stack = layout.NewStack(layout.Vertical,
		layout.Item{Comp: &r.header, Size: layout.Func(headerHeight)},
		layout.Item{Comp: newContent(c, test), Size: layout.Flex(1)},
		layout.Item{Comp: &footer{r.help}, Size: layout.Fit()},
	)
	r.stack.Focus = 1
	return r
}

func (r *Root) Children() []kit.Component   { return []kit.Component{r.stack} }
func (r *Root) FocusedChild() kit.Component { return r.stack }

func (r *Root) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(r.stack, 0, 0, w, h) }

// Options are the app-wide settings: title, ctrl+c and the help toggle.
func (r *Root) Options() []kit.Option {
	return []kit.Option{
		kit.WithTitle(fmt.Sprintf("Keymaster %s", buildvars.Version), " | "),
		kit.WithCapture(func(*kit.Ctx) []kit.Binding {
			return []kit.Binding{{Key: keys.ForceQuit(), Do: func(*kit.Ctx) tea.Cmd { return tea.Quit }, Hidden: true}}
		}),
		kit.WithFallback(func(*kit.Ctx) []kit.Binding {
			return []kit.Binding{{Key: keys.Help(), Do: func(*kit.Ctx) tea.Cmd { r.help.Toggle(); return nil }}}
		}),
	}
}

// Run opens the default client and starts the TUI.
func Run(test bool) error {
	logger := log.New(os.Stdout, "[tui] ", log.LstdFlags)
	cm, err := bun.NewDefaultBunClient(logger, "keymaster tui")
	if err != nil {
		return err
	}
	defer func() { _ = cm.Close(context.Background()) }()
	return RunWithClient(cm, test)
}

func RunWithClient(c client.Client, test bool) error {
	r := New(c, test)
	return kit.Run(r, r.Options()...)
}
