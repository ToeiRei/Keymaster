// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	_ "github.com/toeirei/keymaster/v2/connector/mock" // accounts here deploy through the mock connector
)

// cliRunner runs the root command against one database file.
type cliRunner struct {
	t   *testing.T
	dsn string
	in  io.Reader
}

func newCLIRunner(t *testing.T) cliRunner {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Cleanup(func() {
		viper.Reset()
		cfgFile = ""
	})
	return cliRunner{t, filepath.Join(tmp, "keymaster.db"), nil}
}

// resetCommands drops the flags and the context of the last run from c and
// its subcommands, which are package globals (a cancelled context would stick).
func resetCommands(c *cobra.Command) {
	c.Flags().VisitAll(func(f *pflag.Flag) {
		if s, ok := f.Value.(pflag.SliceValue); ok {
			_ = s.Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	})
	c.SetContext(context.Background())
	for _, sub := range c.Commands() {
		resetCommands(sub)
	}
}

// run executes args and returns stdout and stderr together.
func (r cliRunner) run(args ...string) (string, error) {
	r.t.Helper()
	viper.Reset()
	cfgFile = ""
	root := NewRootCmd()
	resetCommands(root)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(r.in)
	root.SetArgs(append(args, "--database.type", "sqlite", "--database.dsn", r.dsn))
	err := root.Execute()
	return out.String(), err
}

// ok runs args, fails on an error and checks the output holds all of want.
func (r cliRunner) ok(args []string, want ...string) string {
	r.t.Helper()
	out, err := r.run(args...)
	if err != nil {
		r.t.Fatalf("%v: %v\n%s", args, err, out)
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			r.t.Fatalf("%v: output misses %q:\n%s", args, w, out)
		}
	}
	return out
}

func args(s string) []string { return strings.Fields(s) }

func TestTagAndRuleCommands(t *testing.T) {
	r := newCLIRunner(t)
	alg, data := testKeyParts(t)

	r.ok(args("account create --username root --hostname web1 --connector mock --secret succeed=true --tag OS:Debian --tag site:berlin"), "ID: 1")
	r.ok(args("account create --username root --hostname web2 --connector mock --secret succeed=true"), "ID: 2")
	r.ok([]string{"key", "add", "--algorithm", alg, "--key-data", data, "--comment", "me@laptop", "--tag", "mine", "--tag", "nitrokey"}, "ID: 1")

	r.ok(args("account tag web2 os:debian extra"), "os:debian")
	r.ok(args("account untag 2 extra"), "root@web2", "tags: os:debian\n")
	if out := r.ok(args("account list --tag os:debian --tag site:berlin"), "web1"); strings.Contains(out, "web2") {
		t.Fatalf("AND filter let web2 through:\n%s", out)
	}
	r.ok(args("account list --tag os:debian"), "web1", "web2", "TAGS")
	r.ok(args("key list --tag nitrokey"), "me@laptop", "mine,nitrokey")
	r.ok(args("key untag 1 nitrokey"), "Key 1 tags: mine")
	if _, err := r.run(args("key tag 1 bad,tag")...); err == nil {
		t.Fatal("an invalid tag must fail")
	}

	if out := r.ok(args("rule add --key-tag mine --account-tag os:debian"), "Rule added with ID: 1"); strings.Contains(out, "Warning") {
		t.Fatalf("a matching rule must not warn: %s", out)
	}
	if _, err := r.run(args("rule add --key-tag mine --account-tag os:debian")...); err == nil {
		t.Fatal("a duplicate rule must fail")
	}
	r.ok(args("rule add --key 1 --account web1"), "Rule added with ID: 2")
	if _, err := r.run(args("rule add --all-keys --all-accounts")...); err == nil {
		t.Fatal("all keys for all accounts must fail")
	}
	if _, err := r.run(args("rule add --key 1 --all-keys --account web1")...); err == nil {
		t.Fatal("two key sides must fail")
	}
	if _, err := r.run(args("rule add --key 0 --account web1")...); err == nil {
		t.Fatal("key 0 must fail, not give all keys")
	}
	r.ok(args("rule delete 2"))
	r.ok(args("rule add --key-tag os:debain --all-accounts"), "Rule added", "Warning: the rule matches no unexpired key yet.")
	r.ok(args("rule delete 3"))
	r.ok(args("rule add --all-keys --account web2"), "Rule added with ID: 4")
	r.ok(args("rule list"), "all keys", "account 2")
	r.ok(args("rule delete 4"))
	if _, err := r.run(args("rule add --key-tag mine")...); err == nil {
		t.Fatal("the account side is required")
	}
	r.ok(args("rule list"), "tag mine", "tag os:debian", "never")
	r.ok(args("account show web1"), "Tags:         os:debian,site:berlin", "me@laptop", "rule 1")

	// the cron case: deploy and verify a tag of hosts
	if out := r.ok(args("deploy --tag site:berlin"), "root@web1:22: deployed"); strings.Contains(out, "web2") {
		t.Fatalf("deploy by tag reached web2:\n%s", out)
	}
	r.ok(args("deploy --tag os:debian"), "root@web1:22: deployed", "root@web2:22: deployed")
	r.ok(args("audit --tag os:debian"), "root@web1:22: in sync", "root@web2:22: in sync")
	if _, err := r.run(args("deploy web1 --tag os:debian")...); err == nil {
		t.Fatal("an account and --tag together must fail")
	}
	if _, err := r.run(args("audit --tag site:berln")...); err == nil {
		t.Fatal("an unknown tag must fail, not audit nothing")
	}
	r.ok(args("account tag web2 spare"), "spare")
	r.ok(args("account disable 2"), "")
	r.ok(args("deploy --tag spare"), "No accounts to process.")
	r.ok(args("account enable 2"), "")
	if _, err := r.run(args("tag show nobody")...); err == nil {
		t.Fatal("tag show of an unknown tag must fail")
	}

	r.ok([]string{"tag", "set", "os:debian", "--color", "#ABC", "--description", "bookworm and later"}, "updated")
	r.ok(args("tag set mine --description mykeys"), "updated")
	r.ok(args("tag list"), "#aabbcc", "bookworm and later", "auto:")
	r.ok(args("tag show os:debian"), "Color:        #aabbcc", "Accounts (2)", "Rules (1)")
	if _, err := r.run(args("tag set mine --color purple")...); err == nil {
		t.Fatal("an unknown color must fail")
	}
	r.ok(args("tag set os:debian --color auto"), "updated")
	r.ok(args("tag rename OS:Debian os:deb"), "Tag os:debian renamed to os:deb")
	r.ok(args("tag rename os:deb OS:DEB"), "Tag os:deb unchanged")
	r.ok(args("rule list"), "tag os:deb")
	r.ok(args("account list --tag os:deb"), "web1", "web2")

	r.ok(args("rule set-expiry 1 2020-01-01"), "2020-01-01")
	if out := r.ok(args("rule list")); !strings.Contains(out, "No rules found.") {
		t.Fatalf("expired rules are hidden by default:\n%s", out)
	}
	r.ok(args("rule list --expired"), "2020-01-01")
	r.ok(args("rule delete 1"), "Rule 1 deleted")
	r.ok(args("tag delete OS:deb"), "Tag os:deb deleted")
	if out := r.ok(args("tag list")); strings.Contains(out, "os:deb") {
		t.Fatalf("the tag is still there:\n%s", out)
	}

	// the old global commands keep working, deprecated
	r.ok(args("key enable-global 1"), "deprecated", "goes to all accounts")
	r.ok(args("key list --global yes"), "me@laptop")
	r.ok(args("key list --all-accounts yes"), "me@laptop", "ALL_ACCOUNTS")
	r.ok(args("key show 1"), "All accounts:  yes")
	r.ok(args("rule list"), "key 1", "all accounts")
	r.ok(args("key disable-global 1"), "no longer goes to all accounts")
	r.ok(args("rule list"), "No rules found.")
}
