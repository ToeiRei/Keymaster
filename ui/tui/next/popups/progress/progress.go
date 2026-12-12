// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package progress is a popup that runs work in the background and closes
// itself when the work returns. Several can be stacked: progress reports are
// addressed to their own popup, so a covered popup keeps running.
package progress

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

type Mode int

const (
	Spinner Mode = iota
	Bar
)

type Progress struct {
	Percent float64
	Status  fmt.Stringer
}

// Report publishes progress. It never blocks past cancellation.
type Report func(Progress)

type Option func(p *settings)

type settings struct{ cancellable bool }

// Cancellable adds a cancel button (esc) that cancels the work's context.
func Cancellable() Option { return func(s *settings) { s.cancellable = true } }

type Popup[T any] struct {
	mode    Mode
	title   fmt.Stringer
	work    func(ctx context.Context, report Report) T
	current Progress

	spinner *widget.Spinner
	bar     *widget.ProgressBar
	buttons *widget.Buttons

	ch     chan Progress
	cancel context.CancelFunc
}

// [Popup] implements [kit.Component]
var _ kit.Component = (*Popup[any])(nil)

// [Popup] implements [kit.Container]
var _ kit.Container = (*Popup[any])(nil)

// [Popup] implements [kit.Handler]
var _ kit.Handler = (*Popup[any])(nil)

// [Popup] implements [kit.Mounter]
var _ kit.Mounter = (*Popup[any])(nil)

// [Popup] implements [kit.Unmounter]
var _ kit.Unmounter = (*Popup[any])(nil)

// [Popup] implements [kit.Titled]
var _ kit.Titled = (*Popup[any])(nil)

type reportMsg Progress
type doneMsg[T any] struct{ result T }

// Open runs work in a popup; onDone gets its result after the popup closed.
func Open[T any](
	c *kit.Ctx, mode Mode, title fmt.Stringer,
	work func(ctx context.Context, report Report) T, onDone func(T) tea.Cmd, opts ...Option,
) kit.LayerID {
	return kit.OpenFor(c, New(mode, title, work, opts...), onDone)
}

func New[T any](mode Mode, title fmt.Stringer, work func(ctx context.Context, report Report) T, opts ...Option) *Popup[T] {
	var s settings
	for _, opt := range opts {
		opt(&s)
	}
	p := &Popup[T]{mode: mode, title: title, work: work}
	switch mode {
	case Spinner:
		p.spinner = widget.NewSpinner(spinner.Points)
	case Bar:
		p.bar = widget.NewProgressBar()
	}
	if s.cancellable {
		p.buttons = widget.NewButtons(widget.Button{
			Label: i18n.Text("crud.btn_cancel"),
			Keys:  []key.Binding{keys.Cancel()},
			Press: func(*kit.Ctx) tea.Cmd { p.cancel(); return nil },
		})
	}
	return p
}

func (p *Popup[T]) Mount(c *kit.Ctx) tea.Cmd {
	ctx, cancel := context.WithCancel(c.Context())
	p.cancel = cancel
	p.ch = make(chan Progress)
	report := func(pr Progress) {
		select {
		case p.ch <- pr:
		case <-ctx.Done():
		}
	}
	run := c.Go(func(context.Context) tea.Msg { return doneMsg[T]{p.work(ctx, report)} })
	return tea.Batch(run, p.listen(c))
}

func (p *Popup[T]) Unmount(*kit.Ctx) { p.cancel() }

func (p *Popup[T]) listen(c *kit.Ctx) tea.Cmd {
	return c.Go(func(ctx context.Context) tea.Msg {
		select {
		case pr := <-p.ch:
			return reportMsg(pr)
		case <-ctx.Done():
			return nil
		}
	})
}

func (p *Popup[T]) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case reportMsg:
		p.current = Progress(msg)
		return p.listen(c)
	case doneMsg[T]:
		c.Resolve(msg.result)
	}
	return nil
}

func (p *Popup[T]) Title() string { return p.title.String() }

func (p *Popup[T]) Children() []kit.Component {
	var cs []kit.Component
	if p.spinner != nil {
		cs = append(cs, p.spinner)
	}
	if p.bar != nil {
		cs = append(cs, p.bar)
	}
	if p.buttons != nil {
		cs = append(cs, p.buttons)
	}
	return cs
}

func (p *Popup[T]) FocusedChild() kit.Component {
	if p.buttons == nil {
		return nil
	}
	return p.buttons
}

func (p *Popup[T]) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	width := min(w, 40)
	var lines []string
	switch p.mode {
	case Spinner:
		head := c.Render(p.spinner, 4, 1) + " " + st.Title.Render(p.title.String())
		width = min(w, max(width/2, lipgloss.Width(head)))
		lines = append(lines, lipgloss.PlaceHorizontal(width, lipgloss.Center, head))
	case Bar:
		p.bar.Percent = p.current.Percent
		lines = append(lines,
			lipgloss.PlaceHorizontal(width, lipgloss.Center, st.Title.Render(p.title.String())),
			c.Render(p.bar, width, 1),
		)
	}
	if p.current.Status != nil {
		status := st.Muted.Italic(true).Render(p.current.Status.String())
		lines = append(lines, lipgloss.PlaceHorizontal(width, lipgloss.Center, status))
	}
	if p.buttons != nil {
		lines = append(lines, "")
		top := lipgloss.JoinVertical(lipgloss.Left, lines...)
		return lipgloss.JoinVertical(lipgloss.Left, top, c.RenderAt(p.buttons, 0, lipgloss.Height(top), width, 1))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}
