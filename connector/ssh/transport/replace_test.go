// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package transport

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// replacingSftp can replace a file in one step, or fails to with err.
type replacingSftp struct {
	*mockSftpClient
	err error
}

func (r *replacingSftp) Replace(_, newpath string) error {
	r.record("replace: " + newpath)
	return r.err
}

func TestDeployNeverMovesTheOldFileAwayIfItCanBeReplaced(t *testing.T) {
	for name, refused := range map[string]error{"replaced": nil, "refused": errors.New("permission denied")} {
		t.Run(name, func(t *testing.T) {
			fs := &replacingSftp{newMockSftpClient(), refused}

			err := (&Deployer{sftp: fs}).DeployAuthorizedKeys("keys")

			if !errors.Is(err, refused) {
				t.Errorf("got error %v, want %v", err, refused)
			}
			if !slices.Contains(fs.actions, "replace: .ssh/authorized_keys") {
				t.Errorf("the file was not replaced: %v", fs.actions)
			}
			for _, a := range fs.actions {
				if strings.HasPrefix(a, "rename") {
					t.Errorf("the old file was moved away: %v", fs.actions)
				}
			}
		})
	}
}

// Two deploys to one login must not touch each other's upload, and what a lost
// connection left goes away once it is old.
func TestUploadsHaveNamesOfTheirOwn(t *testing.T) {
	for _, file := range []string{".ssh/authorized_keys", "/etc/keys/deploy"} {
		t.Run(file, func(t *testing.T) {
			fs := &listingSftp{replacingSftp{newMockSftpClient(), nil}, map[string]time.Duration{
				"authorized_keys_keymaster.OLD": 2 * time.Hour, "authorized_keys.keymaster.1766000000": 2 * time.Hour, "deploy.keymaster-new.OLD": 2 * time.Hour,
				"authorized_keys_keymaster.NEW": time.Minute, "deploy.keymaster-new.NEW": time.Minute,
				"authorized_keys.keymaster-bak2": 2 * time.Hour, "authorized_keys2": 2 * time.Hour, "deploy2": 2 * time.Hour,
			}}
			d := &Deployer{sftp: fs}
			gone := []string{".ssh/authorized_keys.keymaster.1766000000", ".ssh/authorized_keys_keymaster.OLD"}
			if file != ".ssh/authorized_keys" {
				fs.perms["/etc/keys"] = 0o755
				d.config = &ConnectionConfig{AuthorizedKeysPath: file}
				gone = []string{"/etc/keys/deploy.keymaster-new.OLD"}
			}
			for range 2 {
				if err := d.DeployAuthorizedKeys("keys"); err != nil {
					t.Fatal(err)
				}
			}
			var created, removed []string
			for _, a := range fs.actions {
				if name, ok := strings.CutPrefix(a, "create: "); ok {
					created = append(created, name)
				}
				if name, ok := strings.CutPrefix(a, "remove: "); ok && !strings.HasSuffix(name, "keymaster-bak") && !slices.Contains(created, name) {
					removed = append(removed, name)
				}
			}
			slices.Sort(removed)
			if len(created) != 2 || created[0] == created[1] {
				t.Errorf("uploads %v", created)
			}
			if removed = slices.Compact(removed); !slices.Equal(removed, gone) {
				t.Errorf("removed %v, want %v", removed, gone)
			}
		})
	}
}

// listingSftp lists files of these ages.
type listingSftp struct {
	replacingSftp
	ages map[string]time.Duration
}

func (l *listingSftp) Replace(oldpath, newpath string) error { return l.Rename(oldpath, newpath) }

func (l *listingSftp) ReadDir(string) ([]os.FileInfo, error) {
	var infos []os.FileInfo
	for name, age := range l.ages {
		infos = append(infos, agedInfo{&mockFileInfo{name: name}, age})
	}
	return infos, nil
}

type agedInfo struct {
	os.FileInfo
	age time.Duration
}

func (i agedInfo) ModTime() time.Time { return time.Now().Add(-i.age) }

// fullSftp is a disk that is full, which shows when a file is closed.
type fullSftp struct{ *mockSftpClient }

func (f fullSftp) Create(path string) (io.ReadWriteCloser, error) {
	file, err := f.mockSftpClient.Create(path)
	return fullFile{file}, err
}

type fullFile struct{ io.ReadWriteCloser }

func (fullFile) Close() error { return errors.New("no space left on device") }

func TestACutOffUploadNeverReplacesTheFile(t *testing.T) {
	for _, file := range []string{"", "/etc/keys/deploy"} {
		fs := newMockSftpClient()
		fs.perms["/etc/keys"] = 0o755
		d := &Deployer{sftp: fs, config: &ConnectionConfig{AuthorizedKeysPath: file}}
		if err := d.DeployAuthorizedKeys("old"); err != nil {
			t.Fatal(err)
		}
		d.sftp = fullSftp{fs}
		if err := d.DeployAuthorizedKeys("new"); err == nil {
			t.Error("a full disk went unnoticed")
		}
		if got, err := d.GetAuthorizedKeys(); err != nil || string(got) != "old" || len(fs.files) != 1 {
			t.Errorf("the file is %q, %v; %d files", got, err, len(fs.files))
		}
	}
}
