// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// Spinner animates while mounted; ticks stop once it unmounts.
type Spinner struct {
	model spinner.Model
}

// [Spinner] implements [kit.Component]
var _ kit.Component = (*Spinner)(nil)

// [Spinner] implements [kit.Mounter]
var _ kit.Mounter = (*Spinner)(nil)

// [Spinner] implements [kit.Handler]
var _ kit.Handler = (*Spinner)(nil)

func NewSpinner(s spinner.Spinner) *Spinner {
	return &Spinner{spinner.New(spinner.WithSpinner(s))}
}

func (s *Spinner) Mount(c *kit.Ctx) tea.Cmd { return s.model.Tick }

func (s *Spinner) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	s.model, cmd = s.model.Update(msg)
	return cmd
}

func (s *Spinner) Render(c *kit.Ctx, w, h int) string {
	m := s.model
	m.Style = c.Theme().SelectedParent
	return m.View()
}

// ProgressBar draws Percent (0..1) in the theme's accent color.
type ProgressBar struct {
	Percent  float64
	MaxWidth int
}

// [ProgressBar] implements [kit.Component]
var _ kit.Component = (*ProgressBar)(nil)

func NewProgressBar() *ProgressBar { return &ProgressBar{MaxWidth: 40} }

func (p *ProgressBar) Render(c *kit.Ctx, w, h int) string {
	width := min(w, p.MaxWidth)
	if p.MaxWidth <= 0 {
		width = w
	}
	return progress.New(
		progress.WithoutPercentage(),
		progress.WithWidth(width),
		progress.WithColors(c.Theme().Palette.Accent),
	).ViewAs(p.Percent)

}
