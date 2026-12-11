// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/bobg/go-generics/v4/slices"
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
	"github.com/toeirei/keymaster/v2/util/slicest"
)

const (
	Default RowAlign = iota
	Left
	Right
	Center
	Strech
	SpaceBetween
)

type RowAlign int

var rowAlignments = map[RowAlign]lipgloss.Position{
	Left:   lipgloss.Left,
	Right:  lipgloss.Right,
	Center: lipgloss.Center,
}

type FormElement interface {
	util.Focusable
	Reset()
	Init() (tea.Cmd, keys.KeyBindingList)
	Update(msg tea.Msg) (tea.Cmd, Action)
	Set(any)
	Get() any
	View(width int, eager bool) string
	Focusable() bool
}

type Item struct {
	Id           string
	Element      FormElement
	globalKeyMap keys.KeyBindingList
}

type row struct {
	items []int
	align RowAlign
}

// T models the form data, either as a struct with "form"-tagged fields or as a
// string keyed map. Keys/tags match the item ids the form was built with.
type Form[T any] struct {
	// runs on FormAction submit, returns a optional tea.Cmd and true if the data is valid aka. if the submit was a success
	OnSubmit           func(result T, err error) (tea.Cmd, bool)
	OnCancel           func() tea.Cmd
	OnReset            func() tea.Cmd
	DiscardGuard       func(confirmCmd tea.Cmd) tea.Cmd
	InitialData        T
	ResetAfterSubmit   bool
	ResetToInitialData bool
	DefaultRowAlign    RowAlign

	items        []Item
	rows         []row
	activeIndex  int
	parentKeyMap help.KeyMap
	focused      bool
	size         util.Size
}

func (f *Form[T]) Init() tea.Cmd {
	f.SetInitialData(f.InitialData)

	return tea.Batch(slicest.MapI(f.items, func(i int, item Item) tea.Cmd {
		var cmd tea.Cmd
		cmd, f.items[i].globalKeyMap = item.Element.Init()
		return cmd
	})...)
}

func (f *Form[T]) Update(msg tea.Msg) tea.Cmd {
	// handle size updates
	if f.size.UpdateFromMsg(msg) {
		return nil
	}

	if f.focused {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			// handle key updates for form
			switch {
			case key.Matches(msg, DefaultKeyMap.Next):
				return f.changeActiveIndex(1)
			case key.Matches(msg, DefaultKeyMap.Prev):
				return f.changeActiveIndex(-1)
			}

			// handle global keymaps
			for i, item := range f.items {
				if key.Matches(msg, item.globalKeyMap...) {
					return f.updateElement(i, msg)
				}
			}

			// pass remaining key msg to active input
			return f.updateElement(f.activeIndex, msg)
		case confirmDiscardMsg:
			switch msg.action {
			case ActionCancel:
				return f.Cancel(true)
			case ActionReset:
				return f.Reset(true)
			}
		}

		// pass msg to active input
		return f.updateElement(f.activeIndex, msg)
	}

	return nil
}

func (f Form[T]) View() string {
	return f.view(true)
}
func (f Form[T]) ViewLazy() string {
	return f.view(false)
}

func (f Form[T]) view(eager bool) string {
	if len(f.rows) <= 0 {
		return ""
	}

	width := f.size.Width
	if !eager {
		width = 0
		for i := range len(f.rows) {
			width = max(width, lipgloss.Width(lipgloss.JoinHorizontal(lipgloss.Top,
				f.viewRow(i, f.size.Width, false)...,
			)))
		}
	}

	// render rows
	rowViews := slicest.MapI(f.rows, func(rowIndex int, row row) string {
		var views []string
		align := row.align
		if align == Default {
			align = f.DefaultRowAlign
		}

		switch align {
		case Left, Right, Center, SpaceBetween:
			views = f.viewRow(rowIndex, width, false)
		case Strech:
			views = f.viewRow(rowIndex, width, true)
		}

		switch align {
		case Left, Right, Center:
			return lipgloss.PlaceHorizontal(
				width,
				rowAlignments[align],
				lipgloss.JoinHorizontal(lipgloss.Top, views...),
			)
		case Strech, SpaceBetween:
			viewsWidth := lipgloss.Width(lipgloss.JoinHorizontal(lipgloss.Top, views...))
			remainingWidth := max(0, width-viewsWidth)
			spacedViews := make([]string, 0, (len(views)*2)-1)
			for i, view := range views {
				spacedViews = append(spacedViews, view)
				if i < len(views)-1 {
					spaceWidth := remainingWidth / (len(views) - i - 1)
					remainingWidth -= spaceWidth
					spacedViews = append(spacedViews, strings.Repeat(" ", spaceWidth))
				}
			}
			return lipgloss.JoinHorizontal(lipgloss.Top, spacedViews...)
		}
		return ""
	})

	// find active row, its offset and height
	activeRowIndex := max(0, slices.IndexFunc(f.rows, func(row row) bool {
		return slices.Contains(row.items, f.activeIndex)
	}))
	var activeRowOffset int
	for i := range activeRowIndex {
		activeRowOffset += lipgloss.Height(rowViews[i])
	}
	activeRowHeight := lipgloss.Height(rowViews[activeRowIndex])

	// combine rendered rows and render in limited viewport
	return util.RenderContentInViewportAlignY(
		lipgloss.JoinVertical(lipgloss.Left, rowViews...),
		f.size.Height,
		activeRowOffset,
		activeRowHeight,
		lipgloss.Center,
	)
}

// *[Model] implements [util.Model]
var _ util.Model = (*Form[any])(nil)

func (f *Form[T]) Focus(parentKeyMap help.KeyMap) tea.Cmd {
	f.focused, f.parentKeyMap = true, parentKeyMap
	return f.activeElementFocus(f.keymap())
}

func (f *Form[T]) Blur() {
	f.focused, f.parentKeyMap = false, nil
	f.activeElementBlur()
}

// *[Model] implements [util.Focusable]
var _ util.Focusable = (*Form[any])(nil)

func (f *Form[T]) hasActiveItem() bool { return f.activeIndex < len(f.items) }

func (f *Form[T]) activeElementFocus(parentKeyMap help.KeyMap) tea.Cmd {
	if !f.hasActiveItem() {
		return util.AnnounceKeyMapCmd(parentKeyMap)
	}
	return f.items[f.activeIndex].Element.Focus(parentKeyMap)
}

func (f *Form[T]) activeElementBlur() {
	if !f.hasActiveItem() {
		return
	}
	f.items[f.activeIndex].Element.Blur()
}

func (f *Form[T]) viewRow(rowIndex int, availableWidth int, eager bool) []string {
	return slicest.MapI(f.rows[rowIndex].items, func(i int, itemIndex int) string {
		width := availableWidth / (len(f.rows[rowIndex].items) - i)
		availableWidth -= width
		return f.items[itemIndex].Element.View(width, eager)
	})
}

func (f *Form[T]) keymap() help.KeyMap {
	return util.MergeKeyMaps(
		f.parentKeyMap,
		DefaultKeyMap,
		slicest.Reduce(f.items, func(item Item, km keys.KeyBindingList) keys.KeyBindingList {
			return append(km, item.globalKeyMap...)
		}),
	)
}

func (f *Form[T]) Submit() tea.Cmd {
	var cmd tea.Cmd

	if f.OnSubmit != nil {
		var valid bool
		data, err := f.Get()
		cmd, valid = f.OnSubmit(data, err)
		if !valid {
			return cmd
		}
	}

	if f.ResetAfterSubmit {
		cmd = tea.Sequence(cmd, f.Reset(true))
	}

	return cmd
}

func (f *Form[T]) Cancel(force bool) tea.Cmd {
	if !force {
		if cmd := f.guardUnsavedChanges(ActionCancel); cmd != nil {
			return cmd
		}
	}

	if f.OnCancel != nil {
		return f.OnCancel()
	}
	return nil
}

func (f *Form[T]) Reset(force bool) tea.Cmd {
	if !force {
		if cmd := f.guardUnsavedChanges(ActionReset); cmd != nil {
			return cmd
		}
	}

	for _, item := range f.items {
		item.Element.Reset()
	}

	if f.ResetToInitialData {
		_ = f.Set(f.InitialData)
	}

	var onResetCmd tea.Cmd
	if f.OnReset != nil {
		onResetCmd = f.OnReset()
	}

	return tea.Sequence(
		onResetCmd,
		// maintain index_delta >= 0 when changing active index, so the next and not the previos focusable element will get acitivated!
		f.changeActiveIndex(len(f.items)-f.activeIndex),
	)
}

func (f *Form[T]) guardUnsavedChanges(action Action) tea.Cmd {
	if f.DiscardGuard == nil {
		return nil
	}

	// a mapping error means we cannot tell, so ask instead of discarding silently
	if data, err := f.Get(); err == nil && reflect.DeepEqual(data, f.InitialData) {
		return nil
	}

	return f.DiscardGuard(util.TeaMsgToCmd(confirmDiscardMsg{action}))
}

func (f *Form[T]) updateElement(index int, msg tea.Msg) tea.Cmd {
	var actionCmd tea.Cmd

	if index >= len(f.items) {
		return nil
	}

	updateCmd, action := f.items[index].Element.Update(msg)

	switch action {
	case ActionNone:
	case ActionNext:
		actionCmd = f.changeActiveIndex(1)
	case ActionPrev:
		actionCmd = f.changeActiveIndex(-1)
	case ActionSubmit:
		actionCmd = f.Submit()
	case ActionCancel:
		actionCmd = f.Cancel(false)
	case ActionReset:
		actionCmd = f.Reset(false)
	}

	return tea.Batch(updateCmd, actionCmd)
}

func (f *Form[T]) changeActiveIndex(index_delta int) tea.Cmd {
	// default to current item
	newActiveIndex := f.activeIndex

	// direction aware search for the next focusable item
	for i := 0; i < len(f.items); i++ {
		var index int
		if index_delta >= 0 {
			index = (f.activeIndex + index_delta + i) % len(f.items)
		} else {
			index = (f.activeIndex + index_delta - i) % len(f.items)
		}
		if index < 0 {
			index += len(f.items)
		}
		if f.items[index].Element.Focusable() {
			newActiveIndex = index
			break
		}
	}

	if f.activeIndex == newActiveIndex {
		return nil
	}

	f.activeElementBlur()
	f.activeIndex = newActiveIndex

	return f.activeElementFocus(f.keymap())
}

func (f *Form[T]) Get() (T, error) {
	var data T
	err := mapTo(f.getMap(), &data)
	return data, err
}

// Set populates the elements from data. A struct clears every item it has a
// tagged field for, a map only the items its keys name.
func (f *Form[T]) Set(data T) error {
	values, err := mapFrom(data)
	if err != nil {
		return err
	}

	f.setMap(values)
	return nil
}

func (f *Form[T]) getMap() map[string]any {
	values := make(map[string]any, len(f.items))

	for _, item := range f.items {
		values[item.Id] = item.Element.Get()
	}

	return values
}

func (f *Form[T]) setMap(values map[string]any) {
	for i := range f.items {
		if value, ok := values[f.items[i].Id]; ok {
			f.items[i].Element.Set(value)
		}
	}
}

func (f *Form[T]) SetItem(id string, value any) error {
	item := slicest.Find(f.items, func(item Item) bool { return item.Id == id })
	if item == nil {
		return fmt.Errorf("Form item with id %q not found", id)
	}

	item.Element.Set(value)
	return nil
}

// SetInitialData populates the elements and reads them back, so InitialData holds
// a value for every item and [Form.guardUnsavedChanges] can compare it directly.
func (f *Form[T]) SetInitialData(data T) {
	_ = f.Set(data)
	if normalized, err := f.Get(); err == nil {
		data = normalized
	}
	f.InitialData = data
}

// func decode(input any, output any) error {
// 	config := &mapstructure.DecoderConfig{
// 		Metadata: nil,
// 		Result:   output,
// 		Deep:     false,
// 		Squash: ,
// 		TagName:  "mapstructure,form", // TODO deprecate "mapstructure"
// 	}

// 	decoder, err := mapstructure.NewDecoder(config)
// 	if err != nil {
// 		return err
// 	}

// 	return decoder.Decode(input)
// }
