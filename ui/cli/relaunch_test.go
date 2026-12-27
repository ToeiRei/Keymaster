// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests which arguments the program gets when it starts itself
// again.

package cli

import (
	"slices"
	"testing"
)

func TestArgsAgain(t *testing.T) {
	for _, c := range []struct {
		args    []string
		profile string
		want    []string
	}{
		{nil, "", []string{"--graphical"}},
		{[]string{"-g"}, "prod", []string{"--graphical", "--profile=prod"}},
		{[]string{"-g", "--profile", "one", "--config", "c.yaml"}, "two", []string{"--graphical", "--config", "c.yaml", "--profile=two"}},
		{[]string{"--database.dsn", "one.db", "--database.type=sqlite", "--language=de"}, "two", []string{"--graphical", "--language=de", "--profile=two"}},
		{[]string{"--database.dsn=one.db"}, "", []string{"--graphical", "--database.dsn=one.db"}},
		{[]string{"--profile=one"}, "", []string{"--graphical", "--profile=one"}},
	} {
		got := argsAgain(c.args, c.profile)
		if !slices.Equal(got, c.want) {
			t.Errorf("%q with %q: got %q, want %q", c.args, c.profile, got, c.want)
		}
		if again := argsAgain(got, c.profile); !slices.Equal(again, got) {
			t.Errorf("a second restart changes %q to %q", got, again)
		}
	}
}

// Another profile must not get the database the environment names.
func TestEnvAgain(t *testing.T) {
	env := []string{"HOME=/root", "KEYMASTER_DATABASE_TYPE=sqlite", "KEYMASTER_DATABASE_DSN=one.db", "KEYMASTER_LANGUAGE=de"}
	if got := envAgain(env, ""); !slices.Equal(got, env) {
		t.Errorf("the same profile gets %q", got)
	}
	if got, want := envAgain(env, "two"), []string{"HOME=/root", "KEYMASTER_LANGUAGE=de"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
