// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package transport

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

func TestAuthorizedKeysPathsOverSFTP(t *testing.T) {
	for _, name := range []string{"default", "relative alternate", "absolute alternate"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			serverConn, clientConn := net.Pipe()
			defer func() { _ = serverConn.Close() }()
			defer func() { _ = clientConn.Close() }()
			server, err := sftp.NewServer(serverConn, sftp.WithServerWorkingDirectory(root))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = server.Close() }()
			served := make(chan error, 1)
			go func() { served <- server.Serve() }()
			client, err := sftp.NewClientPipe(clientConn, clientConn)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				_ = client.Close()
				// Closing the pipe ends Serve even if client shutdown fails.
				_ = clientConn.Close()
				if err := <-served; err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) {
					t.Errorf("serve SFTP: %v", err)
				}
			}()

			const primary = ".ssh/authorized_keys"
			d := &Deployer{sftp: &sftpRealAdapter{client: client}, config: DefaultConnectionConfig()}
			selected := primary
			switch name {
			case "relative alternate":
				selected = ".ssh/authorized_keys2"
				d.config.AuthorizedKeysPath = selected
			case "absolute alternate":
				selected = filepath.Join(root, "virtual-home", ".ssh", "authorized_keys")
				// SFTP paths are absolute with a leading slash: /C:/... on Windows.
				d.config.AuthorizedKeysPath = "/" + strings.TrimPrefix(filepath.ToSlash(selected), "/")
			}
			if err := os.MkdirAll(filepath.Join(root, ".ssh"), 0700); err != nil {
				t.Fatal(err)
			}
			if name == "absolute alternate" {
				if err := os.MkdirAll(filepath.Dir(selected), 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				selected = filepath.Join(root, selected)
			}
			defaultPath := filepath.Join(root, primary)
			if err := os.WriteFile(defaultPath, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			for _, content := range []string{"first", "replacement"} {
				if err := d.DeployAuthorizedKeys(content); err != nil {
					t.Fatal(err)
				}
				if got, err := d.GetAuthorizedKeys(); err != nil || string(got) != content {
					t.Fatalf("read %q, error %v", got, err)
				}
				if got, err := os.ReadFile(selected); err != nil || string(got) != content {
					t.Fatalf("selected file has %q, error %v", got, err)
				}
			}
			if selected != defaultPath {
				if got, err := os.ReadFile(defaultPath); err != nil || string(got) != "original" {
					t.Fatalf("default file has %q, error %v", got, err)
				}
				if err := os.Remove(selected); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(defaultPath, selected); err != nil {
					t.Fatal(err)
				}
				dir := filepath.Dir(selected)
				if err := os.Chmod(dir, 0755); err != nil {
					t.Fatal(err)
				}
				// Windows reports another mode than the one set.
				before, err := os.Stat(dir)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := d.GetAuthorizedKeys(); err == nil {
					t.Fatal("read accepted a symlink as the managed file")
				}
				if err := d.DeployAuthorizedKeys("must fail"); err == nil {
					t.Fatal("deployment accepted a symlink")
				}
				info, err := os.Stat(dir)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode() != before.Mode() {
					t.Fatalf("rejected deployment changed directory mode to %o", info.Mode().Perm())
				}
				if target, err := os.ReadFile(defaultPath); err != nil || string(target) != "original" {
					t.Fatalf("symlink target changed: %q, %v", target, err)
				}
			}
		})
	}
}

// failInstallSFTP leaves backup and restore renames intact.
type failInstallSFTP struct {
	sftpClient
	destination string
}

func (f failInstallSFTP) Rename(from, to string) error {
	if to == f.destination && from != to+".keymaster-bak" {
		return errors.New("simulated install failure")
	}
	return f.sftpClient.Rename(from, to)
}

func TestCustomPathRollsBackFailedInstall(t *testing.T) {
	const selected = ".ssh/authorized_keys2"
	fs := newMockSftpClient()
	d := &Deployer{sftp: fs, config: &ConnectionConfig{AuthorizedKeysPath: selected}}
	if err := d.DeployAuthorizedKeys("original"); err != nil {
		t.Fatal(err)
	}
	d.sftp = failInstallSFTP{sftpClient: fs, destination: selected}
	if err := d.DeployAuthorizedKeys("replacement"); err == nil {
		t.Fatal("expected install failure")
	}
	if got, err := d.GetAuthorizedKeys(); err != nil || string(got) != "original" {
		t.Fatalf("restored %q, error %v", got, err)
	}
}

func TestCustomPathRetainsRecoveryFileWhenRestoreFails(t *testing.T) {
	const selected = ".ssh/authorized_keys2"
	const backup = selected + ".keymaster-bak"
	fs := newMockSftpClient()
	d := &Deployer{sftp: fs, config: &ConnectionConfig{AuthorizedKeysPath: selected}}
	if err := d.DeployAuthorizedKeys("original"); err != nil {
		t.Fatal(err)
	}
	// Fail both the staged file's install and the attempt to move the
	// backup back into place. The rename to the backup still succeeds.
	fs.renameErrFor[selected] = errors.New("simulated destination failure")
	if err := d.DeployAuthorizedKeys("replacement"); err == nil || !strings.Contains(err.Error(), "retained backup "+backup) {
		t.Fatalf("deployment error = %v; want the recovery location", err)
	}
	if _, err := d.GetAuthorizedKeys(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed destination read = %v; want not found", err)
	}
	if recovered := fs.files[backup]; len(fs.files) != 1 || recovered == nil || recovered.String() != "original" {
		t.Fatal("expected only the original recovery file to remain")
	}

	// A retry with working renames must stop while a recovery file exists.
	// This avoids replacing an unreconciled backup with another copy.
	delete(fs.renameErrFor, selected)
	fs.actions = nil
	if err := d.DeployAuthorizedKeys("retry"); err == nil || !strings.Contains(err.Error(), "existing recovery backup") {
		t.Fatalf("retry error = %v; want recovery required", err)
	}
	for _, action := range fs.actions {
		if !strings.HasPrefix(action, "stat: ") {
			t.Errorf("retry performed %q before recovery", action)
		}
	}
	if recovered := fs.files[backup]; len(fs.files) != 1 || recovered == nil || recovered.String() != "original" {
		t.Fatal("retry modified the original recovery file")
	}
}

func TestCustomPathDoesNotTreatDeniedInspectionAsMissing(t *testing.T) {
	const selected = ".ssh/authorized_keys2"
	fs := newMockSftpClient()
	d := &Deployer{sftp: fs, config: &ConnectionConfig{AuthorizedKeysPath: selected}}
	if err := d.DeployAuthorizedKeys("original"); err != nil {
		t.Fatal(err)
	}
	fs.statErr[selected] = os.ErrPermission
	fs.actions = nil
	if err := d.DeployAuthorizedKeys("replacement"); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("deployment error = %v; want permission denied", err)
	}
	for _, action := range fs.actions {
		if !strings.HasPrefix(action, "stat: ") {
			t.Errorf("deployment performed %q after a denied inspection", action)
		}
	}
	if file := fs.files[selected]; len(fs.files) != 1 || file == nil || file.String() != "original" {
		t.Fatal("permission error did not preserve the existing file")
	}
}
