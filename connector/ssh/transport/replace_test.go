// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package transport

import (
	"errors"
	"slices"
	"strings"
	"testing"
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
