// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package core

import (
	"net/url"
	"strings"
	"testing"
)

func TestIssueReportURL(t *testing.T) {
	for _, tc := range []struct {
		kind, template string
		headings       []string
	}{
		{"bug", "bug_report.md", []string{"## Description", "## Steps to reproduce", "## Expected behavior", "## Actual behavior"}},
		{"feature", "feature_request.md", []string{"## Problem", "## Proposed solution", "## Alternatives"}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			link, err := IssueReportURL(tc.kind, "v1.2.3 + dev", "linux/amd64", "postgres")
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(link)
			if err != nil {
				t.Fatal(err)
			}
			if u.Scheme != "https" || u.Host != "github.com" || u.Path != "/ToeiRei/Keymaster/issues/new" {
				t.Fatalf("unexpected issue destination: %s", link)
			}
			if got := u.Query().Get("template"); got != tc.template {
				t.Errorf("template = %q, want %q", got, tc.template)
			}
			body := u.Query().Get("body")
			for _, want := range append(tc.headings, "Keymaster version: v1.2.3 + dev", "OS/architecture: linux/amd64", "Database: postgres", "## Additional context") {
				if !strings.Contains(body, want) {
					t.Errorf("body missing %q: %q", want, body)
				}
			}
			if len(u.Query()) != 2 {
				t.Errorf("unexpected query parameters: %v", u.Query())
			}
		})
	}
	if _, err := IssueReportURL("invalid", "", "", ""); err == nil {
		t.Fatal("invalid issue kind accepted")
	}
}
