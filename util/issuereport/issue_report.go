// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package issuereport

import (
	"fmt"
	"net/url"
)

// RepoURL is Keymaster's GitHub repository.
const RepoURL = "https://github.com/ToeiRei/Keymaster"

// Pages the frontends' help links to.
const (
	DocumentationURL = RepoURL + "/blob/main/DOCUMENTATION.md"
	FAQURL           = RepoURL + "/blob/main/FAQ.md"
)

// URL builds a GitHub issue draft containing only the supplied
// version, platform and database type. It does not submit the issue.
func URL(kind, version, platform, database string) (string, error) {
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
	return RepoURL + "/issues/new?" + params.Encode(), nil
}
