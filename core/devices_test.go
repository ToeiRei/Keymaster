// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/uptrace/bun"
	"golang.org/x/crypto/ssh"
)

func wire(s *story, line string) []byte {
	s.Helper()
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	s.ok(err)
	return key.Marshal()
}

func TestOnlyAPairedDeviceIsFound(t *testing.T) {
	s := newStory(t)
	ctx := t.Context()
	tablet := must(s.AddDevice(ctx, "  tablet ", key1))(s)
	if tablet.Name != "tablet" || !strings.HasPrefix(tablet.Fingerprint, "SHA256:") {
		t.Errorf("added %+v", tablet)
	}
	if d := must(s.FindDevice(ctx, wire(s, key1)))(s); d.Id != tablet.Id {
		t.Errorf("found %+v", d)
	}
	refused := func(why error, key []byte) {
		t.Helper()
		if d, err := s.FindDevice(ctx, key); !errors.Is(err, why) || d.Id != 0 {
			t.Errorf("found %+v, %v; want %v", d, err, why)
		}
	}
	refused(api.ErrDeviceUnknown, wire(s, key2))
	refused(api.ErrDeviceUnknown, []byte("no key"))
	s.ok(s.LockDevice(ctx, tablet.Id))
	refused(api.ErrDeviceLocked, wire(s, key1))
	s.ok(s.UnlockDevice(ctx, tablet.Id))
	must(s.FindDevice(ctx, wire(s, key1)))(s)
	s.ok(s.RemoveDevice(ctx, tablet.Id))
	refused(api.ErrDeviceUnknown, wire(s, key1))
}

func TestADeviceIsSeenWhereItIs(t *testing.T) {
	s := newStory(t)
	must(s.AddDevice(t.Context(), "tablet", key1))(s)
	s.ok(s.DeviceSeen(t.Context(), s.id, "100.64.0.7"))
	for _, d := range must(s.ListDevices(t.Context()))(s) {
		if seen := d.LastAddress == "100.64.0.7" && time.Since(d.LastSeen) < time.Minute; seen != (d.Id == s.id) {
			t.Errorf("%s was seen at %q, %s", d.Name, d.LastAddress, d.LastSeen)
		}
	}
}

// onQuery calls do before the nth statement that contains text.
type onQuery struct {
	text string
	n    int
	do   func()
}

func (o *onQuery) BeforeQuery(ctx context.Context, e *bun.QueryEvent) context.Context {
	if strings.Contains(e.Query, o.text) {
		if o.n--; o.n == 0 {
			o.do()
		}
	}
	return ctx
}
func (o *onQuery) AfterQuery(context.Context, *bun.QueryEvent) {}

// Locking a device wins over the right password, even one being checked.
func TestADeviceLockedDuringItsLoginStaysLocked(t *testing.T) {
	s := newStory(t)
	s.ok(s.SetServerPassword(t.Context(), "correct horse"))
	plain := s.bun
	// the first transaction counts the attempt, the second one lets it in
	s.bun = s.bun.(*bun.DB).WithQueryHook(&onQuery{"BEGIN", 2, func() {
		s.bun = plain
		s.ok(s.LockDevice(t.Context(), s.id))
	}})
	if err := s.CheckServerPassword(s.phone, s.id, "correct horse"); !errors.Is(err, api.ErrDeviceLocked) {
		t.Errorf("a device locked meanwhile: %v", err)
	}
	if n := failures(s); n < lockedByHand {
		t.Errorf("%d failures", n)
	}
}

func failures(s *story) int {
	s.Helper()
	m := db.DeviceModel{ID: int(s.id)}
	s.ok(s.bun.NewSelect().Model(&m).WherePK().Scan(context.Background()))
	return m.FailedUnlocks
}

func TestADamagedPasswordHashLetsNobodyIn(t *testing.T) {
	s := newStory(t)
	good := hashPassword("correct horse")
	parts := strings.Split(good, "$")
	for _, damaged := range []string{"x", strings.Replace(good, "argon2id", "argon2i", 1), strings.Replace(good, "v=19", "v=1", 1),
		strings.Replace(good, "t=3", "t=0", 1), strings.Replace(good, "p=1", "p=0", 1), strings.Replace(good, "m=", "k=", 1),
		strings.Join(append(slices.Clone(parts[:5]), ""), "$"), strings.Join(append(slices.Clone(parts[:4]), "%", parts[5]), "$")} {
		s.ok(putSetting(t.Context(), s.bun, passwordSetting, damaged))
		for _, password := range []string{"correct horse", ""} {
			if err := s.VerifyAdminPassword(t.Context(), password); err == nil || errors.Is(err, api.ErrPasswordWrong) {
				t.Errorf("%q with %q: %v", damaged, password, err)
			}
		}
	}
}

func TestAWrongPasswordIsOnRecordThoughTheCallerLeft(t *testing.T) {
	s := newStory(t)
	s.ok(s.SetServerPassword(t.Context(), "correct horse"))
	ctx, cancel := context.WithCancel(t.Context())
	hook := &onQuery{"server.login_failed", 1, cancel}
	s.bun = s.bun.(*bun.DB).WithQueryHook(hook)
	if err := s.VerifyAdminPassword(ctx, "wrong horse"); !errors.Is(err, api.ErrPasswordWrong) {
		t.Errorf("returned %v", err)
	}
	if hook.n != 0 || must(s.ListAuditLogs(t.Context(), 0, 1))(s)[0].Action != "server.login_failed" {
		t.Error("the attempt is not in the audit log")
	}
}

func TestATrustedNetworkIsOnRecord(t *testing.T) {
	s := newStory(t)
	ctx := api.WithActor(t.Context(), api.Actor{User: "phone", Device: s.id, Trusted: true})
	must(s.CreatePublicKey(ctx, key1, "a", "", time.Time{}))(s)
	details := must(s.ListAuditLogs(t.Context(), 0, 1))(s)[0].Details
	if !slices.Contains(details, api.AuditLogDetail{Key: "secondFactor", Value: "trusted network"}) {
		t.Errorf("details %+v", details)
	}
}
