// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core/db"
)

const (
	key1 = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	key2 = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJDpgkUA0aPPBfXTbXqcsnXqiFrXAsTDTvBWvBlvHFB3"
	key3 = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPbp1SmgHwLXPyzMPoTVcMGSMVpTBRkZZvPgZcXVCH1f"
)

// story is a core that several people work on.
type story struct {
	*testing.T
	*Core
	phone context.Context
	id    api.DeviceId
}

func newStory(t *testing.T) *story {
	c, err := OpenMemory("test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	d, err := c.AddDevice(t.Context(), "phone", key3)
	if err != nil {
		t.Fatal(err)
	}
	return &story{t, c, api.WithActor(t.Context(), api.Actor{User: "phone", Host: "100.64.0.7", Device: d.Id}), d.Id}
}

func (s *story) ok(err error) {
	s.Helper()
	if err != nil {
		s.Fatal(err)
	}
}

func must[T any](v T, err error) func(s *story) T {
	return func(s *story) T { s.Helper(); s.ok(err); return v }
}

func (s *story) account(ctx context.Context, host string, tags ...string) api.Account {
	s.Helper()
	return must(s.AddAccount(ctx, api.AccountData{"root", host, 22, "", "ssh", map[string]string{"private_key": testPrivateKeyPEM(s.T)}, tags, nil}))(s)
}

// state is everything a rollback may touch, as text.
func (s *story) state() string {
	s.Helper()
	var b strings.Builder
	ks, as, rs, ts, ds := must(s.ListPublicKeys(s.Context()))(s), must(s.ListAccounts(s.Context()))(s), must(s.ListRules(s.Context(), true))(s), must(s.ListTags(s.Context()))(s), must(s.ListDevices(s.Context()))(s)
	for _, k := range ks {
		fmt.Fprintf(&b, "%+v\n", k)
	}
	var secrets []string
	s.ok(s.bun.NewSelect().Model((*db.AccountModel)(nil)).Column("connector_secret").Order("id").Scan(s.Context(), &secrets))
	fmt.Fprintf(&b, "%+v\n%q\n%+v\n%+v\n", as, secrets, rs, ts)
	for _, d := range ds {
		if !d.Removed {
			fmt.Fprintf(&b, "%s\n", d.Name)
		}
	}
	return b.String()
}

func (s *story) rollback() api.Rollback {
	s.Helper()
	return s.rollbackSince(time.Now().Add(-time.Hour))
}

func (s *story) rollbackSince(since time.Time) api.Rollback {
	s.Helper()
	preview := must(s.PreviewRollback(s.Context(), s.id, since))(s)
	done := must(s.RollbackDevice(s.Context(), s.id, since, preview.Digest))(s)
	if fmt.Sprint(preview.Undone, preview.Kept, preview.Accounts) != fmt.Sprint(done.Undone, done.Kept, done.Accounts) {
		s.Errorf("the preview showed\n%+v\nbut it did\n%+v", preview, done)
	}
	return done
}

func TestRollbackUndoesAllThatADeviceDid(t *testing.T) {
	s := newStory(t)
	ctx, phone := s.Context(), s.phone
	expiry := time.Now().Add(48 * time.Hour)
	alice := must(s.AddPublicKey(ctx, api.NewPublicKey{"ssh-ed25519", strings.Fields(key1)[1], "alice", "", expiry, []string{"admins", "team"}, false}))(s)
	web, mail := s.account(ctx, "web", "prod"), s.account(ctx, "mail", "prod", "mx")
	rule := must(s.CreateRule(ctx, api.Rule{PublicKeyTag: "admins", AccountTag: "prod"}))(s)
	must(s.CreateRule(ctx, api.Rule{PublicKeyId: alice.Id, AccountId: mail.Id}))(s)
	s.ok(s.UpdateTag(ctx, "prod", "red", "live"))
	before := s.state()

	mallory := must(s.AddPublicKey(phone, api.NewPublicKey{"ssh-ed25519", strings.Fields(key2)[1], "mallory", "", time.Time{}, []string{"admins"}, true}))(s)
	must(s.EditPublicKey(phone, alice.Id, "nobody", "x", time.Time{}, []string{"team", "new"}))(s)
	must(s.UpdateRule(phone, rule.Id, expiry))(s)
	s.ok(s.EditTag(phone, "prod", api.Tag{Name: "live", Color: "blue"}))
	must(s.EditAccount(phone, web.Id, api.AccountData{"evil", "elsewhere", 2222, "", "ssh", map[string]string{"private_key": testPrivateKeyPEM(t)}, []string{"mx"}, nil}))(s)
	must(s.SetAccountActive(phone, mail.Id, false))(s)
	s.ok(s.DeleteAccounts(phone, mail.Id))
	s.account(phone, "new", "prod")
	must(s.UpdatePublicKey(phone, mallory.Id, "harmless", "", time.Time{}))(s)
	s.ok(s.DeletePublicKeys(phone, alice.Id))
	must(s.AddDevice(phone, "backdoor", key2))(s)
	s.ok(s.SetServerPassword(phone, "mallory"))
	if s.state() == before {
		t.Fatal("nothing happened")
	}

	r := s.rollback()
	if after := s.state(); after != before {
		t.Errorf("before\n%s\nafter\n%s", before, after)
	}
	if len(r.Kept) != 0 || len(r.Undone) == 0 {
		t.Errorf("kept %+v, undone %d", r.Kept, len(r.Undone))
	}
	if len(r.OnHosts) != 1 || r.OnHosts[0].Action != "server.password" {
		t.Errorf("left to a human: %+v", r.OnHosts)
	}
	for _, c := range r.Undone {
		if c.Field == "connectorSecret" && (!c.Secret || c.Before+c.After != "") {
			t.Errorf("a secret is shown: %+v", c)
		}
	}
	if again := s.rollback(); len(again.Undone) != 0 {
		t.Errorf("a second one undoes %+v", again.Undone)
	}
	if s.state() != before {
		t.Error("the second one changed something")
	}
}

func TestRollbackKeepsWhatOthersDidLater(t *testing.T) {
	s := newStory(t)
	ctx, phone := s.Context(), s.phone
	alice := must(s.CreatePublicKey(ctx, key1, "alice", "", time.Time{}))(s)
	web := s.account(ctx, "web")
	gone := s.account(ctx, "gone")

	must(s.UpdatePublicKey(phone, alice.Id, "phone's", "phone's", time.Time{}))(s)
	must(s.UpdatePublicKey(ctx, alice.Id, "mine", "phone's", time.Time{}))(s)
	bob := must(s.CreatePublicKey(phone, key2, "bob", "", time.Time{}))(s)
	mine := must(s.CreateRule(ctx, api.Rule{PublicKeyId: bob.Id, AccountId: web.Id}))(s)
	s.ok(s.DeleteAccounts(phone, gone.Id))
	again := s.account(ctx, "gone")
	s.ok(s.SetAccountTags(phone, web.Id, []string{"a"}))
	s.ok(s.SetAccountTags(ctx, web.Id, []string{"a", "b"}))

	r := s.rollback()
	key := must(s.GetPublicKey(ctx, alice.Id))(s)
	if key.Comment != "mine" || key.Description != "" {
		t.Errorf("the key is %+v", key)
	}
	must(s.GetPublicKey(ctx, bob.Id))(s)
	if rules := must(s.ListRules(ctx, true))(s); len(rules) != 1 || rules[0].Id != mine.Id {
		t.Errorf("rules %+v", rules)
	}
	must(s.GetAccount(ctx, again.Id))(s)
	if tags := must(s.GetAccount(ctx, web.Id))(s).Tags; !slices.Equal(tags, []string{"b"}) {
		t.Errorf("tags %v", tags)
	}
	var kept []string
	for _, c := range r.Kept {
		kept = append(kept, fmt.Sprintf("%d/%d %s", c.Record.Kind, c.Record.Id, c.Field))
	}
	slices.Sort(kept)
	want := []string{fmt.Sprintf("1/%d comment", alice.Id), fmt.Sprintf("1/%d ", bob.Id), fmt.Sprintf("2/%d ", gone.Id)}
	slices.Sort(want)
	if !slices.Equal(kept, want) {
		t.Errorf("kept %q, want %q", kept, want)
	}
}

// What is on a host stays: a rotated key is the only one that works there.
func TestRollbackLeavesHostsAlone(t *testing.T) {
	s := newStory(t)
	ctx, phone := s.Context(), s.phone
	web, old := s.account(ctx, "web"), s.account(ctx, "old")
	must(s.UpdateAccount(phone, web.Id, "root", "web", 22, "new text", "ssh", map[string]string{"private_key": testPrivateKeyPEM(t)}))(s)
	// a rotation stores the secret without a change
	_, err := s.bun.NewUpdate().Model((*db.AccountModel)(nil)).Set("connector_secret = ?, serial = 3", "rotated").Where("id = ?", int(web.Id)).Exec(ctx)
	s.ok(err)
	s.ok(s.writeAuditLog(phone, s.bun, "account.rotate_key", api.AuditLogDetails{{"accountId", "1"}}))
	s.ok(s.deleteAccounts(phone, true, old.Id))
	reached := s.account(phone, "reached")
	s.recordContact(phone, reached.Id, nil)

	r := s.rollback()
	var m db.AccountModel
	s.ok(s.bun.NewSelect().Model(&m).Where("id = ?", int(web.Id)).Scan(ctx))
	if m.ConnectorSecret != "rotated" || m.Serial != 3 || m.Description != "" {
		t.Errorf("web is %+v", m)
	}
	if _, err := s.GetAccount(ctx, old.Id); err == nil {
		t.Error("the decommissioned account is back")
	}
	must(s.GetAccount(ctx, reached.Id))(s)
	var actions []string
	for _, l := range r.OnHosts {
		actions = append(actions, l.Action)
	}
	if !slices.Equal(actions, []string{"account.create", "account.rotate_key"}) {
		t.Errorf("left to a human: %q", actions)
	}
	if len(r.Kept) != 1 || r.Kept[0].Field != "connectorSecret" || !r.Kept[0].Secret || r.Kept[0].After != "" {
		t.Errorf("kept %+v", r.Kept)
	}
}

func TestRollbackIsForOneDeviceAndTime(t *testing.T) {
	s := newStory(t)
	must(s.CreatePublicKey(s.phone, key1, "early", "", time.Time{}))(s)
	_, err := s.bun.NewUpdate().Model((*db.AuditChangeModel)(nil)).Set("created_at = created_at - 7200").Where("1 = 1").Exec(s.Context())
	s.ok(err)
	must(s.CreatePublicKey(s.Context(), key2, "mine", "", time.Time{}))(s)
	if r := s.rollback(); len(r.Undone) != 0 || len(must(s.ListPublicKeys(s.Context()))(s)) != 2 {
		t.Errorf("undone %+v", r.Undone)
	}
	r := s.rollbackSince(time.Now().Add(-3 * time.Hour))
	if len(r.Undone) == 0 || len(must(s.ListPublicKeys(s.Context()))(s)) != 1 {
		t.Errorf("undone %+v", r.Undone)
	}
	// the rollback itself is on record, and shows what it did
	log := must(s.ListAuditLogs(s.Context(), 0, 1))(s)[0]
	if log.Action != "device.rollback" || len(log.Changes) == 0 {
		t.Errorf("logged %+v", log)
	}
}

func TestAuditEntriesShowWhatChanged(t *testing.T) {
	s := newStory(t)
	k := must(s.CreatePublicKey(s.Context(), key1, "alice", "", time.Time{}))(s)
	must(s.UpdatePublicKey(s.Context(), k.Id, "alice", "laptop", time.Unix(0, 0)))(s)
	a := s.account(s.Context(), "web")
	must(s.UpdateAccount(s.Context(), a.Id, "root", "web2", 22, "", "ssh", map[string]string{"private_key": testPrivateKeyPEM(t)}))(s)
	logs := must(s.ListAuditLogs(s.Context(), 0, 0))(s)
	want := []api.AuditChange{
		{Record: api.Record{Kind: api.AccountRecord, Id: int(a.Id)}, Field: "host", Before: "web", After: "web2"},
		{Record: api.Record{Kind: api.AccountRecord, Id: int(a.Id)}, Field: "connectorSecret", Secret: true},
	}
	if !slices.Equal(logs[0].Changes, want) {
		t.Errorf("got %+v", logs[0].Changes)
	}
	key := api.Record{Kind: api.PublicKeyRecord, Id: int(k.Id)}
	want = []api.AuditChange{{key, "description", "", "laptop", false}, {key, "expiresAt", "never", "1970-01-01T00:00:00Z", false}}
	if !slices.Equal(logs[2].Changes, want) {
		t.Errorf("got %+v", logs[2].Changes)
	}
	if text := fmt.Sprintf("%+v", logs); strings.Contains(text, "PRIVATE KEY") {
		t.Error("a secret in the audit log")
	}
}

func TestChangesAreKeptForAWhile(t *testing.T) {
	for days, want := range map[int]int{0: 1, 7: 1, 45: 2, -1: 0} {
		c, err := Open(config.Config{Database: config.ConfigDatabase{Type: "sqlite", Dsn: ":memory:"}, Server: config.ConfigServer{KeepChangesDays: days}}, "test")
		if err != nil {
			t.Fatal(err)
		}
		change := func(comment string) {
			if _, err := c.CreatePublicKey(t.Context(), key1, comment, "", time.Time{}); err != nil {
				t.Fatal(err)
			}
		}
		change("old")
		if _, err := c.bun.NewUpdate().Model((*db.AuditChangeModel)(nil)).Set("created_at = ?", time.Now().AddDate(0, 0, -40).Unix()).Where("1 = 1").Exec(t.Context()); err != nil {
			t.Fatal(err)
		}
		c.changes.pruned = time.Time{}
		change("new")
		n, err := c.bun.NewSelect().Model((*db.AuditChangeModel)(nil)).Count(t.Context())
		if err != nil || int(n) != want {
			t.Errorf("%d days: %d changes are left, %v", days, n, err)
		}
		_ = c.Close(context.Background())
	}
}

func TestDevicesArePairedOnce(t *testing.T) {
	s := newStory(t)
	for name, key := range map[string]string{"PHONE": key1, "tablet": key3 + " comment", "": key1, "a\nb": key1, "weak": "ssh-dss AAAA"} {
		if _, err := s.AddDevice(s.Context(), name, key); err == nil {
			t.Errorf("%q was added", name)
		}
	}
	s.ok(s.RemoveDevice(s.Context(), s.id))
	s.ok(s.RemoveDevice(s.Context(), s.id))
	if again := must(s.AddDevice(s.Context(), "phone", key3))(s); again.Id == s.id {
		t.Error("the id came back")
	}
	if ds := must(s.ListDevices(s.Context()))(s); len(ds) != 2 || ds[0].Removed || !ds[1].Removed {
		t.Errorf("devices %+v", ds)
	}
}

func TestThePasswordLocksADevice(t *testing.T) {
	s := newStory(t)
	check := func(password string) error { return s.CheckServerPassword(s.phone, s.id, password) }
	if err := check("anything"); !errors.Is(err, api.ErrNoPassword) {
		t.Fatalf("without a password: %v", err)
	}
	if s.SetServerPassword(s.Context(), "12345") == nil {
		t.Fatal("five characters are enough")
	}
	s.ok(s.SetServerPassword(s.Context(), "123456"))
	for i := 1; i < api.MaxUnlockAttempts; i++ {
		if err := check("wrong"); !errors.Is(err, api.ErrPasswordWrong) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	s.ok(check("123456")) // starts over
	for i := 1; i < api.MaxUnlockAttempts; i++ {
		_ = check("wrong")
	}
	if err := check("wrong"); !errors.Is(err, api.ErrDeviceLocked) {
		t.Fatalf("the last attempt: %v", err)
	}
	if err := check("123456"); !errors.Is(err, api.ErrDeviceLocked) {
		t.Fatalf("the right one is too late: %v", err)
	}
	s.ok(s.UnlockDevice(s.Context(), s.id))
	s.ok(check("123456"))
	var stored string
	s.ok(s.bun.NewSelect().Model((*db.ServerSettingModel)(nil)).Column("value").Where("name = ?", passwordSetting).Scan(s.Context(), &stored))
	if !strings.HasPrefix(stored, "$argon2id$") || strings.Contains(stored, "123456") {
		t.Errorf("stored as %q", stored)
	}
	if logs := must(s.ListAuditLogs(s.Context(), 0, 0))(s); strings.Contains(fmt.Sprintf("%+v", logs), "123456") {
		t.Error("the password is in the audit log")
	}
}

func TestADeviceIsLockedByHand(t *testing.T) {
	s := newStory(t)
	s.ok(s.SetServerPassword(s.Context(), "123456"))
	check := func() error { return s.CheckServerPassword(s.phone, s.id, "123456") }
	s.ok(check())
	s.ok(s.LockDevice(s.Context(), s.id))
	s.ok(s.LockDevice(s.Context(), s.id)) // does nothing
	if err := check(); !errors.Is(err, api.ErrDeviceLocked) {
		t.Fatalf("with the right password: %v", err)
	}
	if d := must(s.ListDevices(s.Context()))(s)[0]; !d.Locked || d.Removed {
		t.Errorf("the device is %+v", d)
	}
	locked := 0
	for _, l := range must(s.ListAuditLogs(s.Context(), 0, 0))(s) {
		if l.Action == "device.lock" {
			locked++
		}
	}
	if locked != 1 {
		t.Errorf("%d entries", locked)
	}
	s.rollback() // works for a locked one
	s.ok(s.UnlockDevice(s.Context(), s.id))
	s.ok(check())
}

func TestLoginsToTheAdminUIAreAudited(t *testing.T) {
	s := newStory(t)
	if err := s.CheckAdminPassword(s.Context(), "correct horse", false); !errors.Is(err, api.ErrNoPassword) {
		t.Fatalf("without a password: %v", err)
	}
	s.ok(s.SetServerPassword(s.Context(), "correct horse"))
	if err := s.CheckAdminPassword(s.Context(), "wrong password", false); !errors.Is(err, api.ErrPasswordWrong) {
		t.Fatalf("a wrong one: %v", err)
	}
	s.ok(s.CheckAdminPassword(s.Context(), "correct horse", false))
	s.ok(s.AdminLoggedIn(s.phone))
	var got []string
	for _, l := range must(s.ListAuditLogs(s.Context(), 0, 3))(s) {
		got = append(got, l.Action+" "+l.Details.String())
	}
	if want := []string{"server.login with=link", "server.login with=password", "server.login_failed "}; !slices.Equal(got, want) {
		t.Errorf("audit log %q, want %q", got, want)
	}
	if r := s.rollback(); len(r.OnHosts)+len(r.Undone) != 0 {
		t.Errorf("a login is nothing to undo: %+v", r)
	}
}

func TestVerifyingAdminPasswordForPasskeyEnrollmentDoesNotAuditLogin(t *testing.T) {
	s := newStory(t)
	s.ok(s.SetServerPassword(s.Context(), "correct horse"))
	s.ok(s.VerifyAdminPassword(s.Context(), "correct horse"))
	s.ok(s.AdminPasskeyChanged(s.Context(), "Laptop", true))
	if err := s.VerifyAdminPassword(s.Context(), "wrong password"); !errors.Is(err, api.ErrPasswordWrong) {
		t.Fatalf("a wrong one: %v", err)
	}
	s.ok(s.AdminPasskeyLoginFailed(s.Context()))
	var got []string
	for _, l := range must(s.ListAuditLogs(s.Context(), 0, 4))(s) {
		got = append(got, l.Action)
	}
	if want := []string{"server.passkey_login_failed", "server.login_failed", "server.passkey_added", "server.password"}; !slices.Equal(got, want) {
		t.Errorf("audit log %q, want %q", got, want)
	}
}

func TestEveryPasswordChangeMovesTheMark(t *testing.T) {
	s := newStory(t)
	mark := func() string { return must(s.AdminPasswordMark(s.Context()))(s) }
	seen := []string{mark()}
	for _, password := range []string{"correct horse", "correct horse", ""} {
		s.ok(s.SetServerPassword(s.Context(), password))
		if got := mark(); got == seen[len(seen)-1] || got != mark() {
			t.Fatalf("mark %q after %q", got, seen)
		}
		seen = append(seen, mark())
	}
}

// A backup has neither devices nor changes; a restore keeps the devices.
func TestBackupsLeaveTheServerOut(t *testing.T) {
	s := newStory(t)
	s.ok(s.SetServerPassword(s.Context(), "123456"))
	must(s.CreatePublicKey(s.phone, key1, "alice", "", time.Time{}))(s)
	fingerprint := must(s.ServerFingerprint(s.Context()))(s)
	var backup strings.Builder
	s.ok(s.ExportData(s.Context(), &backup, api.ExportOptions{Audit: true}))
	for _, secret := range []string{"argon2id", strings.Fields(key3)[1], "old_values", "DeviceId"} {
		if strings.Contains(backup.String(), secret) {
			t.Errorf("%s is in the backup", secret)
		}
	}
	s.ok(s.ImportData(s.phone, strings.NewReader(backup.String())))
	if n, err := s.bun.NewSelect().Model((*db.AuditChangeModel)(nil)).Count(s.Context()); err != nil || n != 0 {
		t.Errorf("%d changes survived, %v", n, err)
	}
	s.ok(s.CheckServerPassword(s.phone, s.id, "123456"))
	if must(s.ServerFingerprint(s.Context()))(s) != fingerprint || len(must(s.ListDevices(s.Context()))(s)) != 1 {
		t.Error("the restore changed the server")
	}
	if r := s.rollback(); len(r.OnHosts) != 1 || r.OnHosts[0].Action != "data.import" {
		t.Errorf("left to a human: %+v", r.OnHosts)
	}
}

func TestRollbackDoesOnlyWhatThePreviewShowed(t *testing.T) {
	s := newStory(t)
	since := time.Now().Add(-time.Hour)
	k := must(s.CreatePublicKey(s.Context(), key1, "alice", "", time.Time{}))(s)
	a := s.account(s.Context(), "web")
	must(s.UpdatePublicKey(s.phone, k.Id, "mallory", "", time.Time{}))(s)
	secret := func(ctx context.Context) {
		must(s.UpdateAccount(ctx, a.Id, "root", "web", 22, "", "ssh", map[string]string{"private_key": testPrivateKeyPEM(t)}))(s)
	}
	secret(s.phone)
	refused := func(why, digest string) {
		t.Helper()
		before := s.state()
		if _, err := s.RollbackDevice(s.Context(), s.id, since, digest); !errors.Is(err, api.ErrRollbackChanged) || s.state() != before {
			t.Errorf("%s: %v", why, err)
		}
	}
	preview := func() string { t.Helper(); return must(s.PreviewRollback(s.Context(), s.id, since))(s).Digest }
	refused("without a preview", "")

	seen := preview()
	if seen != preview() {
		t.Error("the same preview has another digest")
	}
	must(s.UpdatePublicKey(s.Context(), k.Id, "bob", "", time.Time{}))(s)
	refused("someone else changed a name", seen)

	seen = preview()
	secret(s.phone)
	refused("the device changed a secret again", seen)

	seen = preview()
	must(s.CreatePublicKey(s.Context(), key2, "carol", "", time.Time{}))(s)
	must(s.RollbackDevice(s.Context(), s.id, since, seen))(s)
}

func TestDeviceActivityCountsWhatADeviceDid(t *testing.T) {
	s := newStory(t)
	ctx := s.Context()
	must(s.CreatePublicKey(s.phone, key1, "early", "", time.Time{}))(s)
	must(s.CreatePublicKey(s.phone, key2, "late", "", time.Time{}))(s)
	s.ok(s.AdminLoggedIn(s.phone))
	must(s.CreatePublicKey(ctx, key3, "mine", "", time.Time{}))(s)

	logs := must(s.ListDeviceAuditLogs(ctx, s.id, 0, 0))(s)
	if len(logs) != 3 || logs[0].Action != "server.login" {
		t.Fatalf("logs %+v", logs)
	}
	if rest := must(s.ListDeviceAuditLogs(ctx, s.id, logs[0].Id, 1))(s); len(rest) != 1 || rest[0].Id != logs[1].Id {
		t.Errorf("the next page: %+v", rest)
	}
	at := time.Date(2026, 3, 1, 10, 20, 0, 0, time.UTC)
	for i, when := range []time.Time{at.Add(40 * time.Hour), at} {
		_, err := s.bun.NewUpdate().Model((*db.AuditLogModel)(nil)).Set("timestamp = ?", when).Where("id = ?", logs[i+1].Id).Exec(ctx)
		s.ok(err)
	}
	a := must(s.DeviceActivity(ctx, s.id, at.Add(-time.Hour)))(s)
	if len(a.Counts) != 2 || !a.Counts[0].Start.Equal(at.Add(-5*time.Minute)) || a.Counts[0].Count != 1 {
		t.Errorf("activity %+v", a.Counts)
	}
	if a := must(s.DeviceActivity(ctx, s.id, at.Add(time.Hour)))(s); len(a.Counts) != 1 {
		t.Errorf("since later: %+v", a.Counts)
	}
	if days := time.Since(a.KeptSince).Hours() / 24; days < 29 || days > 31 {
		t.Errorf("kept for %v days", days)
	}

	var backup bytes.Buffer
	s.ok(s.ExportData(ctx, &backup, api.ExportOptions{}))
	s.ok(s.ImportData(ctx, &backup))
	if a := must(s.DeviceActivity(ctx, s.id, at))(s); time.Since(a.KeptSince) > time.Hour {
		t.Errorf("after a restore, kept since %v", a.KeptSince)
	}
	if _, err := s.DeviceActivity(ctx, 99, at); err == nil {
		t.Error("an unknown device was active")
	}
}

// What Keymaster knows of a host belongs to its address, and the serial to
// the key: a rollback brings each back with the other.
func TestRollbackBringsBackWhatIsKnownOfTheHost(t *testing.T) {
	s := newStory(t)
	ctx := t.Context()
	read := func(id api.AccountId) (m db.AccountModel) {
		t.Helper()
		s.ok(s.bun.NewSelect().Model(&m).Where("id = ?", int(id)).Scan(ctx))
		return m
	}
	know := func(id api.AccountId, what string) {
		t.Helper()
		_, err := s.bun.NewUpdate().Model((*db.AccountModel)(nil)).Set("connector_cache = ?", what).Where("id = ?", int(id)).Exec(ctx)
		s.ok(err)
	}
	moved, rekeyed, renamed := s.account(ctx, "moved"), s.account(ctx, "rekeyed"), s.account(ctx, "renamed")
	for _, a := range []api.Account{moved, rekeyed, renamed} {
		know(a.Id, `{"hash":""}`)
	}
	was := []db.AccountModel{read(moved.Id), read(rekeyed.Id)}

	must(s.EditAccount(s.phone, moved.Id, api.AccountData{"root", "elsewhere", 22, "", "ssh", nil, nil, nil}))(s)
	if m := read(moved.Id); m.Serial != was[0].Serial {
		t.Errorf("the same key got serial %d", m.Serial)
	}
	must(s.UpdateAccount(s.phone, rekeyed.Id, "root", "rekeyed", 22, "", "ssh", map[string]string{"private_key": testPrivateKeyPEM(t)}))(s)
	if m := read(rekeyed.Id); m.Serial != was[1].Serial+1 {
		t.Errorf("another key has serial %d", m.Serial)
	}
	must(s.EditAccount(s.phone, renamed.Id, api.AccountData{"root", "renamed", 22, "text", "ssh", nil, nil, nil}))(s)
	know(moved.Id, "of elsewhere")
	know(renamed.Id, "newer")

	s.rollback()
	for i, id := range []api.AccountId{moved.Id, rekeyed.Id} {
		if m := read(id); m != was[i] {
			t.Errorf("before %+v\nafter %+v", was[i], m)
		}
	}
	if m := read(renamed.Id); m.ConnectorCache != "newer" || m.Description != "" {
		t.Errorf("renamed is %+v", m)
	}
}

// A device that is active again by then stays so, and one whose name was
// given away stays removed.
func TestRollbackOfRemovedDevices(t *testing.T) {
	s := newStory(t)
	ctx := t.Context()
	tablet, laptop := must(s.AddDevice(ctx, "tablet", key1))(s), must(s.AddDevice(ctx, "laptop", key2))(s)
	s.ok(s.RemoveDevice(s.phone, tablet.Id))
	s.ok(s.RemoveDevice(s.phone, laptop.Id))
	must(s.AddDevice(ctx, "Laptop", key1+" x"))(s) // takes laptop's name and tablet's key
	r := s.rollback()
	for _, d := range must(s.ListDevices(ctx))(s) {
		if (d.Id == tablet.Id || d.Id == laptop.Id) && !d.Removed {
			t.Errorf("%s is back next to its successor", d.Name)
		}
	}
	if len(r.Kept) != 2 {
		t.Errorf("kept %+v", r.Kept)
	}

	s = newStory(t)
	tablet = must(s.AddDevice(ctx, "tablet", key1))(s)
	s.ok(s.RemoveDevice(s.phone, tablet.Id))
	if r := s.rollback(); len(r.Kept) != 0 {
		t.Errorf("kept %+v", r.Kept)
	}
	must(s.FindDevice(ctx, wire(s, key1)))(s)
}

func TestOnlySecretsAreHiddenInTheAuditLog(t *testing.T) {
	s := newStory(t)
	ctx := t.Context()
	must(s.AddPublicKey(ctx, api.NewPublicKey{"ssh-ed25519", strings.Fields(key1)[1], "alice", "d", time.Now().Add(time.Hour), []string{"team"}, true}))(s)
	a := s.account(ctx, "web", "prod")
	must(s.CreateRule(ctx, api.Rule{PublicKeyId: 1, AccountId: a.Id}))(s)
	must(s.SetAccountActive(ctx, a.Id, false))(s)
	s.ok(s.UpdateTag(ctx, "prod", "red", "live"))
	must(s.AddDevice(ctx, "tablet", key1))(s)
	named := 0
	for _, l := range must(s.ListAuditLogs(ctx, 0, 0))(s) {
		for _, c := range l.Changes {
			if c.Field == "publicKeyId" {
				named++
			}
			if c.Secret != (c.Field == "connectorSecret") || c.Secret == (c.Before+c.After != "") {
				t.Errorf("%s shows %+v", l.Action, c)
			}
			if c.Field == "publicKeyId" && c.After != "1" {
				t.Errorf("%s shows %+v", l.Action, c)
			}
		}
	}
	if named != 2 {
		t.Errorf("%d of 2 rules show their key", named)
	}
}

// Someone else brought a deleted tag back: nothing is left to undo, and
// nothing was kept from being undone.
func TestRollbackOfWhatIsBackAlready(t *testing.T) {
	s := newStory(t)
	a := s.account(t.Context(), "web", "prod")
	s.ok(s.SetAccountTags(s.phone, a.Id, nil))
	s.ok(s.SetAccountTags(t.Context(), a.Id, []string{"prod"}))
	if r := s.rollback(); len(r.Kept)+len(r.Undone) != 0 {
		t.Errorf("kept %+v, undone %+v", r.Kept, r.Undone)
	}
}
