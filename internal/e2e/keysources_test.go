// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build e2e

package e2e_test

import (
	"fmt"
	"strings"
	"testing"
)

// Not a key that gets in without a word about it, and no warning about one
// that does not.
func TestKeymasterKnowsWhereKeysComeFrom(t *testing.T) {
	for name, k := range farm {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, km := newHost(t, k, nil), newKeymaster(t, "", "")
			web := km.addHost(t, h, h.name, h.port)
			km.run(t, trust, "deploy", web)

			home := strings.TrimSpace(h.sh(t, "", "eval echo ~"+h.login))
			second, extra := home+"/.ssh/authorized_keys2", "/etc/keymaster-test/"+h.login
			openSSH := k.dockerfile == "openssh.Dockerfile"
			var changed bool // the configuration

			check := func(what, file string, guest key) {
				t.Helper()
				km.run(t, "", "audit", web)
				health, facts := km.run(t, "", "account", "health"), km.run(t, "", "account", "show", web)
				told := strings.Contains(facts, "Other ways in: ")
				warned := strings.Contains(health, "other_keys")
				unsure := strings.Contains(health, "possible_keys")
				if strings.Contains(health, "keys_not_read") {
					t.Errorf("%s: Keymaster's own file is read, but it says no:\n%s", what, health)
				}
				if file == "" {
					if warned || unsure {
						t.Errorf("%s: a warning about nothing:\n%s", what, health)
					}
					return
				}
				in := h.admits(t, guest)
				t.Logf("%s: gets in %v, warned %v, unsure %v, told %v", what, in, warned, unsure, told)
				switch {
				case in && !told:
					t.Errorf("%s: %s gets in, and Keymaster says nothing:\n%s", what, file, facts)
				case !in && (warned || unsure && !strings.Contains(facts, "there may be more")):
					t.Errorf("%s: %s does not get in, but Keymaster warns:\n%s", what, file, health)
				case in && openSSH && changed && !warned && !strings.Contains(facts, "there may be more") && !strings.Contains(facts, "a program can"):
					t.Errorf("%s: no warning about %s:\n%s", what, file, health)
				}
			}

			check("as installed", "", key{})
			guest := newKey(t, "guest")
			h.sh(t, guest.line()+"\n", fmt.Sprintf(`mkdir -p %[1]s/.ssh; cat > %[2]s; chown -R %[3]s %[1]s/.ssh; chmod 700 %[1]s/.ssh; chmod 600 %[2]s`, home, second, h.login))
			check("authorized_keys2", second, guest)
			h.sh(t, "", "rm "+second)
			if !openSSH || k.path != "" {
				return // no configuration, or a command line that has its own idea
			}

			changed = true
			other := newKey(t, "other")
			h.sh(t, other.line()+"\n", fmt.Sprintf(`mkdir -p /etc/keymaster-test; cat > %s; chmod 755 /etc/keymaster-test; chmod 644 %[1]s
				printf '#!/bin/sh\ncat %[1]s\n' > /usr/local/bin/keymaster-test-keys; chmod 755 /usr/local/bin/keymaster-test-keys
				f=/etc/ssh/sshd_config; [ -f $f ] || cp /usr/etc/ssh/sshd_config $f; cp $f /tmp/sshd_config`, extra))
			configure := func(first, last, mode string) {
				t.Helper()
				h.sh(t, first+"\n", fmt.Sprintf(`{ cat; cat /tmp/sshd_config; printf '\n%%s\n' '%s'; } > /etc/ssh/sshd_config
					chmod %s /etc/ssh/sshd_config; $(command -v sshd || echo /usr/sbin/sshd) -t && kill -HUP 1 && sleep 1`, last, mode))
			}
			both := "AuthorizedKeysFile .ssh/authorized_keys " + extra
			for what, c := range map[string]struct{ first, last, mode string }{
				"another file":                    {both, "", "644"},
				"another file, unreadable config": {both, "", "600"},
				"a block for this user":           {"", "Match User " + h.login + "\n" + both, "644"},
				"a block for another user":        {"", "Match User nobody\n" + both, "644"},
				"a block for this group":          {"", "Match Group " + h.login + "\n" + both, "644"},
				"a program":                       {"AuthorizedKeysCommand /usr/local/bin/keymaster-test-keys\nAuthorizedKeysCommandUser nobody", "", "644"},
				"an included file":                {"Include /etc/ssh/keymaster-test.conf", "", "644"},
				"an included file, by pattern":    {"Include /etc/ssh/[!0]eymaster-test.conf", "", "644"},
			} {
				if strings.HasPrefix(c.first, "Include") {
					if name == "ubuntu 18.04" || name == "almalinux 8" {
						continue // too old for it
					}
					h.sh(t, both+"\n", "cat > /etc/ssh/keymaster-test.conf; chmod 644 /etc/ssh/keymaster-test.conf")
				}
				configure(c.first, c.last, c.mode)
				check(what, extra, other)
			}

			// people move their keys, and Keymaster writes on where nobody looks
			h.sh(t, h.read(t), "cat > "+extra)
			configure("AuthorizedKeysFile "+extra, "", "644")
			km.run(t, "", "audit", web)
			if health := km.run(t, "", "account", "health"); !strings.Contains(health, "keys_not_read") &&
				!strings.Contains(km.run(t, "", "account", "show", web), "there may be more") {
				t.Errorf("the server reads another file now, and Keymaster does not notice:\n%s", health)
			}
		})
	}
}
