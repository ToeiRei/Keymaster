// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package database is the database page: back up to a file, restore from
// one, and migrate into another database, with or without the audit log.
package database

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
)

// Migrate copies the current database into the database dbType/dsn,
// replacing its keys, accounts, tags and rules.
type Migrate func(ctx context.Context, dbType, dsn string, opts client.ExportOptions) error

// The actions of the page.
const (
	actionBackup  = "backup"
	actionRestore = "restore"
	actionMigrate = "migrate"
)

var dbTypes = []string{"sqlite", "postgres", "mysql"}

var initial = data{Action: actionBackup, Type: "postgres"}

type data struct {
	Action    string `form:"action"`
	Path      string `form:"path"`
	Full      bool   `form:"full"`
	Type      string `form:"type"`
	DSN       string `form:"dsn"`
	Audit     bool   `form:"audit"`
	AuditDays int    `form:"audit_days"`
	AuditMax  int    `form:"audit_max"`
}

// Page backs up, restores and migrates the database.
type Page struct {
	cl      client.Client
	migrate Migrate
	self    *kit.Ctx
	shown   string

	form      *form.Form[data]
	action    *form.Radio[string]
	path      *form.Text
	full      *form.Checkbox
	dbType    *form.Radio[string]
	dsn       *form.Text
	audit     *form.Checkbox
	auditDays *form.Number
	auditMax  *form.Number
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Mounter]
var _ kit.Mounter = (*Page)(nil)

// [Page] implements [kit.Guarded]
var _ kit.Guarded = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

// New is the database page; without migrate it offers backup and restore
// only.
func New(cl client.Client, migrate Migrate) *Page {
	p := &Page{cl: cl, migrate: migrate}
	actions := []string{actionBackup, actionRestore}
	if migrate != nil {
		actions = append(actions, actionMigrate)
	}
	p.action = form.NewRadio("action", i18n.Text("database.action"), actions, func(a string) string { return i18n.T("database.action_" + a) })
	p.path = form.NewText("path", i18n.Text("database.path"))
	p.full = form.NewCheckbox("full", i18n.Text("database.full")).Hint(i18n.Text("database.full_hint"))
	p.dbType = form.NewRadio("type", i18n.Text("database.type"), dbTypes, func(t string) string { return t })
	p.dsn = form.NewText("dsn", i18n.Text("database.dsn")).Hint(i18n.Text("database.dsn_hint"))
	p.audit = form.NewCheckbox("audit", i18n.Text("database.audit"))
	p.auditDays = form.NewNumber("audit_days", i18n.Text("database.audit_days")).Range(0, 100000).Hint(i18n.Text("database.zero_all"))
	p.auditMax = form.NewNumber("audit_max", i18n.Text("database.audit_max")).Range(0, 100000000).Hint(i18n.Text("database.zero_all"))
	p.form = form.New[data](
		p.action,
		p.path,
		p.full,
		p.dbType,
		p.dsn,
		p.audit,
		form.Row(p.auditDays, p.auditMax),
		form.Row(form.NewButton(i18n.Text("database.btn_start"), form.Do(form.Submit), keys.Save())).Right(),
	).
		SetInitial(initial).
		DiscardGuard(crud.DiscardGuard).
		OnChange(func(*kit.Ctx) tea.Cmd { p.show(); return nil }).
		OnReset(func(*kit.Ctx) tea.Cmd { p.show(); return nil }).
		OnSubmit(func(_ *kit.Ctx, d data, err error) tea.Cmd { return p.start(d, err) })
	p.show()
	return p
}

// show shows the fields the chosen action needs.
func (p *Page) show() {
	d, _ := p.form.Get()
	exports := d.Action != actionRestore
	if d.Action != p.shown {
		// like the CLI: backups leave the audit log out, migrations copy it
		p.shown = d.Action
		if audit := d.Action == actionMigrate; exports && d.Audit != audit {
			d.Audit = audit
			_ = p.form.Set(d)
		}
	}
	p.path.Hide(d.Action == actionMigrate)
	p.full.Hide(d.Action != actionRestore)
	p.dbType.Hide(d.Action != actionMigrate)
	p.dsn.Hide(d.Action != actionMigrate)
	p.audit.Hide(!exports)
	p.auditDays.Hide(!exports || !d.Audit)
	p.auditMax.Hide(!exports || !d.Audit)
	if d.Action == actionBackup {
		p.path.Hint(i18n.Text("database.path_backup_hint")).Placeholder(i18n.RawText(backup.FileName("", time.Now())))
	} else {
		p.path.Hint(nil).Placeholder(nil)
	}
}

func (p *Page) Title() string { return i18n.T("database.title") }

func (p *Page) Mount(c *kit.Ctx) tea.Cmd { p.self = c; return nil }

func (p *Page) Children() []kit.Component   { return []kit.Component{p.form} }
func (p *Page) FocusedChild() kit.Component { return p.form }

func (p *Page) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(p.form, 0, 0, w, h) }

// Unsaved keeps a filled in form from being left by accident.
func (p *Page) Unsaved() bool { return p.form.Changed() }

// done reports a finished run; afterwards the form counts d as its start.
func (p *Page) done(d data, err error, failed, succeeded string, args ...any) tea.Cmd {
	c := p.self
	switch {
	case errors.Is(err, context.Canceled):
		message.Open(c, message.Warning, i18n.Text("deploy.op_cancelled"), nil)
	case err != nil:
		message.Open(c, message.Error, i18n.Text(failed, err), nil)
	default:
		p.form.SetInitial(d)
		message.Open(c, message.Info, i18n.Text(succeeded, args...), nil)
	}
	return nil
}

// expand resolves a leading ~ to the home directory.
func expand(path string) string {
	rest, ok := strings.CutPrefix(path, "~")
	if !ok || rest != "" && rest[0] != '/' && rest[0] != filepath.Separator {
		return path
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, rest)
	}
	return path
}

func (p *Page) start(d data, err error) tea.Cmd {
	if err != nil {
		return nil
	}
	opts := backup.Audit(d.Audit, d.AuditDays, d.AuditMax, time.Now())
	path := expand(strings.TrimSpace(d.Path))
	switch d.Action {
	case actionBackup:
		p.backup(d, backup.FileName(path, time.Now()), opts)
	case actionRestore:
		p.restore(d, path, d.Full)
	case actionMigrate:
		p.migrateTo(d, d.Type, strings.TrimSpace(d.DSN), opts)
	}
	return nil
}

func (p *Page) backup(d data, path string, opts client.ExportOptions) {
	c := p.self
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	write := func() tea.Cmd {
		work := func(ctx context.Context, _ progress.Report) error {
			var buf bytes.Buffer
			if err := backup.Write(ctx, p.cl, &buf, opts); err != nil {
				return err
			}
			// 0600: the backup holds private keys
			return os.WriteFile(path, buf.Bytes(), 0o600)
		}
		progress.New(progress.Spinner, i18n.Text("database.backing_up"), work).Cancellable().Open(c, func(err error) tea.Cmd {
			return p.done(d, err, "database.backup_failed", "database.backed_up", path)
		})
		return nil
	}
	if _, err := os.Stat(path); err == nil {
		choice.Open(c, i18n.Text("database.overwrite", path),
			keep(),
			choice.Choice{Label: i18n.Text("database.btn_overwrite"), Do: write},
		)
		return
	}
	write()
}

func (p *Page) restore(d data, path string, full bool) {
	c := p.self
	if path == "" {
		message.Open(c, message.Info, i18n.Text("database.path_required"), nil)
		return
	}
	run := func() tea.Cmd {
		work := func(ctx context.Context, _ progress.Report) error {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			return backup.Read(ctx, p.cl, f, full)
		}
		progress.New(progress.Spinner, i18n.Text("database.restoring"), work).Cancellable().Open(c, func(err error) tea.Cmd {
			return tea.Batch(p.done(d, err, "database.restore_failed", "database.restored"), c.Emit(dashboard.Reload{}))
		})
		return nil
	}
	if !full {
		run()
		return
	}
	choice.Open(c, i18n.Text("database.confirm_full", path),
		keep(),
		choice.Choice{Label: i18n.Text("database.btn_restore"), Do: run},
	)
}

func (p *Page) migrateTo(d data, dbType, dsn string, opts client.ExportOptions) {
	c := p.self
	if dsn == "" {
		message.Open(c, message.Info, i18n.Text("database.dsn_required"), nil)
		return
	}
	run := func() tea.Cmd {
		work := func(ctx context.Context, _ progress.Report) error { return p.migrate(ctx, dbType, dsn, opts) }
		progress.New(progress.Spinner, i18n.Text("database.migrating"), work).Cancellable().Open(c, func(err error) tea.Cmd {
			return p.done(d, err, "database.migrate_failed", "database.migrated")
		})
		return nil
	}
	confirm := "database.confirm_migrate"
	if opts.Audit {
		confirm = "database.confirm_migrate_audit"
	}
	choice.Open(c, i18n.Text(confirm, dbType),
		keep(),
		choice.Choice{Label: i18n.Text("database.btn_migrate"), Do: run},
	)
}

// keep is the harmless answer of a confirmation.
func keep() choice.Choice {
	return choice.Choice{Label: i18n.Text("crud.btn_cancel"), Keys: []key.Binding{keys.Cancel()}, ClickOutside: true}
}
