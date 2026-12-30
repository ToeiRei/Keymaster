// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/server"
	"google.golang.org/protobuf/encoding/protojson"
)

func loggedIn(t *testing.T, open func(string) *browser) *browser {
	t.Helper()
	b := open("127.0.0.1:1")
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	return b
}

func (b *browser) start(kind pb.JobKind) (*pb.Job, error) {
	j, err := b.calls().StartJob(b.t.Context(), &pb.StartJobRequest{Kind: kind})
	return j, sent(err)
}

func (b *browser) job() *pb.Job {
	b.t.Helper()
	r, err := b.calls().GetJob(b.t.Context(), &pb.GetJobRequest{})
	if err != nil {
		b.t.Fatal(err)
	}
	return r.GetJob()
}

// post sends a plain request and returns what came back, or the error in it.
func (b *browser) post(path, body string) (string, error) {
	b.t.Helper()
	res := b.request(httptest.NewRequest(http.MethodPost, "http://admin.test"+path, strings.NewReader(body)))
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode == http.StatusOK {
		return string(raw), nil
	}
	var failed pb.Error
	if err := protojson.Unmarshal(raw, &failed); err != nil {
		b.t.Fatalf("%d %s", res.StatusCode, raw)
	}
	return "", rpc.ToError(&failed)
}

const rotate, maintain = pb.JobKind_JOB_KIND_ROTATE_KEYS, pb.JobKind_JOB_KIND_MAINTAIN

func TestWhatIsSensitiveNeedsThePasswordAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, open := serveAdminWith(t, server.Backups{
			Write: func(_ context.Context, _ api.Service, w io.Writer, _ api.ExportOptions) error {
				_, err := io.WriteString(w, "secrets")
				return err
			},
			Read:    func(context.Context, api.Service, io.Reader) error { return nil },
			Inspect: func(io.Reader) (api.BackupInfo, error) { return api.BackupInfo{}, nil },
		})
		f.core.Overwrites.ListAccounts = func(context.Context) ([]api.Account, error) { return nil, nil }
		f.core.Overwrites.SetServerPassword = func(context.Context, string) error { return nil }
		b := loggedIn(t, open)
		calls := map[string]func() error{
			"rotate":  func() error { _, err := b.start(rotate); return err },
			"backup":  func() error { _, err := b.post("/backup", ""); return err },
			"check":   func() error { _, err := b.post("/restore/check", "x"); return err },
			"restore": func() error { _, err := b.post("/restore", "x"); return err },
			"password": func() error {
				_, err := b.calls().SetServerPassword(t.Context(), &pb.SetServerPasswordRequest{})
				return sent(err)
			},
		}
		all := func(when string, want error) {
			t.Helper()
			for name, call := range calls {
				if err := call(); !errors.Is(err, want) {
					t.Errorf("%s, %s: %v, want %v", when, name, err, want)
				}
				synctest.Wait()
				if want == nil {
					// a new password locks again
					b.unlock(strong)
				}
			}
		}
		all("after the login", api.ErrPasswordNeeded)
		if _, err := b.calls().Unlock(t.Context(), &pb.UnlockRequest{Password: "wrong"}); !errors.Is(sent(err), api.ErrPasswordWrong) {
			t.Errorf("wrong password: %v", err)
		}
		all("after a wrong password", api.ErrPasswordNeeded)
		b.unlock(strong)
		all("with the password", nil)
		if f.gate.backups != 1 {
			t.Errorf("%d backups on record", f.gate.backups)
		}
		time.Sleep(14 * time.Minute)
		if err := calls["backup"](); err != nil {
			t.Error(err)
		}
		time.Sleep(14 * time.Minute)
		if err := calls["backup"](); err != nil {
			t.Errorf("each use renews it: %v", err)
		}
		time.Sleep(15 * time.Minute)
		all("later", api.ErrPasswordNeeded)

		f.gate.mu.Lock()
		f.gate.password = "123456"
		f.gate.mu.Unlock()
		b.unlock("123456") // a PIN will do for who is logged in
		b.cookie = nil
		all("without a login", api.ErrAdminLogin)
	})
}

func TestBackupsAreForTheAdminUIOnly(t *testing.T) {
	_, open := serveAdminWith(t, server.Backups{Write: func(context.Context, api.Service, io.Writer, api.ExportOptions) error { return nil }})
	b := loggedIn(t, open)
	b.unlock(strong)
	b.header = http.Header{"Sec-Fetch-Site": {"cross-site"}}
	if res := b.request(httptest.NewRequest(http.MethodPost, "http://admin.test/backup", nil)); res.StatusCode != http.StatusForbidden {
		t.Errorf("another page got %d", res.StatusCode)
	}
	b.header = nil
	if res := b.get("/backup"); res.StatusCode == http.StatusOK && res.Header.Get("Content-Type") == "application/zstd" {
		t.Error("a link gets a backup")
	}
}

func TestAJobGoesOnWithoutTheBrowser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, open := serveAdmin(t)
		f.core.Overwrites.ListAccounts = func(context.Context) ([]api.Account, error) {
			return []api.Account{{Id: 1, Username: "root", Host: "web", Port: 22, IsActive: true}, {Id: 2, Username: "root", Host: "off", Port: 22}, {Id: 3, Username: "root", Host: "db", Port: 22, IsActive: true}}, nil
		}
		var asked []api.AccountId
		f.core.Overwrites.RotateAccountKeys = func(ctx context.Context, who api.UserRequester, progress chan<- api.ProgressAccounts, _ string, ids ...api.AccountId) error {
			asked = ids
			if a, _ := api.ActorOf(ctx); a.User != "admin" {
				t.Errorf("it runs as %+v", a)
			}
			if n := who.RequestChoice(i18n.RawText("trust it?"), nil); n != -1 {
				t.Errorf("somebody answered %d", n)
			}
			progress <- api.ProgressAccounts{Accounts: map[api.AccountId]*api.ProgressAccountWithError{
				1: {ProgressAccount: api.ProgressAccount{Progress: 0.5}}, 3: {ProgressAccount: api.ProgressAccount{Progress: 1}, Err: errors.New("down")}}}
			select {
			case <-time.After(time.Hour):
			case <-ctx.Done():
				return nil
			}
			progress <- api.ProgressAccounts{Accounts: map[api.AccountId]*api.ProgressAccountWithError{
				1: {ProgressAccount: api.ProgressAccount{Progress: 1}}, 3: {ProgressAccount: api.ProgressAccount{Progress: 1}, Err: errors.New("down")}}}
			return nil
		}
		b := loggedIn(t, open)
		if b.job() != nil {
			t.Error("a job before the first")
		}
		b.unlock(strong)
		if _, err := b.start(rotate); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if j := b.job(); j.GetTotal() != 2 || j.GetDone() != 1 || j.GetEnded() != nil || len(j.GetFailures()) != 1 || j.GetFailures()[0].GetAccount() != "root@db" {
			t.Errorf("while it runs: %v", j)
		}
		if _, err := b.start(maintain); !errors.Is(err, api.ErrBusy) {
			t.Errorf("another one: %v", err)
		}
		if _, err := b.calls().Logout(t.Context(), &pb.AdminLogoutRequest{}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		b = loggedIn(t, open)
		if j := b.job(); j.GetDone() != 2 || j.GetEnded() == nil || j.GetError() != nil || !slices.Equal(asked, []api.AccountId{1, 3}) {
			t.Errorf("afterwards: %v, asked for %v", j, asked)
		}

		b.unlock(strong)
		j, err := b.start(rotate)
		if err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if _, err := b.calls().CancelJob(t.Context(), &pb.CancelJobRequest{Id: j.GetId()}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if j := b.job(); j.GetEnded() == nil || !errors.Is(rpc.ToError(j.GetError()), context.Canceled) {
			t.Errorf("cancelled: %v", j)
		}

		// the server waits for a job before the database is closed
		if _, err := b.start(rotate); err != nil {
			t.Fatal(err)
		}
		f.api.Close()
		if _, err := b.start(maintain); err == nil {
			t.Error("a job on a closed server")
		}
	})
}

func TestARestoreSavesFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var steps []string
		var failing error
		var audit bool // the uploaded file has the audit log
		_, open := serveAdminWith(t, server.Backups{
			Write: func(context.Context, api.Service, io.Writer, api.ExportOptions) error { return nil },
			Read: func(_ context.Context, _ api.Service, r io.Reader) error {
				raw, _ := io.ReadAll(r)
				steps = append(steps, "read "+string(raw))
				return nil
			},
			Inspect: func(r io.Reader) (api.BackupInfo, error) {
				if raw, _ := io.ReadAll(r); string(raw) != "good" {
					return api.BackupInfo{}, errors.New("not a backup")
				}
				return api.BackupInfo{Accounts: 3, Audit: audit}, nil
			},
			Save: func(_ context.Context, _ api.Service, audit bool) (string, error) {
				steps = append(steps, fmt.Sprintf("save, audit %v", audit))
				return "before.zst", failing
			},
		})
		b := loggedIn(t, open)
		b.unlock(strong)
		if info, err := b.post("/restore/check", "good"); err != nil || !strings.Contains(info, `"accounts":3`) || !strings.Contains(info, `"saves":true`) {
			t.Errorf("check: %s, %v", info, err)
		}
		if _, err := b.post("/restore", "bad"); err == nil || len(steps) != 0 {
			t.Errorf("a bad file: %v, %v", err, steps)
		}
		if _, err := b.post("/restore", "good"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if j := b.job(); !slices.Equal(steps, []string{"save, audit false", "read good"}) || j.GetSaved() != "before.zst" || j.GetEnded() == nil || j.GetError() != nil {
			t.Errorf("did %v: %v", steps, j)
		}
		audit, failing, steps = true, errors.New("disk full"), nil
		if _, err := b.post("/restore", "good"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if j := b.job(); !slices.Equal(steps, []string{"save, audit true"}) || j.GetError() == nil {
			t.Errorf("without a backup it did %v: %v", steps, j)
		}
	})
}
