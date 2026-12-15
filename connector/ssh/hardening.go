// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file decides how far the system key line in authorized_keys is
// restricted. How far that can go depends on the SSH server: OpenSSH confines
// the key to its built-in SFTP server, other servers need an external one or
// take no options at all.
package ssh

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

// The hardening profiles, strongest first.
const (
	// profileSFTP confines the key to OpenSSH's built-in SFTP server.
	profileSFTP = "sftp"
	// profileSFTPServer confines the key to an external sftp-server binary,
	// for servers that honour command= but have no internal-sftp (Dropbear).
	profileSFTPServer = "sftp-server"
	// profileRestricted forbids forwarding and terminals but runs no forced
	// command, so the key can reach a shell.
	profileRestricted = "restricted"
	// profilePlain writes no options, for servers that reject them (TinySSH,
	// wolfSSH).
	profilePlain = "plain"
)

// hardeningProfiles lists the profiles, strongest first.
var hardeningProfiles = []string{profileSFTP, profileSFTPServer, profileRestricted, profilePlain}

// sshRestrictOptions are the restrictions every profile but plain carries.
const sshRestrictOptions = `no-port-forwarding,no-x11-forwarding,no-agent-forwarding,no-pty`

// sftpServerPaths are where external sftp-server binaries usually live; the
// tester tries them in this order.
var sftpServerPaths = []string{"/usr/libexec/sftp-server", "/usr/lib/openssh/sftp-server", "/usr/lib/sftp-server"}

// hardening is how the system key line of an account is restricted. The zero
// value is [profileSFTP], what Keymaster always wrote before.
type hardening struct {
	Profile string `json:"profile,omitempty"`
	// SFTPServerPath is the binary [profileSFTPServer] forces; empty otherwise.
	SFTPServerPath string `json:"sftp_server_path,omitempty"`
}

// profile returns the profile, the default for the zero value.
func (h hardening) profile() string { return cmp.Or(h.Profile, profileSFTP) }

// options returns the authorized_keys options of the profile, or "".
func (h hardening) options() string {
	switch h.profile() {
	case profileSFTPServer:
		return `command="` + h.SFTPServerPath + `",` + sshRestrictOptions
	case profileRestricted:
		return sshRestrictOptions
	case profilePlain:
		return ""
	default:
		return sshInternalKeyOptions
	}
}

// line renders an authorized_keys line for publicKey with comment.
func (h hardening) line(publicKey, comment string) string {
	if options := h.options(); options != "" {
		return options + " " + publicKey + " " + comment
	}
	return publicKey + " " + comment
}

// describe names the profile as the account form sets it, with the path for
// [profileSFTPServer].
func (h hardening) describe() string {
	if h.profile() == profileSFTPServer {
		return h.profile() + " " + h.SFTPServerPath
	}
	return h.profile()
}

// canExpire tells whether the profile's servers are known to honour the
// expiry-time option, which a temporary key relies on.
func (h hardening) canExpire() bool { return h.profile() == profileSFTP }

// validate rejects a profile Keymaster does not know and an sftp-server path
// that could break out of the quoted command.
func (h hardening) validate() error {
	if !slices.Contains(hardeningProfiles, h.profile()) {
		return i18n.NewError("errors.connector.hardening_unknown", h.Profile, strings.Join(hardeningProfiles, ", "))
	}
	if h.profile() != profileSFTPServer {
		if h.SFTPServerPath != "" {
			return i18n.NewError("errors.connector.hardening_path_unused", h.profile())
		}
		return nil
	}
	path := h.SFTPServerPath
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, `"\`) || strings.ContainsFunc(path, unicode.IsControl) {
		return i18n.NewError("errors.connector.hardening_path", path)
	}
	return nil
}

// hardeningFor returns the strongest profile known to work on the server that
// sent serverVersion, and false if the server is not known. It is advice for
// the user and the order the tester tries profiles in; it never changes an
// account.
func hardeningFor(serverVersion string) (hardening, bool) {
	software := serverSoftware(serverVersion)
	if software == "" {
		return hardening{}, false
	}
	switch name, _ := splitSoftware(software); {
	case isOpenSSH(software):
		return hardening{}, true
	case name == "Dropbear":
		return hardening{profileSFTPServer, sftpServerPaths[2]}, true
	case name == "TinySSH", name == "wolfSSH":
		// Best effort, at the user's own risk: these servers do not tell
		// enough to be sure, so only the host test can confirm the line.
		return hardening{Profile: profilePlain}, true
	}
	// Unknown servers: nothing to suggest; the host test decides.
	return hardening{}, false
}

// serverSoftware returns the software part of an identification string,
// "OpenSSH_10.0p2" for "SSH-2.0-OpenSSH_10.0p2 Debian-5", or "".
func serverSoftware(serverVersion string) string {
	version := cleanServerVersion(serverVersion)
	if version == "" {
		return ""
	}
	_, rest, _ := strings.Cut(strings.TrimPrefix(version, "SSH-"), "-")
	software, _, _ := strings.Cut(rest, " ")
	return software
}

// probeKeyComment marks the temporary keys of a host test.
const probeKeyComment = "keymaster-probe"

// keymasterComments are the comments of the lines Keymaster writes for its own
// keys. Such a line is Keymaster's whatever options it carries.
var keymasterComments = []string{sshInternalKeyComment, sshRetiringKeyComment, "keymaster-bootstrap", "keymaster-transfer", probeKeyComment}

// keymasterOptions are the options Keymaster's own lines may carry, in any
// hardening; command= and expiry-time= with any value.
var keymasterOptions = []string{"command=", "expiry-time=", "no-port-forwarding", "no-x11-forwarding", "no-agent-forwarding", "no-pty"}

// isOwnLine tells whether an authorized_keys line is one of Keymaster's own,
// whatever hardening it was written with: its whole comment is one Keymaster
// writes and it carries no option Keymaster does not write. A user's key
// commented "admin key - do not remove" is not Keymaster's.
func isOwnLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return false
	}
	_, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(trimmed))
	if err != nil || !slices.Contains(keymasterComments, comment) {
		return false
	}
	for _, option := range options {
		if !slices.ContainsFunc(keymasterOptions, func(own string) bool {
			return option == own || strings.HasSuffix(own, "=") && strings.HasPrefix(option, own)
		}) {
			return false
		}
	}
	return true
}
