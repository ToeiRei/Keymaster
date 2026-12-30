// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// A password in a DSN is in no place, error or message, however it is written.
func FuzzParseTarget(f *testing.F) {
	for _, password := range []string{"secret-password", "p@ss:w/rd?#%&=", "with space'\\", "üñï\x00code"} {
		f.Add("app", password, "db.example:5432", "keymaster")
	}
	f.Fuzz(func(t *testing.T, user, password, host, name string) {
		if len(password) < 8 || strings.Contains(user+host+name+"[REDACTED]", password) || strings.ContainsAny(host, "/?#@()") || strings.Contains(user, ":") {
			return
		}
		quoted := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(password)
		for _, d := range [][2]string{
			{"postgres", "postgres://" + url.UserPassword(user, password).String() + "@" + host + "/" + url.PathEscape(name)},
			{"postgres", "postgres://u@" + host + "/x?password=" + strings.ReplaceAll(url.QueryEscape(password), "+", "%20")},
			{"postgres", fmt.Sprintf("host=localhost user=u password='%s' dbname=x", quoted)},
			{"mysql", user + ":" + password + "@tcp(" + host + ")/" + url.PathEscape(name)},
		} {
			target, err := ParseTarget(d[0], d[1])
			if err != nil {
				if strings.Contains(err.Error(), password) {
					t.Fatalf("%s: the error has the password: %v", d[0], err)
				}
				continue
			}
			if strings.Contains(target.Place, password) {
				t.Fatalf("%s: the place has the password: %s", d[0], target.Place)
			}
			for _, said := range []string{password, d[1], url.QueryEscape(password)} {
				if safe := target.Safe(errors.New("could not connect: " + said)).Error(); strings.Contains(safe, password) {
					t.Fatalf("%s: a message has the password: %s\nDSN %q, taken as %q", d[0], safe, d[1], target.secrets)
				}
			}
		}
	})
}

func FuzzSQLiteTarget(f *testing.F) {
	for _, dsn := range []string{"keymaster.db", "file:keymaster.db?mode=memory", "file:///C:/a%20b.db?_pragma=x", "file://localhost/x", ":memory:", "file:%zz", "file://"} {
		f.Add(dsn)
	}
	f.Fuzz(func(t *testing.T, dsn string) {
		if target, err := ParseTarget("sqlite", dsn); err == nil && target.Place == "" {
			t.Fatal("no place")
		}
	})
}
