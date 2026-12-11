// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package core

import (
	"fmt"
	"net/url"
)

// IssueReportURL builds a GitHub issue draft containing only the supplied
// version, platform and database type. It does not submit the issue.
func IssueReportURL(kind, version, platform, database string) (string, error) {
	var template, body string
	switch kind {
	case "bug":
		template = "bug_report.md"
		body = "## Description\n\n\n## Steps to reproduce\n\n1. \n\n## Expected behavior\n\n\n## Actual behavior\n\n\n## Environment\n"
	case "feature":
		template = "feature_request.md"
		body = "## Problem\n\n\n## Proposed solution\n\n\n## Alternatives\n\n\n## Environment\n"
	default:
		return "", fmt.Errorf("unknown issue kind: %q", kind)
	}
	body += fmt.Sprintf("\n- Keymaster version: %s\n- OS/architecture: %s\n- Database: %s\n\n## Additional context\n", version, platform, database)
	params := url.Values{"template": {template}, "body": {body}}
	return "https://github.com/ToeiRei/Keymaster/issues/new?" + params.Encode(), nil
}
