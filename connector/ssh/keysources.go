// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file finds out where else a server takes keys from. All of it is advice:
// a host that was taken over can say what it likes.
package ssh

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

// defaultKeyFiles are what OpenSSH reads unless told otherwise.
var defaultKeyFiles = []string{".ssh/authorized_keys", ".ssh/authorized_keys2"}

// keySources is where a login may get in from besides the managed file.
type keySources struct {
	// Others are further files with keys the server reads.
	Others []string `json:"others,omitempty"`
	// Possible are files with keys it may read.
	Possible []string `json:"possible,omitempty"`
	// NotRead tells that the server does not read the managed file.
	NotRead bool `json:"not_read,omitempty"`
	// Program supplies keys, too.
	Program string `json:"program,omitempty"`
	// Unclear tells that Keymaster could not find out for sure.
	Unclear bool `json:"unclear,omitempty"`
	// broken tells that the connection broke while looking.
	broken bool
}

// keySourcesOf looks for them on the target behind client, nil if that cannot
// look around. managed is the file Keymaster writes, empty for the default.
// systemKey logged in unless it is empty.
func keySourcesOf(client deployerClient, user, managed, systemKey string) *keySources {
	files, ok := client.(hostFiles)
	if !ok {
		return nil
	}
	found := lookForKeys(files, client.ServerVersion(), user, managed, systemKey)
	if found != nil && files.Alive() != nil {
		return &keySources{Unclear: true, broken: true}
	}
	return found
}

func lookForKeys(files hostFiles, serverVersion, user, managed, systemKey string) *keySources {
	home, err := files.RealPath(".")
	if errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	found := &keySources{Unclear: err != nil || !path.IsAbs(home)}
	if found.Unclear {
		return found
	}
	if managed == "" {
		managed = defaultAuthorizedKeysPath
	}

	var read, possible []string
	switch name, _ := splitSoftware(serverSoftware(serverVersion)); {
	case isOpenSSH(serverSoftware(serverVersion)):
		read, possible = found.askOpenSSH(files, user, home)
	case name == "Dropbear" && user == "root" && isOpenWrt(files):
		read = []string{"/etc/dropbear/authorized_keys"}
	case name == "Dropbear", name == "TinySSH":
		read = defaultKeyFiles[:1]
	default:
		found.Unclear = true
		return found
	}

	real := func(name string) string {
		if !path.IsAbs(name) {
			name = path.Join(home, name)
		}
		if resolved, err := files.RealPath(name); err == nil && path.IsAbs(resolved) {
			return resolved
		}
		return path.Clean(name)
	}
	done := map[string]bool{real(managed): true}
	readsManaged, systemKeyElsewhere := false, false
	look := func(names []string) (withKeys []string) {
		for _, name := range names {
			target := real(name)
			readsManaged = readsManaged || target == real(managed)
			if done[target] || len(done) > maxKeyFiles {
				continue
			}
			done[target] = true
			content, err := files.ReadFile(target, maxConfigFile)
			if len(content) == 0 && err != nil && !errors.Is(err, fs.ErrNotExist) {
				found.Unclear = true
			}
			if holdsKeys(content) {
				withKeys = append(withKeys, name)
			}
			systemKeyElsewhere = systemKeyElsewhere || systemKey != "" && strings.Contains(string(content), systemKey)
		}
		return withKeys
	}
	certain := !found.Unclear
	found.Others = look(read)
	if certain && !readsManaged {
		if systemKey == "" || systemKeyElsewhere {
			found.NotRead = true
		} else {
			// the login says otherwise, so options on sshd's command line decide
			certain, found.Unclear = false, true
		}
	}
	if !certain {
		found.Possible, found.Others = found.Others, nil
	}
	found.Possible = append(found.Possible, look(possible)...)
	return found
}

// askOpenSSH returns the files the configuration names and those that only
// may count.
func (k *keySources) askOpenSSH(files hostFiles, user, home string) (read, possible []string) {
	config := readSSHDConfig(files, user)
	expand := func(names []string) (expanded []string) {
		for _, name := range names {
			if strings.EqualFold(name, "none") {
				continue
			}
			name, ok := expandKeyFile(name, user, home)
			if !ok {
				k.Unclear = true
				continue
			}
			expanded = append(expanded, name)
		}
		return expanded
	}
	values := config.keyFiles.value()
	if values == nil {
		values = defaultKeyFiles
	}
	read = expand(values)
	for _, names := range config.keyFiles.possible {
		possible = append(possible, expand(names)...)
	}
	if config.unreadable {
		possible = append(possible, defaultKeyFiles...)
	}
	k.Unclear = k.Unclear || config.unreadable || len(config.keyFiles.possible) > 0

	for _, command := range append([][]string{config.command.value()}, config.command.possible...) {
		if k.Program == "" && len(command) > 0 && !strings.EqualFold(command[0], "none") {
			k.Program = command[0]
		}
	}
	return read, possible
}

// expandKeyFile fills in the tokens of an AuthorizedKeysFile, false if it has
// one Keymaster cannot know.
func expandKeyFile(name, user, home string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		if name[i] != '%' {
			b.WriteByte(name[i])
			continue
		}
		if i++; i == len(name) {
			return "", false
		}
		switch name[i] {
		case '%':
			b.WriteByte('%')
		case 'u':
			b.WriteString(user)
		case 'h':
			b.WriteString(home)
		default:
			return "", false
		}
	}
	return b.String(), b.Len() > 0
}

// isOpenWrt tells whether the host runs OpenWrt, whose Dropbear takes root's
// keys from /etc.
func isOpenWrt(files hostFiles) bool {
	_, err := files.ReadFile("/etc/openwrt_release", maxConfigFile)
	return err == nil
}

// holdsKeys tells whether there is a key in an authorized_keys file.
func holdsKeys(content []byte) bool {
	_, _, _, _, err := ssh.ParseAuthorizedKey(content)
	return err == nil
}

// sanitized returns k with nothing in it that must not be shown.
func (k *keySources) sanitized() *keySources {
	if k == nil {
		return nil
	}
	return &keySources{cleanPaths(k.Others), cleanPaths(k.Possible), k.NotRead, cleanPath(k.Program), k.Unclear, k.broken}
}

// maxShownPath bounds the paths kept of a host.
const maxShownPath = 200

func cleanPath(name string) string {
	name = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, name)
	if len(name) > maxShownPath {
		name = strings.ToValidUTF8(name[:maxShownPath], "") + "..."
	}
	return name
}

func cleanPaths(names []string) []string {
	var clean []string
	for _, name := range names[:min(len(names), maxKeyFiles)] {
		if name = cleanPath(name); !slices.Contains(clean, name) {
			clean = append(clean, name)
		}
	}
	return clean
}

// findings are what a user should look at.
func (k *keySources) findings() []connector.Finding {
	var found []connector.Finding
	if k == nil {
		return nil
	}
	if k.NotRead {
		found = append(found, connector.Finding{connector.FindingKeysNotRead, ""})
	}
	if len(k.Others) > 0 {
		found = append(found, connector.Finding{connector.FindingOtherKeys, strings.Join(k.Others, ", ")})
	}
	if len(k.Possible) > 0 {
		found = append(found, connector.Finding{connector.FindingPossibleKeys, strings.Join(k.Possible, ", ")})
	}
	return found
}

// hostInfo tells the same and what is only a note.
func (k *keySources) hostInfo() []connector.HostInfo {
	if k == nil {
		return nil
	}
	var infos []connector.HostInfo
	add := func(value fmt.Stringer) {
		infos = append(infos, connector.HostInfo{i18n.Text("connector.ssh.sources.label"), value})
	}
	if k.NotRead {
		add(i18n.Text("connector.ssh.sources.not_read"))
	}
	if len(k.Others) > 0 {
		add(i18n.Text("connector.ssh.sources.others", strings.Join(k.Others, ", ")))
	}
	if len(k.Possible) > 0 {
		add(i18n.Text("connector.ssh.sources.possible", strings.Join(k.Possible, ", ")))
	}
	if k.Program != "" {
		add(i18n.Text("connector.ssh.sources.program", k.Program))
	}
	if k.Unclear {
		add(i18n.Text("connector.ssh.sources.unclear"))
	}
	return infos
}
