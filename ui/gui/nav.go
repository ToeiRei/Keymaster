// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the side navigation with the pages, the current user and
// the database in use.

package gui

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

const (
	navID     = "nav"
	navLogoID = "nav_logo"
	navWidth  = 220
	// narrowNav shows only icons, in windows up to narrowWindow
	narrowNav, narrowWindow = 56, 960
)

// navItemID is the ID of the navigation entry id.
func navItemID(id string) string { return "nav_" + id }

// navOpen reports whether the navigation is to show the names of the pages.
// Closed by the user it stays so; a window that is too small has it closed
// until one opens it there.
func (a *app) navOpen(w *gg.Window) bool {
	if ww, _ := w.WindowSize(); ww <= narrowWindow {
		return a.settings().Prefs().OpenNav
	}
	return !a.settings().Prefs().NarrowNav
}

// toggleNav opens or closes the navigation.
func (a *app) toggleNav(w *gg.Window) {
	open := a.navOpen(w)
	ww, _ := w.WindowSize()
	if err := a.settings().Change(w, func(p *Prefs) {
		if ww <= narrowWindow {
			p.OpenNav = !open
		} else {
			p.NarrowNav = open
		}
	}); err != nil {
		kit.Error(w, tr("menu.settings"), errors.New(i18n.T("settings.save_failed", err)))
	}
	w.InvalidateLayout()
}

// titleTools are the buttons beside those of the window.
func (a *app) titleTools(w *gg.Window) []stage.TitleTool {
	label := "gui.nav_open"
	if a.navOpen(w) {
		label = "gui.nav_close"
	}
	tools := []stage.TitleTool{
		{ID: NavToggleID, Icon: stage.IconSidebar, Label: tr(label), Keys: kit.ShortcutOf(kit.Sidebar), Do: a.toggleNav},
		{ID: NavBackID, Icon: stage.IconLeft, Label: tr("gui.nav_back"), Keys: kit.ShortcutOf(kit.Back)},
		{ID: NavForwardID, Icon: stage.IconRight, Label: tr("gui.nav_forward"), Keys: kit.ShortcutOf(kit.Forward)},
	}
	if len(a.history.past) > 0 {
		tools[1].Do = func(w *gg.Window) { a.back(w) }
	}
	if len(a.history.ahead) > 0 {
		tools[2].Do = func(w *gg.Window) { a.forward(w) }
	}
	return tools
}

// navShare is how far the navigation is open, from 0 to 1.
func navShare(w *gg.Window) float32 {
	to := float32(0)
	if gg.State[app](w).navOpen(w) {
		to = 1
	}
	return stage.Move(w, navID+":open", to, stage.Swift)
}

// navSize is the width of the navigation in the window w.
func navSize(w *gg.Window) float32 {
	return float32(math.Round(float64(part(narrowNav, navWidth, navShare(w)))))
}

// part is what lies at the share p of the way from a to b.
func part(a, b, p float32) float32 { return a + (b-a)*p }

func abs(x float32) float32 { return max(x, -x) }

// logoAt is how far the logo is from the left edge of the window.
func logoAt(w *gg.Window) float32 { return part(16, 18, navShare(w)) }

// navView is one control: the arrow keys move its cursor, Enter and Space
// show the entry under it.
func navView(w *gg.Window) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		a, s, width := gg.State[app](w), stage.New(w), navSize(w)
		// everything has its place at any share, so it glides as it opens
		open := navShare(w)
		full := open > 0
		focused := w.IsFocus(navID)
		if !focused {
			a.cursor = a.page
		}
		logo := []gg.View{s.LogoHome(navLogoID, stage.LogoSize, a.logoClicked)}
		if !full {
			logo[0] = s.Beside("nav_version", "Keymaster "+buildvars.Version, gg.Row(stage.Bare(gg.ContainerCfg{ID: "nav_version", Width: 28, Height: 28, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: slices.Clone(logo)})))
		} else {
			logo[0] = gg.Row(stage.Bare(gg.ContainerCfg{Width: part(28, stage.LogoSize, open), Height: 28, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: slices.Clone(logo)}))
			logo = append(logo, s.Named("Keymaster", buildvars.Version, open))
		}
		views := []gg.View{gg.Row(stage.Bare(gg.ContainerCfg{Height: stage.LogoHeight, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 8), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: logo}))}
		// beside the entries; the lines between the groups go from edge to edge
		pad := part(6, 10, open)
		group := "-"
		var entries []gg.View
		// where the entries begin, for the mark behind the current one
		high, tops := float32(0), []float32(nil)
		pages := a.nav()
		at := slices.IndexFunc(pages, func(p page) bool { return p.id == a.page })
		mark := float32(-2)
		if at >= 0 {
			// it glides to the page that is opened
			mark = stage.Move(w, navID+":mark", float32(at), stage.Swift)
		}
		for i, p := range pages {
			if p.group != group {
				group = p.group
				switch {
				case full && group != "":
					tall := part(17, 32, open)
					entries = append(entries, gg.Canvas(stage.Bare(gg.ContainerCfg{Width: width, Height: tall, Sizing: gg.FixedFixed, Content: []gg.View{
						stage.At(0, 8, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: 1, Sizing: gg.FixedFixed, Radius: gg.NoRadius, Color: stage.Faint(s.Divider(), 1-open)}))),
						stage.At(0, 0, gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: tall, Sizing: gg.FixedFixed, Padding: gg.NewPadding(min(12, tall-4), 0, 4, pad+14), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(tr(group), stage.Faint(s.Muted, open), stage.SizeSmall, false)}}))),
					}})))
					high += tall
				case group != "":
					entries = append(entries, gg.Column(stage.Bare(gg.ContainerCfg{Height: 17, Sizing: gg.FillFixed, Padding: gg.PadVH(8, 0), Content: []gg.View{s.Line()}})))
					high += 17
				}
			}
			tops = append(tops, high)
			high += navEntryHeight
			entries = append(entries, gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.PadVH(0, pad+2), Content: []gg.View{
				a.navEntry(s, p, width-2*(pad+2), open, max(0, 1-abs(mark-float32(i))), stage.Focused(w, navID) && a.cursor == p.id)}})))
		}
		var behind []gg.View
		if at >= 0 {
			y, _ := stage.Between(append(tops, high), mark)
			behind = []gg.View{stage.At(pad+2, y, gg.Row(stage.Edged(stage.Bare(gg.ContainerCfg{Width: width - 2*(pad+2), Height: navEntryHeight, Sizing: gg.FixedFixed, Color: s.Selected, Radius: gg.RadiusPx(stage.ButtonRadius)}), s.Accent)))}
		}
		views = []gg.View{
			gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.PadVH(0, pad), Content: views})),
			gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFill, Padding: gg.NewPadding(12, 0, 0, 0), Content: []gg.View{a.navScroll(s, width, high, append(behind, stage.At(0, 0, stage.Column(width, 0, entries...))))}})),
			s.Line(), a.navFoot(s, width, open)}
		return gg.Column(stage.Bare(gg.ContainerCfg{ID: navID, Focusable: true, Width: width, Sizing: gg.FixedFill, Color: s.Side, Radius: gg.NoRadius, Clip: open > 0 && open < 1, Padding: gg.NewPadding(stage.Margin, 0, 0, 0), Spacing: gg.NoSpacing,
			A11YRole: gg.AccessRoleList, A11YCfg: gg.A11YCfg{A11YLabel: tr("menu.window_title")}, OnKeyDown: a.navKeys, Content: views}))
	})
}

const (
	// navEntryHeight is how high an entry is.
	navEntryHeight = 32
	// navIcon is the size of its icon, whose middle and whose text stay
	// where they are at any size.
	navIcon = 20
)

// navEntry is the entry of p. marked is how far the mark is behind it, from 0
// to 1: its color comes and goes with it, and so does that of the pointer.
func (a *app) navEntry(s *stage.Stage, p page, width, open, marked float32, under bool) gg.View {
	fg := stage.Toward(s.Colors.Text, s.Accent, marked)
	c := gg.ContainerCfg{ID: navItemID(p.id), Width: width, Height: navEntryHeight, Sizing: gg.FixedFixed, Padding: gg.NewPadding(0, 0, 0, part(20, 21, open)-navIcon/2), Spacing: gg.SpacingPx(19 - navIcon/2.), VAlign: gg.VAlignMiddle, Color: gg.ColorTransparent, SizeBorder: gg.NoBorder, Radius: gg.RadiusPx(stage.ButtonRadius), Hover: gg.HoverStyle{Color: stage.Faint(s.SideHover, 1-marked)},
		A11YRole: gg.AccessRoleListItem, A11YCfg: gg.A11YCfg{A11YLabel: p.name()},
		OnClick: func(ctx gg.EventCtx) {
			a.cursor = p.id
			stage.WaveFrom(ctx.Window, ctx.Layout)
			a.enter(ctx.Window, p.id)
			ctx.Consume()
		}}
	// not bold as well: the name would jump as one goes there
	if a.page == p.id {
		c.A11YState = gg.AccessStateSelected
	}
	if under {
		s.Ring(&c)
	}
	icon := s.Icon(p.icon, navIcon, fg)
	c.Content = []gg.View{icon}
	if open == 0 {
		return s.Beside(c.ID, p.name(), stage.Glow(c))
	}
	c.Content = append(c.Content, s.Text(p.name(), stage.Faint(fg, open), stage.SizeText, false))
	return stage.Glow(c)
}

// navScroll is the list of the pages. Its scrollbar is in the space beside
// the entries, not over them.
func (a *app) navScroll(s *stage.Stage, width, high float32, content []gg.View) gg.View {
	return gg.Column(stage.Bare(gg.ContainerCfg{ID: "nav_scroll", Scrollable: true, ScrollMode: gg.ScrollVerticalOnly, ScrollbarCfgY: s.Scrollbar(),
		Width: width, Sizing: gg.FixedFill, Padding: gg.PadVH(2, 0), Spacing: gg.NoSpacing,
		Content: []gg.View{gg.Canvas(stage.Bare(gg.ContainerCfg{Width: width, Height: high, Sizing: gg.FixedFixed, Content: content}))}}))
}

// IDs of what is below the entries of the navigation.
const (
	// NavDatabaseID is the ID of the databases in the menu; one to change to
	// is NavDatabaseID, "_" and the name of its profile.
	NavDatabaseID = "nav_connection"
	// NavPersonID is the ID of who uses Keymaster.
	NavPersonID = "nav_person"
	// NavToggleID opens and closes the navigation; NavBackID and
	// NavForwardID go through the pages one has seen.
	NavToggleID  = "nav_toggle"
	NavBackID    = "nav_back"
	NavForwardID = "nav_forward"
)

// databaseNames are the types of databases as one writes them.
var databaseNames = map[string]string{"sqlite": "SQLite", "postgres": "PostgreSQL", "mysql": "MySQL"}

func databaseName(kind string) string {
	if kind == "server" {
		return tr("gui.database_server")
	}
	return cmp.Or(databaseNames[kind], kind, tr("gui.connected"))
}

// workspace is the database one works on, by the name of its profile, its
// type and whether it is open.
func (a *app) workspace() (name, kind string, open bool) {
	if a.opening != "" {
		return a.opts.shown(a.opening), tr("gui.profile_opening"), false
	}
	return a.opts.shown(a.opts.Profile), databaseName(a.opts.Database), true
}

// menu is what belongs to who uses Keymaster: the databases to change to, the
// settings and the help. Who it is stands on its button.
func (a *app) menu() []stage.Item {
	var items []stage.Item
	if a.opts.Profiles != nil {
		items = append(items, stage.Item{ID: NavDatabaseID, Label: tr("gui.databases"), Head: true})
		if a.opts.Open != nil {
			// an unreadable list tells why where one manages it
			ps, _ := a.opts.Profiles.List()
			for _, p := range ps {
				items = append(items, stage.Item{ID: NavDatabaseID + "_" + p.Name, Icon: stage.IconData, Label: p.Shown(), Note: databaseName(p.Type), On: p.Name == a.opts.Profile, Do: func(w *gg.Window) { a.change(w, p.Name) }})
			}
		}
		items = append(items, stage.Item{ID: NavDatabaseID + "_manage", Icon: stage.IconEdit, Label: tr("settings.manage_profiles"), Do: func(w *gg.Window) {
			a.settings().OpenProfiles(w)
			a.show(w, "settings")
		}})
	}
	for i, p := range aside {
		it := stage.Item{ID: navItemID(p.id), Icon: p.icon, Label: p.name(), Line: i == 0, Do: func(w *gg.Window) {
			if p.id == "settings" {
				a.settings().CloseProfiles()
			}
			a.show(w, p.id)
		}}
		if p.id == "help" {
			it.Note = kit.ShortcutOf(kit.Help)
		}
		items = append(items, it)
	}
	return items
}

// navFoot is who uses Keymaster and the database they work on. It opens the
// menu with all that is about them and not about the records.
func (a *app) navFoot(s *stage.Stage, width, open float32) gg.View {
	const side, face, gap = 8, 32, 10
	full := open > 0
	// closed, the row is as wide as the picture
	pad := part((narrowNav-face-2*side)/2, 8, open)
	name, row := cmp.Or(a.person.Name(), tr("gui.person.title")), width-2*pad
	place, kind, ready := a.workspace()
	whole := strings.TrimPrefix(place+" · "+kind, " · ")
	if place == "" {
		place = kind
	}
	content := []gg.View{s.Avatar(a.person.Avatar(), face)}
	if full {
		text, dot := float32(navWidth-2*8-2*side-face-2*gap-16), s.Good
		if !ready {
			dot = s.Control
		}
		if s.TextWidth(whole, stage.SizeSmall, false) <= text-14 {
			place = whole
		}
		content = append(content, stage.Column(text, 1,
			s.Text(shortUser(s, name, stage.SizeText, true, text), stage.Faint(s.Colors.Text, open), stage.SizeText, true),
			stage.Row(text, 6, stage.Dot(stage.Faint(dot, open)), s.Text(s.Short(place, stage.SizeSmall, false, text-14), stage.Faint(s.Muted, open), stage.SizeSmall, false))),
			s.Icon(stage.IconUpDown, 16, s.Muted))
	}
	on := slices.ContainsFunc(aside, func(p page) bool { return p.id == a.page })
	button := s.Switcher(NavPersonID, name+", "+i18n.T("gui.database_in_use", whole), row, 48, on, a.menu, content...)
	if !full {
		button = s.Beside(NavPersonID, name+" · "+whole, button)
	}
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadVH(8, pad), Content: []gg.View{button}}))
}

// shortUser cuts name to width; of `computer\user` the user stays whole as long
// as there is room.
func shortUser(s *stage.Stage, name string, size float32, bold bool, width float32) string {
	if i := strings.LastIndex(name, `\`); i > 0 && s.TextWidth(name, size, bold) > width {
		if left := width - s.TextWidth(name[i:], size, bold); left >= 24 {
			return s.Short(name[:i], size, bold, left) + name[i:]
		}
		name = name[i+1:]
	}
	return s.Short(name, size, bold, width)
}

func (a *app) navKeys(ctx gg.EventCtx) {
	nav := a.nav()
	i := slices.IndexFunc(nav, func(p page) bool { return p.id == a.cursor })
	switch ctx.Event.KeyCode {
	case gg.KeyDown:
		i = min(i+1, len(nav)-1)
	case gg.KeyUp:
		i = max(i-1, 0)
	case gg.KeyHome:
		i = 0
	case gg.KeyEnd:
		i = len(nav) - 1
	case gg.KeyEnter, gg.KeySpace:
		stage.WaveFrom(ctx.Window, ctx.Layout)
		a.enter(ctx.Window, a.cursor)
	default:
		return
	}
	a.cursor = nav[max(i, 0)].id
	ctx.Consume()
}

func pageView(w *gg.Window) gg.View {
	a := gg.State[app](w)
	s := stage.New(w)
	ww, _ := w.WindowSize()
	room := float32(ww) - navSize(w) - 2*kit.Margin
	return kit.Within(w, room, func() gg.View {
		title := a.page
		for _, p := range append(slices.Clip(a.nav()), aside...) {
			if p.id == a.page {
				title = p.name()
			}
		}
		body := kit.Muted(tr("gui.pending"))
		var head gg.View
		below, list := float32(kit.Margin), ""
		if p := a.pages[a.page]; p != nil {
			a.seen[a.page] = true
			if body, list = kit.Reaches(w, func() gg.View { return p.View(w) }); list != "" {
				below = 0
			}
			var actions []gg.View
			if h, ok := p.(kit.Headed); ok {
				actions = h.Actions(w)
			}
			subtitle := ""
			if t, ok := p.(kit.Subtitled); ok {
				subtitle = t.Subtitle()
			}
			head = kit.HeaderWith(title, subtitle, actions...)
			if b, ok := p.(kit.Backed); ok {
				if h := b.Header(w); h != nil {
					head = h
				}
			}
		} else {
			head = kit.Header(title)
		}
		// not as wide as the body, which has its scrollbar beside the room
		head = gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Content: []gg.View{head}}))
		width, height := float32(ww)-navSize(w), stage.Under(w)
		content := gg.Column(gg.ContainerCfg{
			ID:         pageID,
			Width:      width,
			Height:     height,
			Sizing:     gg.FixedFixed,
			SizeBorder: gg.NoBorder,
			Padding:    gg.NewPadding(kit.Margin, kit.Margin, below, kit.Margin),
			Spacing:    gg.SpacingPx(20),
			Content:    []gg.View{head, body},
		})
		if list != "" {
			content = gg.Canvas(stage.Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Content: []gg.View{
				stage.At(0, 0, content), stage.At(0, height-stage.Below, s.FadeBelow(list, width))}}))
		}
		return s.Backdrop(a.opts.Prefs.Background, stage.PageVeil, width, height, content)
	})
}
