// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package tiles lays out framed boxes in a grid, as the dashboard and the
// analytics page show them, with bars and lines cut to fit.
package tiles

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// Tile is one box. Lines gives its content for an inner width, the short form
// when compact.
type Tile struct {
	Title string
	Lines func(w int, compact bool) []string
}

// Sep separates the parts of a compact line.
const Sep = " · "

// gap is the space between tiles in a row.
const gap = 1

// Columns is how many tiles fit side by side for n tiles in width w; four
// tiles split evenly.
func Columns(w, n int) int {
	cols := 1
	switch {
	case w >= 160:
		cols = 4
	case w >= 90:
		cols = 2
	}
	return max(1, min(cols, n))
}

// Arrange renders tiles in rows of cols, a shorter last row stretched;
// compact tiles have no frame and a blank line between rows. tops holds the
// line of each tile's first content line, nil if w is too narrow.
func Arrange(st *theme.Styles, tiles []Tile, w, cols int, framed bool) (lines []string, tops []int) {
	for i := 0; i < len(tiles); i += cols {
		row := tiles[i:min(i+cols, len(tiles))]
		tw := (w - gap*(len(row)-1)) / len(row)
		inner := tw
		if framed {
			inner = tw - 4
		}
		if inner < 1 {
			return nil, nil
		}
		if !framed && i > 0 {
			lines = append(lines, "")
		}
		contents := make([][]string, len(row))
		height := 0
		for j, t := range row {
			contents[j] = t.Lines(inner, !framed)
			height = max(height, len(contents[j]))
		}
		boxes := make([]string, len(row))
		for j, t := range row {
			content := contents[j]
			for len(content) < height {
				content = append(content, "")
			}
			if framed {
				boxes[j] = Frame(st, t.Title, content, tw)
			} else {
				boxes[j] = block(st.SectionTitle.Render(t.Title), content, tw)
			}
			tops = append(tops, len(lines)+1)
		}
		joined := boxes[0]
		for _, b := range boxes[1:] {
			joined = lipgloss.JoinHorizontal(lipgloss.Top, joined, strings.Repeat(" ", gap), b)
		}
		lines = append(lines, strings.Split(joined, "\n")...)
	}
	return lines, tops
}

// Fit cuts or pads line to exactly w cells.
func Fit(line string, w int) string {
	line = ansi.Truncate(line, w, "…")
	return line + strings.Repeat(" ", max(0, w-lipgloss.Width(line)))
}

// Frame draws lines in a box of width w with the title in its top border.
func Frame(st *theme.Styles, title string, lines []string, w int) string {
	border := lipgloss.NewStyle().Foreground(st.Palette.Border)
	label := ansi.Truncate(title, max(0, w-6), "…")
	top := border.Render("┌─ ") + st.SectionTitle.Render(label) + border.Render(" "+strings.Repeat("─", max(0, w-5-lipgloss.Width(label)))+"┐")
	out := []string{top}
	for _, l := range lines {
		out = append(out, border.Render("│")+" "+Fit(l, w-4)+" "+border.Render("│"))
	}
	out = append(out, border.Render("└"+strings.Repeat("─", max(0, w-2))+"┘"))
	return strings.Join(out, "\n")
}

// block is a compact tile: its title line, then lines, w wide.
func block(title string, lines []string, w int) string {
	out := []string{Fit(title, w)}
	for _, l := range lines {
		out = append(out, Fit(l, w))
	}
	return strings.Join(out, "\n")
}

// Pack joins parts with Sep into as few lines of width w as it can.
func Pack(parts []string, w int) []string {
	var lines []string
	line := ""
	for _, p := range parts {
		switch {
		case line == "":
			line = p
		case lipgloss.Width(line)+lipgloss.Width(Sep)+lipgloss.Width(p) <= w:
			line += Sep + p
		default:
			lines = append(lines, line)
			line = p
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// Bar draws n of total as width cells.
func Bar(st *theme.Styles, n, total, width int) string {
	if width <= 0 {
		return ""
	}
	filled := 0
	if total > 0 {
		filled = (n*width + total/2) / total
		if n > 0 && filled == 0 {
			filled = 1
		}
	}
	return st.Value.Render(strings.Repeat("█", filled)) + st.Dim.Render(strings.Repeat("░", width-filled))
}

// Wrap breaks text into lines of at most w cells at spaces.
func Wrap(text string, w int) []string {
	if w <= 0 {
		return nil
	}
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		switch {
		case line == "":
			line = word
		case lipgloss.Width(line)+1+lipgloss.Width(word) <= w:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "…")
	}
	return lines
}
