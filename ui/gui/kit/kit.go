// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package kit holds the building blocks of the graphical frontend on top of
// go-gui: buttons and texts, background work, dialogs and the locale. It
// knows nothing of Keymaster's records; pages in ui/gui put them together.
package kit

import (
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
)

// ButtonOption changes a button.
type ButtonOption func(*gg.ButtonCfg)

// Disabled greys the button out when off is true.
func Disabled(off bool) ButtonOption { return func(c *gg.ButtonCfg) { c.Disabled = off } }

// Button is a button with the text label; do runs on click, Enter or Space.
func Button(id, label string, do func(*gg.Window), opts ...ButtonOption) gg.View {
	return button(id, label, gg.ButtonVariant(0), do, opts)
}

// PrimaryButton is the one button of a surface that does its main thing.
func PrimaryButton(id, label string, do func(*gg.Window), opts ...ButtonOption) gg.View {
	return button(id, label, gg.ButtonPrimary, do, opts)
}

func button(id, label string, variant gg.ButtonVariant, do func(*gg.Window), opts []ButtonOption) gg.View {
	cfg := gg.ButtonCfg{
		ID:      id,
		Label:   label,
		Variant: variant,
		OnClick: func(ctx gg.EventCtx) { do(ctx.Window); ctx.Consume() },
	}
	for _, o := range opts {
		o(&cfg)
	}
	return gg.Button(cfg)
}

// Buttons lines buttons up at the right end of a row.
func Buttons(buttons ...gg.View) gg.View {
	return gg.Row(gg.ContainerCfg{
		Sizing:  gg.FillFit,
		HAlign:  gg.HAlignEnd,
		Padding: gg.NoPadding,
		Spacing: gg.SpacingSmall,
		Content: buttons,
	})
}

// Wrapped is text that wraps at the width it gets.
func Wrapped(s string) gg.View { return Styled(s, gg.TextStyle{}) }

// Path is a labelled file path that wraps after its separators, which
// text wrapping does not break at.
func Path(label, path string) gg.View {
	var parts []gg.View
	for rest := path; rest != ""; {
		i := strings.IndexAny(rest, `\/`) + 1
		if i == 0 {
			i = len(rest)
		}
		parts = append(parts, gg.Text(gg.TextCfg{Text: rest[:i], Mode: gg.TextModeSingleLine}))
		rest = rest[i:]
	}
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.NoSpacing, Content: []gg.View{
		Muted(label),
		gg.Wrap(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.NoSpacing, Content: parts}),
	}})
}

// Styled is wrapping text in style; the zero style is the theme's default.
func Styled(s string, style gg.TextStyle) gg.View {
	return gg.Text(gg.TextCfg{Text: s, TextStyle: style, Mode: gg.TextModeWrap, Sizing: gg.FillFit})
}

// Title is the heading of a page or a section.
func Title(s string) gg.View {
	return gg.Text(gg.TextCfg{Text: s, TextStyle: gg.CurrentTheme().TextStyleTitle})
}

// Muted is secondary text, such as a hint or an empty list.
func Muted(s string) gg.View { return Styled(s, gg.CurrentTheme().TextStyleSecondary) }

// scrollGutter keeps content clear of a [Scroll]'s scrollbar.
const scrollGutter = 16

// Scroll shows content in a column that scrolls once it is taller than the
// window less chrome, the room needed around it, e.g. by a dialog's title
// and buttons. id names the scroll state.
func Scroll(w *gg.Window, id string, chrome float32, content ...gg.View) gg.View {
	_, h := w.WindowSize()
	return gg.Column(gg.ContainerCfg{
		ID:         id,
		Scrollable: true,
		ScrollMode: gg.ScrollVerticalOnly,
		MaxHeight:  max(float32(h)-chrome, 120),
		Sizing:     gg.FillFit,
		// room for the focus ring, and on the right for the scrollbar,
		// which is drawn over the content
		Padding: gg.NewPadding(2, scrollGutter, 2, 2),
		Spacing: gg.SpacingMedium,
		Content: content,
	})
}

// Focuser focuses a control once it is shown, also inside a [Scroll],
// where a dialog's FocusID does not reach.
type Focuser struct {
	done string
}

// Focus focuses the control called leaf if it is shown and was not the
// last one focused this way.
func (f *Focuser) Focus(w *gg.Window, leaf string) {
	if leaf == "" || f.done == leaf {
		return
	}
	if ids := w.ResolveID(leaf); len(ids) == 1 {
		f.done = leaf
		w.QueueCommand(func(w *gg.Window) { w.SetFocus(ids[0]) })
	}
}

// Page is a page of the window.
type Page interface {
	View(w *gg.Window) gg.View
}

// Headed is a page with controls beside its title, such as Reload. Actions
// runs after the page's View in each frame.
type Headed interface {
	Actions(w *gg.Window) []gg.View
}

// Header is a page's title with actions at the right end of its row.
func Header(title string, actions ...gg.View) gg.View {
	if len(actions) == 0 {
		return Title(title)
	}
	return gg.Row(gg.ContainerCfg{
		Sizing:  gg.FillFit,
		VAlign:  gg.VAlignMiddle,
		Padding: gg.NoPadding,
		Content: []gg.View{Title(title), Buttons(actions...)},
	})
}

// Refresher is a page that loads its data again when it is shown again,
// e.g. after changes on other pages.
type Refresher interface {
	Refresh(w *gg.Window)
}
