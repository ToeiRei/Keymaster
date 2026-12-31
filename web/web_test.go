// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package web_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/locales"
	"github.com/toeirei/keymaster/v2/web"
)

// The browser fills in arguments with web/shared/src/format.ts, whose test
// has the same cases.
func TestTheBrowserFormatsLikeGo(t *testing.T) {
	raw, err := os.ReadFile("shared/testdata/format.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Text string
		Args []any
		Want string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		for i, arg := range c.Args {
			if f, ok := arg.(float64); ok {
				c.Args[i] = int(f)
			}
		}
		got := c.Text
		if len(c.Args) > 0 {
			got = fmt.Sprintf(c.Text, c.Args...)
		}
		if got != c.Want {
			t.Errorf("%q gives %q, want %q", c.Text, got, c.Want)
		}
	}
}

func TestTheBrowserKnowsAllVerbs(t *testing.T) {
	names, err := fs.Glob(locales.LocaleFS, "*.yaml")
	if err != nil || len(names) == 0 {
		t.Fatal(names, err)
	}
	verb := regexp.MustCompile(`%[^a-zA-Z%]*[a-zA-Z%]`)
	known := regexp.MustCompile(`^%(\[\d+\])?[svdqw%]$`)
	for _, name := range names {
		raw, err := locales.LocaleFS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range verb.FindAllString(string(raw), -1) {
			if !known.MatchString(v) {
				t.Errorf("%s: format.ts does not know %q", name, v)
			}
		}
	}
}

func TestTheAdminUIIsBuilt(t *testing.T) {
	files := web.Admin()
	if files == nil {
		t.Skip("built without it")
	}
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	assets := regexp.MustCompile(`(?:src|href)="([^"]+)"`).FindAllStringSubmatch(string(index), -1)
	if len(assets) == 0 {
		t.Error("the page loads nothing")
	}
	for _, a := range assets {
		// under any address, and from this server only
		name, relative := strings.CutPrefix(a[1], "./")
		if _, err := fs.Stat(files, name); !relative || err != nil {
			t.Errorf("the page loads %s: %v", a[1], err)
		}
	}
}
