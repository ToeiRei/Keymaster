// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ssh

import (
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"golang.org/x/crypto/ssh"
)

// lookedAt is a target with files; "denied" is one that cannot be read.
type lookedAt struct {
	deployerClient
	version string
	files   map[string]string
	reads   int
	gone    error
}

const denied = "\x00denied"

func (l *lookedAt) ServerVersion() string { return l.version }

func (l *lookedAt) Alive() error { return l.gone }

func (l *lookedAt) RealPath(name string) (string, error) {
	if name == "." {
		return "/home/deploy", nil
	}
	return path.Clean(name), nil
}

func (l *lookedAt) ReadFile(name string, _ int) ([]byte, error) {
	l.reads++
	content, ok := l.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	if content == denied {
		return nil, fs.ErrPermission
	}
	return []byte(content), nil
}

func (l *lookedAt) ReadDir(name string) ([]string, error) {
	if l.files[name] == denied {
		return nil, fs.ErrPermission
	}
	var names []string
	for file := range l.files {
		if path.Dir(file) == name {
			names = append(names, path.Base(file))
		}
	}
	if names == nil {
		return nil, fs.ErrNotExist
	}
	return names, nil
}

// What the distributions ship, without comments; see internal/e2e for the
// servers themselves.
const (
	debianConfig = "Include /etc/ssh/sshd_config.d/*.conf\nKbdInteractiveAuthentication no\nUsePAM yes\nSubsystem\tsftp\t/usr/lib/openssh/sftp-server\n"
	redHatConfig = "Include /etc/ssh/sshd_config.d/*.conf\nAuthorizedKeysFile\t.ssh/authorized_keys\nSubsystem\tsftp\t/usr/libexec/openssh/sftp-server\n"
	suseConfig   = "Include /etc/ssh/sshd_config.d/*.conf\nInclude /usr/etc/ssh/sshd_config.d/*.conf\nAuthorizedKeysFile\t.ssh/authorized_keys\n"
	macOSConfig  = "Include /etc/ssh/sshd_config.d/*\nAuthorizedKeysFile\t.ssh/authorized_keys\nSubsystem\tsftp\t/usr/libexec/sftp-server\n"
	bsdConfig    = "AuthorizedKeysFile\t.ssh/authorized_keys\nSubsystem\tsftp\t/usr/libexec/sftp-server\n"
	archUserDB   = "AuthorizedKeysCommand /usr/bin/userdbctl ssh-authorized-keys %u\nAuthorizedKeysCommandUser root\n"
)

func TestKeySources(t *testing.T) {
	const (
		system  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAABAgMEBQYHCAkKCwwNDg8QERITFBUWFxgZGhscHR4f"
		guest   = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIB8eHRwbGhkYFxYVFBMSERAPDg0MCwoJCAcGBQQDAgEA guest"
		file    = "# mine\n" + system + " me\n"
		config  = "/etc/ssh/sshd_config"
		main    = "/home/deploy/.ssh/authorized_keys"
		second  = "/home/deploy/.ssh/authorized_keys2"
		open    = "SSH-2.0-OpenSSH_10.0"
		drop    = "SSH-2.0-dropbear_2025.89"
		showOne = ".ssh/authorized_keys2"
	)
	for name, tc := range map[string]struct {
		version, user, managed string
		login                  bool
		files                  map[string]string
		want                   keySources
	}{
		"Debian": {version: open, files: map[string]string{config: debianConfig, main: file}},
		"Debian, a second file": {version: open, files: map[string]string{config: debianConfig, main: file, second: file},
			want: keySources{Others: []string{showOne}}},
		"a second file without keys":      {version: open, files: map[string]string{config: debianConfig, second: "# " + file[2:7] + "\n"}},
		"Red Hat, as root, a second file": {version: open, files: map[string]string{config: redHatConfig, second: file}},
		"Red Hat, as a user":              {version: open, files: map[string]string{config: denied}, want: keySources{Unclear: true}},
		"Red Hat, as a user, a second file": {version: open, files: map[string]string{config: denied, second: file},
			want: keySources{Unclear: true, Possible: []string{showOne}}},
		"openSUSE":            {version: open, files: map[string]string{"/usr/etc/ssh/sshd_config": suseConfig, second: file}},
		"openSUSE, as a user": {version: open, files: map[string]string{"/usr/etc/ssh/sshd_config": denied}, want: keySources{Unclear: true}},
		"Arch": {version: open, files: map[string]string{config: redHatConfig, "/etc/ssh/sshd_config.d/20-systemd-userdb.conf": archUserDB},
			want: keySources{Program: "/usr/bin/userdbctl"}},
		"macOS":   {version: open, files: map[string]string{config: macOSConfig, "/etc/ssh/sshd_config.d/100-macos.conf": "UsePAM yes\nAcceptEnv LANG LC_*\n", second: file}},
		"FreeBSD": {version: open + " FreeBSD-20250801", files: map[string]string{config: bsdConfig, second: file}},
		"Windows": {version: "SSH-2.0-OpenSSH_for_Windows_9.5", want: keySources{Unclear: true}},
		"an included file": {version: open, files: map[string]string{config: debianConfig, main: file, "/etc/ssh/sshd_config.d/keys.conf": "AuthorizedKeysFile %h/.ssh/authorized_keys /etc/keys/%u", "/etc/keys/deploy": file},
			want: keySources{Others: []string{"/etc/keys/deploy"}}},
		"an included file, all but some": {version: open, files: map[string]string{config: "Include sshd_config.d/[!0]*.conf", "/etc/ssh/sshd_config.d/0.conf": "AuthorizedKeysFile /etc/no", "/etc/ssh/sshd_config.d/a.conf": "AuthorizedKeysFile .ssh/authorized_keys /etc/keys", "/etc/keys": file},
			want: keySources{Others: []string{"/etc/keys"}}},
		"a pattern only glob knows":        {version: open, files: map[string]string{config: "Include sshd_config.d/[[:alpha:]]*.conf", second: file}, want: keySources{Unclear: true, Possible: []string{showOne}}},
		"an included file nobody may read": {version: open, files: map[string]string{config: debianConfig, "/etc/ssh/sshd_config.d/keys.conf": denied}, want: keySources{Unclear: true}},
		"a folder nobody may list":         {version: open, files: map[string]string{config: debianConfig, "/etc/ssh/sshd_config.d": denied}, want: keySources{Unclear: true}},
		"a file nobody may read":           {version: open, files: map[string]string{config: debianConfig, second: denied}, want: keySources{Unclear: true}},
		"a block for this user": {version: open, files: map[string]string{config: redHatConfig + "Match User dep*,!root\n AuthorizedKeysFile .ssh/authorized_keys /etc/keys", "/etc/keys": file},
			want: keySources{Others: []string{"/etc/keys"}}},
		"a block for another user": {version: open, files: map[string]string{config: redHatConfig + "Match User *,!deploy\n AuthorizedKeysFile /etc/keys", "/etc/keys": file}},
		"a block for a group": {version: open, files: map[string]string{config: redHatConfig + "Match Group ops\n AuthorizedKeysFile /etc/keys", "/etc/keys": file},
			want: keySources{Unclear: true, Possible: []string{"/etc/keys"}}},
		"a block that ends with its file": {version: open, files: map[string]string{config: "Include /etc/ssh/a\nAuthorizedKeysFile .ssh/authorized_keys /etc/keys", "/etc/ssh/a": "Match User root", "/etc/keys": file},
			want: keySources{Others: []string{"/etc/keys"}}},
		"a uid":      {version: open, files: map[string]string{config: "AuthorizedKeysFile .ssh/authorized_keys /etc/keys/%U"}, want: keySources{Unclear: true}},
		"a program":  {version: open, files: map[string]string{config: redHatConfig + "AuthorizedKeysCommand \"/opt/a b\" %u"}, want: keySources{Program: "/opt/a b"}},
		"no program": {version: open, files: map[string]string{config: redHatConfig + "AuthorizedKeysCommand none"}},
		"a file the server ignores, before the first deploy": {version: open, files: map[string]string{config: "AuthorizedKeysFile /etc/keys/%u"}, want: keySources{NotRead: true}},
		"a file the server ignores, the key is elsewhere": {version: open, login: true, files: map[string]string{config: "AuthorizedKeysFile /etc/keys/%u", main: file, "/etc/keys/deploy": file},
			want: keySources{NotRead: true, Others: []string{"/etc/keys/deploy"}}},
		"the login proves the configuration wrong": {version: open, login: true, managed: "/etc/keys/deploy", files: map[string]string{config: debianConfig, "/etc/keys/deploy": file, second: guest},
			want: keySources{Unclear: true, Possible: []string{showOne}}},
		"a server with another file": {version: open, login: true, managed: "/etc/keys/deploy", files: map[string]string{config: "AuthorizedKeysFile=/etc/keys/%u", "/etc/keys/deploy": file, second: file}},
		"Dropbear":                   {version: drop, files: map[string]string{config: denied, main: file, second: file, "/etc/dropbear/authorized_keys": file}},
		"Dropbear, root":             {version: drop, user: "root", files: map[string]string{"/etc/dropbear/authorized_keys": file}},
		"OpenWrt": {version: "SSH-2.0-dropbear", user: "root", files: map[string]string{"/etc/openwrt_release": "", "/etc/dropbear/authorized_keys": file},
			want: keySources{NotRead: true, Others: []string{"/etc/dropbear/authorized_keys"}}},
		"OpenWrt, set up":  {version: "SSH-2.0-dropbear", user: "root", login: true, managed: "/etc/dropbear/authorized_keys", files: map[string]string{"/etc/openwrt_release": "", "/etc/dropbear/authorized_keys": file, main: file}},
		"TinySSH":          {version: "SSH-2.0-tinyssh 7FIofxRy", files: map[string]string{config: debianConfig, second: file}},
		"another software": {version: "SSH-2.0-wolfSSHv1.4.12", want: keySources{Unclear: true}},
	} {
		user, key := tc.user, ""
		if user == "" {
			user = "deploy"
		}
		if tc.login {
			key = system
		}
		got := keySourcesOf(&lookedAt{version: tc.version, files: tc.files}, user, tc.managed, key).sanitized()
		if !slices.Equal(got.Others, tc.want.Others) || !slices.Equal(got.Possible, tc.want.Possible) ||
			got.NotRead != tc.want.NotRead || got.Program != tc.want.Program || got.Unclear != tc.want.Unclear {
			t.Errorf("%s: %+v, want %+v", name, *got, tc.want)
		}
	}
}

func TestGoPattern(t *testing.T) {
	for pattern, want := range map[string]string{
		"*.conf": "*.conf", "[!0]*": "[^0]*", "[^0]*": "[^0]*", "[a[!]": "[a[!]", `\[!x`: `\[!x`, "x[ab][!c]!": "x[ab][^c]!", "[!": "[^", `\`: `\`,
	} {
		if got, ok := goPattern(pattern); !ok || got != want {
			t.Errorf("%s: %s, want %s", pattern, got, want)
		}
	}
}

func TestSSHDArgs(t *testing.T) {
	for line, want := range map[string][]string{
		`a b`:              {"a", "b"},
		`  "a b"c 'd "e'`:  {"a bc", `d "e`},
		`a\ b "\"" \d # c`: {"a b", `"`, `\d`},
		`a#b #c`:           {"a#b"},
		`""`:               {""},
		``:                 nil,
	} {
		if got := sshdArgs(line); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}

func TestKeySourcesAreFindings(t *testing.T) {
	last := &lastSeen{ServerVersion: "SSH-2.0-OpenSSH_10.0", AuthKeyType: "ed25519"}
	last.taking(&keySources{Others: []string{"/a", "/b\x1b[2J"}, Possible: []string{strings.Repeat("ü", 500)}, NotRead: true, Program: "/p", Unclear: true})
	found := (&cache{LastSeen: last}).Findings(nil)
	if len(found) != 3 || found[0].Code != connector.FindingKeysNotRead || found[1] != (connector.Finding{connector.FindingOtherKeys, "/a, /b?[2J"}) ||
		found[2].Code != connector.FindingPossibleKeys || len(found[2].Detail) > maxShownPath+3 {
		t.Errorf("findings %q", found)
	}
	if infos := (&cache{LastSeen: last}).HostInfo(nil); len(infos) != 1+1+1+5 {
		t.Errorf("%d facts: %v", len(infos), infos)
	}
	quiet := (&lastSeen{}).taking(&keySources{Program: "/p", Unclear: true})
	if found := quiet.KeySources.findings(); found != nil {
		t.Errorf("a note became a finding: %v", found)
	}
	if kept := (&lastSeen{ServerVersion: last.ServerVersion}).remembering(last); kept.KeySources == nil {
		t.Error("forgotten by an operation that did not look")
	}
	broken := keySourcesOf(&lookedAt{version: "SSH-2.0-OpenSSH_10.0", gone: fs.ErrClosed}, "deploy", "", "")
	kept := (&lastSeen{ServerVersion: last.ServerVersion}).taking(broken).remembering(last)
	if len(kept.KeySources.Others) != 2 || !kept.KeySources.Unclear {
		t.Errorf("after a broken connection: %+v", kept.KeySources)
	}
	first := (&lastSeen{ServerVersion: last.ServerVersion}).taking(broken).remembering(&lastSeen{ServerVersion: last.ServerVersion})
	if first.KeySources == nil || !first.KeySources.Unclear {
		t.Error("a broken connection leaves no note")
	}
}

// Whatever a host sends, reading it ends and stays within the limits.
func FuzzSSHDConfig(f *testing.F) {
	for _, config := range []string{debianConfig, redHatConfig, suseConfig, macOSConfig, bsdConfig, archUserDB,
		"Include sshd_config\nInclude /etc/ssh/*", "Match User \"a b\",!c Group x\nAuthorizedKeysFile %h/%u/%%/%U \\", "match\ninclude\n=\nMatch user\nMatch all"} {
		f.Add(config, "Include /etc/ssh/*\nMatch Host x\nAuthorizedKeysFile a b")
	}
	f.Fuzz(func(t *testing.T, config, included string) {
		host := &lookedAt{version: "SSH-2.0-OpenSSH_10.0", files: map[string]string{"/etc/ssh/sshd_config": config, "/etc/ssh/extra": included, "/etc/ssh/sshd_config.d/a.conf": included}}
		keySourcesOf(host, "deploy", "", "")
		if host.reads > maxConfigFiles+maxKeyFiles+2 {
			t.Errorf("read %d files", host.reads)
		}
	})
}

// goneAfterLooking is a host with a file that never answers.
type goneAfterLooking struct {
	*fakeSSHDeployer
	*lookedAt
}

func (goneAfterLooking) ServerVersion() string { return "SSH-2.0-OpenSSH_10.0" }

func TestOnboardingSurvivesAStuckLookup(t *testing.T) {
	h := &fakeHost{}
	stubHostKeyProbe(t, testHostKey(t), nil)
	h.install(t)
	fake, logins := newAuthDeployer, 0
	stuck := goneAfterLooking{h.takeover, &lookedAt{gone: fs.ErrClosed}}
	second := &fakeSSHDeployer{}
	newAuthDeployer = func(addr, user string, auth []ssh.AuthMethod, config *transport.ConnectionConfig) (deployerClient, error) {
		switch logins++; logins {
		case 1:
			_, _ = fake(addr, user, auth, config)
			return stuck, nil
		default:
			return second, nil
		}
	}
	session, err := (&Connector{}).BeginOnboarding(t.Context(), connector.ConnectionData{User: "root", Host: "host.example", Port: 22}, nil,
		&connector.BootstrapCredentials{Password: []byte("hunter2")}, trustFirstContact{}, make(chan connector.Progress, 16))
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if s := session.(*onboardingSession); s.client != deployerClient(second) || !h.takeover.closed || !s.sources.Unclear {
		t.Errorf("%d logins, sources %+v", logins, s.sources)
	}
}
