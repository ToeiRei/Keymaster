// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package layout_test

import (
	"context"
	"math"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

type text struct {
	s      string
	got    []tea.Msg
	clicks int
	mount  func(c *kit.Ctx) tea.Cmd
	keys   []kit.Binding
}

func (t *text) Render(c *kit.Ctx, w, h int) string { return t.s }
func (t *text) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	t.got = append(t.got, msg)
	return nil
}
func (t *text) Mount(c *kit.Ctx) tea.Cmd {
	if t.mount != nil {
		return t.mount(c)
	}
	return nil
}
func (t *text) Bindings(*kit.Ctx) []kit.Binding { return t.keys }
func (t *text) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	t.clicks++
	return true, nil
}

func TestStackSizes(t *testing.T) {
	fit := &text{s: "a\nb\nc"}
	s := layout.NewStack(layout.Vertical,
		layout.Item{Comp: &text{s: "head"}, Size: layout.Fixed(2)},
		layout.Item{Comp: &text{s: "x"}, Size: layout.Flex(1)},
		layout.Item{Comp: &text{s: "y"}, Size: layout.Flex(3)},
		layout.Item{Comp: fit, Size: layout.Fit()},
		layout.Item{Comp: &text{s: "f"}, Size: layout.Func(func(remaining, total int) int { return total / 4 })},
	)
	h := kittest.New(t, s)
	// 24 rows: fixed 2, func 6, fit 3, flex 13 split 1:3 -> 3, 10
	sizes := sizesOf(t, s)
	if !slices.Equal(sizes, []int{2, 3, 10, 3, 6}) {
		t.Fatalf("sizes: %v", sizes)
	}
	if got := lipgloss.Height(h.View()); got != 24 {
		t.Fatalf("height %d", got)
	}
}

// sizesOf renders the stack standalone to read its resolved sizes.
func sizesOf(t *testing.T, s *layout.Stack) []int {
	var sizes []int
	probe := &probeComp{fn: func(c *kit.Ctx, w, h int) { sizes = s.Sizes(c, w, h) }}
	kittest.New(t, probe).View()
	return sizes
}

type probeComp struct{ fn func(c *kit.Ctx, w, h int) }

func (p *probeComp) Render(c *kit.Ctx, w, h int) string { p.fn(c, w, h); return "" }

func TestStackClickFocusesItem(t *testing.T) {
	a, b := &text{s: "a"}, &text{s: "b"}
	s := layout.NewStack(layout.Horizontal,
		layout.Item{Comp: a, Size: layout.Fixed(10)},
		layout.Item{Comp: b, Size: layout.Flex(1)},
	)
	h := kittest.New(t, s)
	h.View()
	h.Click(20, 5)
	if s.Focus != 1 || b.clicks != 1 || a.clicks != 0 {
		t.Fatalf("focus=%d a=%d b=%d", s.Focus, a.clicks, b.clicks)
	}
	h.View()
	h.Click(3, 0)
	if s.Focus != 0 || a.clicks != 1 {
		t.Fatalf("focus=%d a=%d", s.Focus, a.clicks)
	}
}

type loaded struct{}

func TestRouterKeepsLowerPagesMounted(t *testing.T) {
	release := make(chan struct{})
	list := &text{s: "list"}
	list.mount = func(c *kit.Ctx) tea.Cmd {
		return c.Go(func(context.Context) tea.Msg { <-release; return loaded{} })
	}
	edit := &text{s: "edit"}
	r := layout.NewRouter(list)
	edit.keys = []kit.Binding{{Key: key.NewBinding(key.WithKeys("esc")), Do: func(c *kit.Ctx) tea.Cmd {
		rt, _ := kit.Nearest[*layout.Router](c)
		rt.Pop()
		return nil
	}}}
	list.keys = []kit.Binding{{Key: key.NewBinding(key.WithKeys("e")), Do: func(c *kit.Ctx) tea.Cmd {
		rt, _ := kit.Nearest[*layout.Router](c)
		rt.Push(edit)
		return nil
	}}}
	h := kittest.New(t, r)

	h.Press("e")
	if !strings.Contains(h.View(), "edit") {
		t.Fatalf("edit page not shown")
	}
	close(release)
	h.Settle()
	if !slices.Contains(list.got, tea.Msg(loaded{})) {
		t.Fatalf("lower page missed its result")
	}
	h.Press("esc")
	if r.Depth() != 1 || !strings.Contains(h.View(), "list") {
		t.Fatalf("pop failed")
	}
	h.Press("e")
	if r.Depth() != 2 {
		t.Fatalf("list should be focused again after pop")
	}
}

func layoutOf(t *testing.T, s *layout.Stack, w int) (offsets, sizes []int) {
	probe := &probeComp{fn: func(c *kit.Ctx, _, h int) { offsets, sizes = s.Layout(c, w, h) }}
	kittest.New(t, probe).View()
	return offsets, sizes
}

func row(sizes ...layout.Size) *layout.Stack {
	s := layout.NewStack(layout.Horizontal).Gap(1)
	for _, size := range sizes {
		s.Items = append(s.Items, layout.Item{Comp: &text{s: "x"}, Size: size})
	}
	return s
}

func TestStackGrowShrink(t *testing.T) {
	for _, tc := range []struct {
		name           string
		s              *layout.Stack
		w              int
		offsets, sizes []int
	}{
		{"basis plus share", row(layout.Fixed(4).Grow(1), layout.Fixed(6).Grow(1)), 20, []int{0, 9}, []int{8, 11}},
		{"shrink evenly, small basis kept", row(layout.Fixed(2).Shrink(), layout.Fixed(10).Shrink(), layout.Fixed(10).Shrink()), 14, []int{0, 3, 9}, []int{2, 5, 5}},
		{"growing shrinker is not capped", row(layout.Fixed(2).Shrink().Grow(1), layout.Fixed(10).Shrink()), 11, []int{0, 6}, []int{5, 5}},
		{"rigid keeps its basis", row(layout.Fixed(8), layout.Fixed(8).Shrink()), 12, []int{0, 9}, []int{8, 3}},
	} {
		offsets, sizes := layoutOf(t, tc.s, tc.w)
		if !slices.Equal(offsets, tc.offsets) || !slices.Equal(sizes, tc.sizes) {
			t.Errorf("%s: offsets %v sizes %v, want %v %v", tc.name, offsets, sizes, tc.offsets, tc.sizes)
		}
	}
}

func TestResolve(t *testing.T) {
	sizes := []layout.Size{layout.Fit(), layout.Fixed(0), layout.Fit().Grow(1).Shrink(), layout.Fixed(3)}
	measure := func(i, remaining int) int { return []int{4, 0, 8, 0}[i] }
	// 20 cells, 2 gaps between 3 shown: fit 4, fixed 3, the grower gets the rest
	if got := layout.Resolve(sizes, 20, 1, measure); !slices.Equal(got, []int{4, 0, 11, 3}) {
		t.Fatalf("roomy: %v", got)
	}
	// 10 cells: the rigid fit keeps its basis, the shrinking one gets the rest
	if got := layout.Resolve(sizes, 10, 1, measure); !slices.Equal(got, []int{4, 0, 1, 3}) {
		t.Fatalf("narrow: %v", got)
	}
	// a fit measured first does not starve the sizes after it once it shrinks
	first := []layout.Size{layout.Fit().Shrink(), layout.Fit()}
	if got := layout.Resolve(first, 10, 0, func(i, _ int) int { return []int{20, 4}[i] }); !slices.Equal(got, []int{6, 4}) {
		t.Fatalf("shrinking fit first: %v", got)
	}
	// a shrinking fit after a rigid one is measured against all the room
	var room int
	after := []layout.Size{layout.Fixed(4), layout.Fit().Shrink()}
	layout.Resolve(after, 10, 0, func(_, r int) int { room = r; return r })
	if room != 10 {
		t.Fatalf("shrinking fit measured in %d cells", room)
	}
	// overflow: the rigid size keeps its basis, shrinking ones share the rest
	over := []layout.Size{layout.Fixed(6), layout.Fixed(10).Shrink(), layout.Fixed(10).Shrink()}
	if got := layout.Resolve(over, 12, 0, nil); !slices.Equal(got, []int{6, 3, 3}) {
		t.Fatalf("overflow: %v", got)
	}
	if got := layout.Resolve([]layout.Size{layout.Fixed(math.MaxInt), layout.Fixed(math.MaxInt)}, 10, -5, nil); !slices.Equal(got, []int{10, 0}) {
		t.Fatalf("huge: %v", got)
	}
}

func TestSizeIsZero(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    layout.Size
		zero bool
	}{
		{"zero", layout.Size{}, true},
		{"fixed 0", layout.Fixed(0), true},
		{"flex", layout.Flex(1), false},
		{"fixed 0 shrink", layout.Fixed(0).Shrink(), false},
		{"fit", layout.Fit(), false},
	} {
		if tc.s.IsZero() != tc.zero {
			t.Errorf("%s: IsZero %v", tc.name, !tc.zero)
		}
	}
}

func TestStackJustify(t *testing.T) {
	for j, want := range map[layout.Justify][]int{
		layout.Start:        {0, 4},
		layout.Center:       {3, 7},
		layout.End:          {6, 10},
		layout.SpaceBetween: {0, 10},
	} {
		s := row(layout.Fixed(3), layout.Fixed(3)).Justify(j)
		if offsets, _ := layoutOf(t, s, 13); !slices.Equal(offsets, want) {
			t.Errorf("justify %d: offsets %v, want %v", j, offsets, want)
		}
	}
}

func TestStackHiddenItemsTakeNoGap(t *testing.T) {
	s := row(layout.Fixed(3), layout.Fixed(0), layout.Flex(1))
	s.Items = slices.Insert(s.Items, 2, layout.Item{Size: layout.Fixed(2)})
	offsets, sizes := layoutOf(t, s, 10)
	if !slices.Equal(sizes, []int{3, 0, 0, 6}) || offsets[3] != 4 {
		t.Fatalf("offsets %v sizes %v", offsets, sizes)
	}
	h := kittest.New(t, s)
	h.Send(tea.WindowSizeMsg{Width: 10, Height: 1})
	if got := strings.TrimRight(h.View(), " "); got != "x   x" {
		t.Fatalf("view %q", got)
	}
}

// box nests a child one level deeper and, with next, navigates on ctrl+n.
type box struct {
	child kit.Component
	next  kit.Component
}

func (b *box) Children() []kit.Component          { return []kit.Component{b.child} }
func (b *box) FocusedChild() kit.Component        { return b.child }
func (b *box) Render(c *kit.Ctx, w, h int) string { return c.Render(b.child, w, h) }
func (b *box) Bindings(*kit.Ctx) []kit.Binding {
	if b.next == nil {
		return nil
	}
	return []kit.Binding{{Key: key.NewBinding(key.WithKeys("ctrl+n")), Do: func(c *kit.Ctx) tea.Cmd {
		rt, _ := kit.Nearest[*layout.Router](c)
		return rt.Navigate(c, b.next)
	}}}
}

func TestRouterNavigateGuardsUnsavedForms(t *testing.T) {
	var discard func() tea.Cmd
	guard := func(c *kit.Ctx, d func() tea.Cmd) tea.Cmd { discard = d; return nil }
	newForm := func(guarded bool) *form.Form[map[string]any] {
		f := form.New[map[string]any](form.NewText("name", nil))
		if guarded {
			f.DiscardGuard(guard)
		}
		return f
	}

	for _, tc := range []struct {
		name          string
		guarded, edit bool
		asks          bool
	}{
		{"clean", true, false, false},
		{"unguarded form", false, true, false},
		{"unsaved", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			discard = nil
			f := newForm(tc.guarded)
			next := &text{s: "next"}
			page := &box{&box{f, nil}, next}
			r := layout.NewRouter(page)
			r.Guard = guard
			h := kittest.New(t, r)
			if tc.edit {
				h.Type("x")
			}
			if r.Unsaved() != tc.asks {
				t.Fatalf("unsaved: %v", r.Unsaved())
			}
			h.Press("ctrl+n")
			if (discard != nil) != tc.asks {
				t.Fatalf("guard asked: %v", discard != nil)
			}
			if tc.asks {
				if r.Top() != kit.Component(page) {
					t.Fatalf("navigated before discard")
				}
				discard()
			}
			if r.Top() != kit.Component(next) || r.Depth() != 1 {
				t.Fatalf("not navigated")
			}
		})
	}
}
