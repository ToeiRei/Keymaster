// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// App is the runtime and the only tea.Model.
type App struct {
	opts    options
	context context.Context
	cancel  context.CancelFunc

	layers    []*layer
	byComp    map[Component]*node
	byID      map[ID]*node
	lastID    ID
	lastLayer LayerID
	ops       []func() tea.Cmd
	focus     []*node
	frame     uint64

	width, height int
	dark          bool
	theme         theme.Theme
	styles        *theme.Styles
}

// [App] implements [tea.Model]
var _ tea.Model = (*App)(nil)

type options struct {
	title     string
	titleSep  string
	altScreen bool
	mouse     tea.MouseMode
	capture   func(c *Ctx) []Binding
	fallback  func(c *Ctx) []Binding
}

type Option func(a *App)

// WithTitle sets the window title prefix; the focused title is appended.
func WithTitle(title, sep string) Option {
	return func(a *App) { a.opts.title, a.opts.titleSep = title, sep }
}

func WithTheme(t theme.Theme) Option { return func(a *App) { a.theme = t } }

// WithCapture bindings run before the focus path sees a key (e.g. ctrl+c).
func WithCapture(fn func(c *Ctx) []Binding) Option { return func(a *App) { a.opts.capture = fn } }

// WithFallback bindings run when nothing on the focus path took the key.
func WithFallback(fn func(c *Ctx) []Binding) Option { return func(a *App) { a.opts.fallback = fn } }

func WithMouse(mode tea.MouseMode) Option { return func(a *App) { a.opts.mouse = mode } }

func WithoutAltScreen() Option { return func(a *App) { a.opts.altScreen = false } }

func New(root Component, opts ...Option) *App {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{
		opts:    options{titleSep: " | ", altScreen: true, mouse: tea.MouseModeCellMotion},
		context: ctx,
		cancel:  cancel,
		byComp:  map[Component]*node{},
		byID:    map[ID]*node{},
		dark:    true,
		theme:   theme.Default,
		width:   80,
		height:  24,
	}
	for _, opt := range opts {
		opt(a)
	}
	a.styles = theme.NewStyles(a.theme.Palette(a.dark))
	a.layers = []*layer{{root: root, modal: true}}
	return a
}

// Run starts a program on the app; it ends with ctx.
func Run(ctx context.Context, root Component, opts ...Option) error {
	a := New(root, opts...)
	defer a.cancel()
	_, err := tea.NewProgram(a, tea.WithContext(ctx)).Run()
	return err
}

func (a *App) Theme() theme.Theme { return a.theme }
func (a *App) Dark() bool         { return a.dark }

// Size is the window size.
func (a *App) Size() (w, h int) { return a.width, a.height }

// PopupSize is the most a framed popup's content gets, e.g. to choose
// [Fullscreen] before opening.
func (a *App) PopupSize(fullscreen bool) (w, h int) {
	w, h = a.width-a.styles.Frame.GetHorizontalFrameSize(), a.height-a.styles.Frame.GetVerticalFrameSize()
	if !fullscreen {
		w, h = w-2*popupMarginX, h-2*popupMarginY
	}
	return max(0, w), max(0, h)
}

// SetTheme switches the theme; it shows on the next render.
func (a *App) SetTheme(t theme.Theme) {
	a.theme = t
	a.styles = theme.NewStyles(t.Palette(a.dark))
}

func (a *App) setDark(dark bool) {
	a.dark = dark
	a.styles = theme.NewStyles(a.theme.Palette(dark))
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, a.settle(nil))
}

func (a *App) enqueue(op func() tea.Cmd) { a.ops = append(a.ops, op) }

// settle applies queued structural ops, mounts/unmounts and updates focus, all
// within the current update.
func (a *App) settle(cmd tea.Cmd) tea.Cmd {
	cmds := []tea.Cmd{cmd}
	for range 64 {
		for len(a.ops) > 0 {
			op := a.ops[0]
			a.ops = a.ops[1:]
			cmds = append(cmds, op())
		}
		cmds = append(cmds, a.reconcile())
		if len(a.ops) == 0 {
			break
		}
	}
	a.updateFocus()
	return tea.Batch(cmds...)
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return a, a.settle(a.dispatch(msg))
}

func (a *App) dispatch(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return nil
	case tea.BackgroundColorMsg:
		a.setDark(msg.IsDark())
		return a.broadcast(msg)
	case envelope:
		n := a.byID[msg.to]
		if n == nil {
			return nil
		}
		if h, ok := n.comp.(Handler); ok {
			return h.Handle(n.ctx, msg.msg)
		}
		return nil
	case tea.BatchMsg:
		return tea.Batch(msg...)
	case tea.KeyPressMsg:
		return a.dispatchKey(msg)
	case tea.MouseMsg:
		return a.dispatchMouse(msg)
	}
	if isInput(msg) {
		// paste and key releases go to the focused leaf
		for _, f := range slices.Backward(a.focusPath()) {
			if h, ok := f.comp.(Handler); ok {
				return h.Handle(f.ctx, msg)
			}
		}
		return nil
	}
	return a.broadcast(msg)
}

func (a *App) broadcast(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for _, n := range a.walk() {
		if !a.mounted(n) {
			continue
		}
		if h, ok := n.comp.(Handler); ok {
			cmds = append(cmds, h.Handle(n.ctx, msg))
		}
	}
	return tea.Batch(cmds...)
}

// Title is the deepest title on the focus chains, topmost layer first.
func (a *App) Title() string {
	for _, l := range slices.Backward(a.layers) {
		for _, c := range slices.Backward(a.chain(l)) {
			if t, ok := c.comp.(Titled); ok {
				if title := t.Title(); title != "" {
					return title
				}
			}
		}
	}
	return ""
}

func (a *App) windowTitle() string {
	title := a.Title()
	switch {
	case title == "":
		return a.opts.title
	case a.opts.title == "":
		return title
	}
	return a.opts.title + a.opts.titleSep + title
}

const (
	popupMarginX = 2
	popupMarginY = 1
)

// Content renders all layers into one string of the window size.
func (a *App) Content() string {
	a.frame++
	w, h := a.width, a.height

	topModal := 0
	for i, l := range a.layers {
		if l.modal {
			topModal = i
		}
	}

	comp := lipgloss.NewCompositor()
	for i, l := range a.layers {
		var content string
		var x, y int
		if i == 0 {
			a.place(l, 0, 0, w, h)
			content = lipgloss.Place(w, h, lipgloss.Left, lipgloss.Top, a.render(l.root, nil, 0, 0, w, h))
		} else {
			content, x, y = a.renderPopup(l, w, h)
		}
		if i < topModal {
			content = a.styles.Dim.Render(ansi.Strip(content))
		}
		comp.AddLayers(lipgloss.NewLayer(content).X(x).Y(y).Z(i))
	}
	return comp.Render()
}

func (a *App) renderPopup(l *layer, w, h int) (string, int, int) {
	frame := a.styles.Frame
	fw, fh := 0, 0
	if l.framed {
		fw, fh = frame.GetHorizontalFrameSize(), frame.GetVerticalFrameSize()
	}
	var cw, ch, x, y int
	fullscreen := l.fullscreen
	if f, ok := l.root.(Fullscreener); ok && l.node != nil {
		fullscreen = fullscreen || f.Fullscreen(l.node.ctx)
	}
	if fullscreen {
		cw, ch = max(0, w-fw), max(0, h-fh)
	} else {
		innerW := max(0, w-2*popupMarginX-fw)
		innerH := max(0, h-2*popupMarginY-fh)
		// measure first, then place for mouse hits
		cw, ch = lipgloss.Size(a.render(l.root, nil, 0, 0, innerW, innerH))
		x, y = max(0, (w-cw-fw)/2), max(0, (h-ch-fh)/2)
	}

	ix, iy := x, y
	if l.framed {
		ix += frame.GetBorderLeftSize() + frame.GetPaddingLeft()
		iy += frame.GetBorderTopSize() + frame.GetPaddingTop()
	}
	a.place(l, ix, iy, cw, ch)
	content := a.render(l.root, nil, 0, 0, cw, ch)
	if fullscreen {
		content = lipgloss.Place(cw, ch, lipgloss.Left, lipgloss.Top, content)
	}
	if l.framed {
		content = frame.Render(content)
	}
	return content, x, y
}

func (a *App) place(l *layer, x, y, w, h int) {
	if l.node != nil {
		l.node.x, l.node.y, l.node.w, l.node.h, l.node.frame = x, y, w, h, a.frame
	}
}

func (a *App) View() tea.View {
	v := tea.NewView(a.Content())
	v.AltScreen = a.opts.altScreen
	v.MouseMode = a.opts.mouse
	v.WindowTitle = a.windowTitle()
	return v
}
