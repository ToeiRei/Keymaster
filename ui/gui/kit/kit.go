// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package kit holds the building blocks of the graphical frontend on top of
// go-gui: buttons and texts, background work, dialogs and the locale. It
// knows nothing of Keymaster's records; pages in ui/gui put them together.
// The parts themselves are drawn by kit/stage.
package kit

import (
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Margin is what a page leaves free around it.
const Margin = stage.Margin

// onStage draws a view with the stage of the frame.
func onStage(draw func(*stage.Stage) gg.View) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View { return draw(stage.New(w)) })
}

// ButtonOption changes a button.
type ButtonOption func(*stage.Button)

// Disabled greys the button out when off is true.
func Disabled(off bool) ButtonOption {
	return func(b *stage.Button) {
		if off {
			b.Do = nil
		}
	}
}

// Icon puts one of the stage's icons before the label.
func Icon(icon string) ButtonOption { return func(b *stage.Button) { b.Icon = icon } }

// Danger marks a button that destroys something.
func Danger() ButtonOption { return func(b *stage.Button) { b.Danger = true } }

// Tip shows a tooltip on the button.
func Tip(text string) ButtonOption { return func(b *stage.Button) { b.Tip = text } }

// Spinning turns a spinner in the button while on is true; clicks do nothing.
func Spinning(on bool) ButtonOption { return func(b *stage.Button) { b.Busy = on } }

// Button is a button with the text label; do runs on click, Enter or Space.
func Button(id, label string, do func(*gg.Window), opts ...ButtonOption) gg.View {
	return button(stage.Button{ID: id, Label: label, Do: do}, opts)
}

// PrimaryButton is the one button of a surface that does its main thing.
func PrimaryButton(id, label string, do func(*gg.Window), opts ...ButtonOption) gg.View {
	return button(stage.Button{ID: id, Label: label, Kind: stage.Primary, Do: do}, opts)
}

// SymbolButton shows only its icon, and the label as a tooltip.
func SymbolButton(id, icon, label string, do func(*gg.Window), opts ...ButtonOption) gg.View {
	return button(stage.Button{ID: id, Label: label, Kind: stage.Symbol, Icon: icon, Do: do}, opts)
}

func button(b stage.Button, opts []ButtonOption) gg.View {
	for _, o := range opts {
		o(&b)
	}
	return onStage(func(s *stage.Stage) gg.View { return s.Button(b) })
}

// Buttons lines buttons up at the right end of a row.
func Buttons(buttons ...gg.View) gg.View {
	return gg.Row(gg.ContainerCfg{
		Sizing:     gg.FillFit,
		HAlign:     gg.HAlignEnd,
		VAlign:     gg.VAlignMiddle,
		SizeBorder: gg.NoBorder,
		Padding:    gg.NoPadding,
		Spacing:    gg.SpacingPx(8),
		Content:    buttons,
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
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, SizeBorder: gg.NoBorder, Padding: gg.NoPadding, Spacing: gg.SpacingPx(2), Content: []gg.View{
		Muted(label),
		gg.Wrap(gg.ContainerCfg{Sizing: gg.FillFit, SizeBorder: gg.NoBorder, Padding: gg.NoPadding, Spacing: gg.NoSpacing, Content: parts}),
	}})
}

// Styled is wrapping text in style; the zero style is the theme's default.
func Styled(s string, style gg.TextStyle) gg.View {
	return gg.Text(gg.TextCfg{Text: s, TextStyle: style, Mode: gg.TextModeWrap, Sizing: gg.FillFit})
}

// Title is the heading of a page or a section.
func Title(s string) gg.View {
	return onStage(func(st *stage.Stage) gg.View { return st.Text(s, st.Colors.Text, stage.SizeTitle, true) })
}

// Muted is secondary text, such as a hint or an empty list.
func Muted(s string) gg.View { return Styled(s, gg.CurrentTheme().TextStyleSecondary) }

// ScrollRoom is what a [Scroll] takes of [Room]; its scrollbar is in the
// dialog's margin.
const ScrollRoom = 2

// Scroll shows content in a column that scrolls once it is taller than the
// window less chrome, the room needed around it, e.g. by a dialog's title
// and buttons. id names the scroll state.
func Scroll(w *gg.Window, id string, chrome float32, content ...gg.View) gg.View {
	return gg.Column(gg.ContainerCfg{
		ID:            id,
		Scrollable:    true,
		ScrollMode:    gg.ScrollVerticalOnly,
		ScrollbarCfgY: stage.New(w).Scrollbar(),
		Width:         Room(w) + scrollBeside,
		MaxHeight:     max(stage.Under(w)-chrome, 120),
		Sizing:        gg.FixedFit,
		SizeBorder:    gg.NoBorder,
		// room for the focus ring
		Padding: gg.NewPadding(2, scrollBeside, 2, ScrollRoom),
		Spacing: gg.SpacingPx(16),
		Content: content,
	})
}

// PageScroll shows the content of a page, as wide as [Room], and scrolls it
// in the height that is left; its scrollbar is in the page's margin. It
// reaches the bottom of the window, see [Reaches], where the window lets it
// fade out.
func PageScroll(w *gg.Window, id string, content ...gg.View) gg.View {
	// what is right of the content, for the scrollbar, and left of it, for
	// the focus
	const beside, before = 18, 4
	gg.StateMap[string, string](w, reaches, 1).Set(reaches, id)
	s := stage.New(w)
	// a margin that scrolls; with a padding the content would be cut above it
	content = append(content[:len(content):len(content)], gg.Row(stage.Bare(gg.ContainerCfg{Width: 1, Height: Margin - 16, Sizing: gg.FixedFixed})))
	inner := gg.Column(gg.ContainerCfg{
		ID:            id,
		Scrollable:    true,
		ScrollMode:    gg.ScrollVerticalOnly,
		ScrollbarCfgY: s.Scrollbar(),
		Width:         Room(w) + beside + before,
		Sizing:        gg.FixedFill,
		SizeBorder:    gg.NoBorder,
		Padding:       gg.NewPadding(2, beside, 0, before),
		Spacing:       gg.SpacingPx(16),
		Content:       content,
	})
	// a scrollbar is cut at the edges of all that is around it
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: Room(w) + beside, Sizing: gg.FixedFill, Padding: gg.NewPadding(0, 0, 0, -before), Content: []gg.View{inner}}))
}

const reaches = "kit.reaches"

// Reaches builds a page and tells the ID of its [PageScroll], "" if it has
// none: there is to be no margin below it, but a [stage.Stage.FadeBelow] as
// wide as the page with its margins.
func Reaches(w *gg.Window, build func() gg.View) (v gg.View, id string) {
	m := gg.StateMap[string, string](w, reaches, 1)
	m.Delete(reaches)
	v = build()
	id, _ = m.Get(reaches)
	return v, id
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

// Page is a page of the window. Its View is as wide as [Room].
type Page interface {
	View(w *gg.Window) gg.View
}

// Headed is a page with controls beside its title, such as Reload. Actions
// runs after the page's View in each frame.
type Headed interface {
	Actions(w *gg.Window) []gg.View
}

// Subtitled is a page with a sentence under its title.
type Subtitled interface {
	Subtitle() string
}

// Header is a page's title with actions at the right end of its row.
func Header(title string, actions ...gg.View) gg.View { return HeaderWith(title, "", actions...) }

// HeaderWith is a [Header] with a sentence under the title. The actions are
// beside the title in both, so they have the same place on every page.
func HeaderWith(title, subtitle string, actions ...gg.View) gg.View {
	texts := []gg.View{gg.Row(gg.ContainerCfg{Sizing: gg.FillFixed, Height: 32, VAlign: gg.VAlignMiddle, SizeBorder: gg.NoBorder, Padding: gg.NoPadding, Content: []gg.View{Title(title)}})}
	if subtitle != "" {
		texts = append(texts, Muted(subtitle))
	}
	row := gg.ContainerCfg{Sizing: gg.FillFit, MinHeight: 32, VAlign: gg.VAlignTop, SizeBorder: gg.NoBorder, Padding: gg.NoPadding, Spacing: gg.SpacingPx(8),
		Content: append([]gg.View{gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, SizeBorder: gg.NoBorder, Padding: gg.NoPadding, Spacing: gg.SpacingPx(2), Content: texts})}, actions...)}
	return gg.Row(row)
}

// Refresher is a page that loads its data again when it is shown again,
// e.g. after changes on other pages.
type Refresher interface {
	Refresh(w *gg.Window)
}
