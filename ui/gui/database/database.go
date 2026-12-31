// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package database is the database page: back up to a file, restore from
// one, and migrate into another database, with or without the audit log.
package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Migrate copies the database of source into the database dbType/dsn.
type Migrate func(ctx context.Context, source client.Client, dbType, dsn string, opts client.ExportOptions) error

// The actions of the page.
const (
	ActionBackup  = "backup"
	ActionRestore = "restore"
	ActionMigrate = "migrate"
)

// IDs of the page's controls; the segment of an action is ActionID, "_" and
// the action.
const (
	ActionID    = "database_action"
	PathID      = "database_path"
	BrowseID    = "database_browse"
	TypeID      = "database_type"
	DSNID       = "database_dsn"
	AuditID     = "database_audit"
	AuditDaysID = "database_audit_days"
	AuditMaxID  = "database_audit_max"
	StartID     = "database_start"
)

var dbTypes = []string{"sqlite", "postgres", "mysql"}

// sideBySide is the room the form and the card need beside each other.
const sideBySide = 700

// Page backs up, restores and migrates the database.
type Page struct {
	cl      client.Client
	migrate Migrate
	form    *form.Form

	action, path, dbType, dsn string
	audit                     bool
	auditDays, auditMax       int

	// counts is what the database holds, nil until first counted
	counts   *counts
	counting bool
}

// *[Page] counts again when shown again.
var _ kit.Refresher = (*Page)(nil)

// counts is what the database holds.
type counts struct {
	accounts, keys, rules, tags, audit int
	// more is set if the audit log has more entries than were counted
	more bool
	err  error
}

// New is the database page; without migrate it offers backup and restore only.
func New(cl client.Client, migrate Migrate) *Page {
	p := &Page{cl: cl, migrate: migrate, action: ActionBackup, dbType: "postgres"}
	types := make([]form.Option, len(dbTypes))
	for i, t := range dbTypes {
		types[i] = form.Option{Value: t, Label: t}
	}
	p.form = form.New(
		form.Group(func() []form.Field {
			if p.action != ActionMigrate {
				return nil
			}
			return []form.Field{
				form.NewSelect(TypeID, i18n.T("database.type"), &p.dbType, func() []form.Option { return types }),
				form.NewText(DSNID, i18n.T("database.dsn"), &p.dsn).Masked().Hint(i18n.T("database.dsn_hint")),
			}
		}),
		form.Group(func() []form.Field {
			if p.action == ActionRestore {
				return nil
			}
			fields := []form.Field{form.NewCheck(AuditID, i18n.T("database.audit"), &p.audit)}
			if p.audit {
				fields = append(fields,
					form.Number(AuditDaysID, i18n.T("database.audit_days"), &p.auditDays, 0, 100000),
					form.Number(AuditMaxID, i18n.T("database.audit_max"), &p.auditMax, 0, 100000000),
					form.Note(func() string { return i18n.T("database.zero_all") }),
				)
			}
			return fields
		}),
	)
	return p
}

// changed sets what an action starts with: like the CLI, backups leave the
// audit log out and migrations copy it.
func (p *Page) changed(action string) { p.audit = action == ActionMigrate }

// Refresh counts the database again.
func (p *Page) Refresh(w *gg.Window) {
	if p.counting {
		return
	}
	p.counting = true
	kit.Load(w, p.count, func(_ *gg.Window, c counts, err error) {
		p.counting = false
		if errors.Is(err, context.Canceled) {
			return
		}
		c.err = err
		p.counts = &c
	})
}

// count reads how much there is of everything. Of the audit log, which has no
// retention, it counts one window at most.
func (p *Page) count(ctx context.Context) (counts, error) {
	var c counts
	accounts, err := p.cl.ListAccounts(ctx)
	if err != nil {
		return c, err
	}
	keys, err := p.cl.ListPublicKeys(ctx)
	if err != nil {
		return c, err
	}
	rules, err := p.cl.ListRules(ctx, true)
	if err != nil {
		return c, err
	}
	tags, err := p.cl.ListTags(ctx)
	if err != nil {
		return c, err
	}
	logs, complete, err := auditdisplay.Newest(ctx, p.cl, 0)
	if err != nil {
		return c, err
	}
	return counts{accounts: len(accounts), keys: len(keys), rules: len(rules), tags: len(tags), audit: len(logs), more: !complete}, nil
}

// View is the form of the chosen action with, beside or below it, what the
// database holds.
func (p *Page) View(w *gg.Window) gg.View {
	if p.counts == nil {
		p.Refresh(w)
	}
	s, room := stage.New(w), kit.Room(w)
	left, right := room, room
	wide := room >= sideBySide
	if wide {
		left = float32(int((room - 16) * .52))
		right = room - 16 - left
	}
	parts := []gg.View{p.task(w, s, left), p.contents(s, right)}
	below := stage.Column(room, 16, parts...)
	if wide {
		below = gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(16), Content: parts}))
	}
	return kit.PageScroll(w, "database_scroll", stage.Column(room, 16, p.actions(s, room), below))
}

// actions are the cards to choose what to do.
func (p *Page) actions(s *stage.Stage, width float32) gg.View {
	names := []string{ActionBackup, ActionRestore}
	if p.migrate != nil {
		names = append(names, ActionMigrate)
	}
	icons := map[string]string{ActionBackup: stage.IconCopy, ActionRestore: stage.IconReload, ActionMigrate: stage.IconArrow}
	options := make([]stage.Option, len(names))
	for i, a := range names {
		options[i] = stage.Option{Value: a, Label: i18n.T("gui.database.tab_" + a), Hint: i18n.T("gui.database.about_" + a), Icon: icons[a]}
	}
	columns := len(names)
	if width < 560 {
		columns = 1
	}
	return s.Choices(ActionID, options, p.action, width, columns, func(_ *gg.Window, v string) {
		if v != p.action {
			p.action = v
			p.changed(v)
		}
	})
}

// task is the card with the form of the chosen action and the button to start
// it.
func (p *Page) task(w *gg.Window, s *stage.Stage, width float32) gg.View {
	inner := width - 2*stage.Pad
	var views []gg.View
	if p.action == ActionRestore {
		views = append(views, s.Banner(inner, stage.ToneBad, stage.IconWarn, i18n.T("gui.database.restore_warning_title"), i18n.T("gui.database.restore_warning")))
	}
	if p.action != ActionMigrate {
		views = append(views, p.file(s, inner))
	}
	if p.action != ActionRestore {
		views = append(views, kit.Within(w, inner, func() gg.View { return p.form.View(w) }))
	}
	start := []kit.ButtonOption{}
	if p.action == ActionRestore {
		start = append(start, kit.Danger())
	}
	return gg.Column(s.Sheet(width, i18n.T("database.action_"+p.action), nil, stage.Inset(width, 16, views...),
		stage.ListLine(width, 56, stage.Gap(), kit.PrimaryButton(StartID, i18n.T("gui.database.tab_"+p.action), p.start, start...))))
}

// file is the backup file with the button to pick it.
func (p *Page) file(s *stage.Stage, width float32) gg.View {
	browse := i18n.T("gui.browse")
	in := stage.Input{ID: PathID, Value: p.path, Label: i18n.T("database.path"), Width: width - s.ButtonWidth(browse) - 8,
		Change: func(_ *gg.Window, v string) { p.path = v }, Enter: p.start}
	hint := i18n.T("gui.path_hint")
	if p.action == ActionBackup {
		in.Placeholder, hint = backup.FileName("", time.Now()), i18n.T("gui.path_backup_hint")
	}
	return s.Labelled(i18n.T("database.path"), stage.Row(width, 8, s.Input(in), kit.Button(BrowseID, browse, p.browse)), hint, "", width)
}

// contents is the card with what the database holds, each leading to its page.
func (p *Page) contents(s *stage.Stage, width float32) gg.View {
	var c counts
	if p.counts != nil {
		c = *p.counts
	}
	number := func(n int, more bool) string {
		switch {
		case p.counts == nil:
			return "…"
		case c.err != nil:
			return "–"
		case more:
			return strconv.Itoa(n) + "+"
		}
		return strconv.Itoa(n)
	}
	row := func(page, icon, label, n string) gg.View {
		return s.ListRow("database_open_"+page, label+": "+n, width, 52, func(w *gg.Window) { kit.GoTo(w, kit.Place{Page: page}) },
			s.Tile(icon, 32, s.Accent, s.Selected), s.Text(label, s.Colors.Text, stage.SizeText, false), stage.Gap(),
			s.Text(n, s.Colors.Text, stage.SizeText, true), s.Icon(stage.IconRight, 16, s.Muted))
	}
	parts := []gg.View{
		row("accounts", stage.IconAccount, i18n.T("menu.accounts"), number(c.accounts, false)),
		row("publickeys", stage.IconKey, i18n.T("gui.database.count_keys"), number(c.keys, false)),
		row("rules", stage.IconRule, i18n.T("menu.rules"), number(c.rules, false)),
		row("tags", stage.IconTag, i18n.T("menu.tags"), number(c.tags, false)),
		row("auditlog", stage.IconLog, i18n.T("auditlog.entry_plural"), number(c.audit, c.more)),
	}
	if c.err != nil {
		parts = append(parts, stage.Inset(width, 0, s.Paragraph(i18n.T("gui.database.counts_failed", c.err), s.Bad, stage.SizeSmall, false, width-2*stage.Pad)))
	}
	return gg.Column(s.Sheet(width, i18n.T("gui.database.in_database"), nil, parts...))
}

// browse picks the file in the system's file dialog.
func (p *Page) browse(w *gg.Window) {
	done := func(r gg.NativeDialogResult, w *gg.Window) {
		if paths := r.PathStrings(); r.Status == gg.DialogOK && len(paths) == 1 {
			p.path = paths[0]
		}
	}
	filters := []gg.NativeFileFilter{{Name: i18n.T("database.path"), Extensions: []string{"zst"}}}
	if p.action == ActionBackup {
		w.NativeSaveDialog(gg.NativeSaveDialogCfg{OnDone: done, Title: i18n.T("database.action_backup"),
			DefaultName: backup.FileName("", time.Now()), DefaultExtension: "zst", Filters: filters, ConfirmOverwrite: true})
		return
	}
	w.NativeOpenDialog(gg.NativeOpenDialogCfg{OnDone: done, Title: i18n.T("database.action_restore"), Filters: filters})
}

func (p *Page) start(w *gg.Window) {
	if !p.form.Validate() {
		return
	}
	opts := backup.Audit(p.audit, p.auditDays, p.auditMax, time.Now())
	path := strings.TrimSpace(p.path)
	switch p.action {
	case ActionBackup:
		p.backup(w, inHome(backup.FileName(path, time.Now())), opts)
	case ActionRestore:
		if path != "" {
			path = inHome(path)
		}
		p.restore(w, path)
	case ActionMigrate:
		p.migrateTo(w, p.dbType, strings.TrimSpace(p.dsn), opts)
	}
}

// inHome makes a relative path start in the home folder: the working
// directory of a program started from a file manager means nothing to its
// user.
func inHome(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, path)
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// done reports a finished run and counts again, as it may have changed the
// database.
func (p *Page) done(w *gg.Window, err error, failed, succeeded string, args ...any) {
	p.Refresh(w)
	title := i18n.T("database.title")
	switch {
	case errors.Is(err, context.Canceled):
		kit.Message(w, title, i18n.T("deploy.op_cancelled"))
	case err != nil:
		kit.Error(w, title, errors.New(i18n.T(failed, err)))
	default:
		kit.Message(w, title, i18n.T(succeeded, args...))
	}
}

func (p *Page) backup(w *gg.Window, path string, opts client.ExportOptions) {
	write := func(w *gg.Window) {
		kit.Busy(w, i18n.T("database.backing_up"), func(ctx context.Context) error { return backup.Save(ctx, p.cl, path, opts) },
			func(w *gg.Window, err error) { p.done(w, err, "database.backup_failed", "database.backed_up", path) })
	}
	if _, err := os.Stat(path); err == nil {
		kit.Choose(w, i18n.T("database.title"), i18n.T("database.overwrite", path), []string{i18n.T("database.btn_overwrite")},
			func(w *gg.Window, _ int) { write(w) })
		return
	}
	write(w)
}

func (p *Page) restore(w *gg.Window, path string) {
	if path == "" {
		kit.Message(w, i18n.T("database.title"), i18n.T("database.path_required"))
		return
	}
	kit.ConfirmDanger(w, i18n.T("database.title"), i18n.T("database.confirm_restore", path), i18n.T("database.btn_restore"),
		func(w *gg.Window) {
			kit.Busy(w, i18n.T("database.restoring"), func(ctx context.Context) error { return backup.Load(ctx, p.cl, path) },
				func(w *gg.Window, err error) { p.done(w, err, "database.restore_failed", "database.restored") })
		})
}

func (p *Page) migrateTo(w *gg.Window, dbType, dsn string, opts client.ExportOptions) {
	if dsn == "" {
		kit.Message(w, i18n.T("database.title"), i18n.T("database.dsn_required"))
		return
	}
	confirm := "database.confirm_migrate"
	if opts.Audit {
		confirm = "database.confirm_migrate_audit"
	}
	kit.Choose(w, i18n.T("database.title"), i18n.T(confirm, dbType), []string{i18n.T("database.btn_migrate")},
		func(w *gg.Window, _ int) {
			kit.Busy(w, i18n.T("database.migrating"), func(ctx context.Context) error { return p.migrate(ctx, p.cl, dbType, dsn, opts) },
				func(w *gg.Window, err error) { p.done(w, err, "database.migrate_failed", "database.migrated") })
		})
}
