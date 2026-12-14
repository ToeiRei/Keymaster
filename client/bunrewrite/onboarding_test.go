// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"log"
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
)

// knownCapturingConnector records the caches BeginOnboarding receives.
type knownCapturingConnector struct {
	connector.Connector
	known []connector.Cache
}

func (c *knownCapturingConnector) BeginOnboarding(ctx context.Context, connectionData connector.ConnectionData, known []connector.Cache, credentials *connector.BootstrapCredentials, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.OnboardingSession, error) {
	c.known = known
	return c.Connector.BeginOnboarding(ctx, connectionData, known, credentials, userRequester, progress)
}

func TestInspectHost_PassesCachesOfAccountsOnTheTarget(t *testing.T) {
	ctx := context.Background()
	base, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	fake := &knownCapturingConnector{Connector: base}
	connector.Register("known-test", fake)

	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.onboarding.known")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()

	for _, target := range []struct {
		user, host, connectorKey string
		port                     int
	}{
		{"root", "host.example", "known-test", 22},
		{"backup", "host.example", "known-test", 22},
		{"web", "host.example", "known-test", 2222},
		{"root", "other.example", "known-test", 22},
		{"admin", "host.example", "mock", 22},
	} {
		if _, err := c.CreateAccount(ctx, target.user, target.host, target.port, "", target.connectorKey, map[string]string{"succeed": "true"}); err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}
	}

	progress := make(chan client.ProgressAccount, 16)
	inspection, err := c.InspectHost(ctx, nil, progress, "known-test", "host.example", 22, "deploy", &client.BootstrapCredentials{Password: []byte("pw")})
	close(progress)
	if err != nil {
		t.Fatalf("InspectHost: %v", err)
	}
	defer c.CancelOnboarding(inspection.Id)

	if len(fake.known) != 2 {
		t.Fatalf("got %d caches, want those of the 2 accounts on host.example:22 with the same connector", len(fake.known))
	}
}

// recordsSession replaces the keys a mock onboarding session found.
type recordsSession struct {
	connector.OnboardingSession
	records []connector.DeployRecord
}

func (s *recordsSession) ExistingKeys() []connector.DeployRecord { return s.records }

type recordsConnector struct {
	connector.Connector
	records []connector.DeployRecord
}

func (c *recordsConnector) BeginOnboarding(ctx context.Context, connectionData connector.ConnectionData, known []connector.Cache, credentials *connector.BootstrapCredentials, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.OnboardingSession, error) {
	session, err := c.Connector.BeginOnboarding(ctx, connectionData, known, credentials, userRequester, progress)
	if err != nil {
		return nil, err
	}
	return &recordsSession{session, c.records}, nil
}

func TestOnboardAccount_PreservesDuplicateComments(t *testing.T) {
	ctx := context.Background()
	base, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	connector.Register("comments-test", &recordsConnector{Connector: base, records: []connector.DeployRecord{
		{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAIcomment1", Comment: ""},
		{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAIcomment2", Comment: " "},
		{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAIcomment3", Comment: "dup"},
		{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAIcomment4", Comment: "dup"},
	}})

	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.onboarding.comments")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	if _, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDR5B2Qwjgt7X3zJ1c3SmEX9gqA99T0s/+88AihUdIfF dup", "dup", "", time.Time{}); err != nil {
		t.Fatalf("CreatePublicKey: %v", err)
	}

	progress := make(chan client.ProgressAccount, 64)
	defer close(progress)
	inspection, err := c.InspectHost(ctx, nil, progress, "comments-test", "host.example", 22, "deploy", &client.BootstrapCredentials{UseAgent: true})
	if err != nil {
		t.Fatalf("InspectHost: %v", err)
	}
	account, err := c.OnboardAccount(ctx, progress, inspection.Id, "", nil, []int{0, 1, 2, 3})
	if err != nil {
		t.Fatalf("OnboardAccount: %v", err)
	}

	keys, err := c.ListPublicKeysLinkedToAccount(ctx, account.Id, false)
	if err != nil {
		t.Fatal(err)
	}
	var comments []string
	for _, key := range keys {
		comments = append(comments, key.Comment)
	}
	slices.Sort(comments)
	want := []string{"deploy@host.example", "deploy@host.example", "dup", "dup"}
	if !slices.Equal(comments, want) {
		t.Fatalf("comments = %q, want %q", comments, want)
	}
	if dirty, err := c.IsAccountDirty(ctx, account); err != nil || dirty {
		t.Fatalf("the stored comments must match the written file: dirty=%v err=%v", dirty, err)
	}
}

// TestOnboardAccount_WithTags onboards a tagged account: a selected key a tag
// rule already gives the account is not linked, a new one is, and the written
// file holds both, so the account is clean right away.
func TestOnboardAccount_WithTags(t *testing.T) {
	ctx := context.Background()
	base, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	const ruleKey = "AAAAC3NzaC1lZDI1NTE5AAAAIM7MFQfcHd1ylZUcKQiI8JWtuQRNG3PWlubfBl1oO9T8"
	connector.Register("tags-test", &recordsConnector{Connector: base, records: []connector.DeployRecord{
		{Algorithm: "ssh-ed25519", Data: ruleKey, Comment: "ansible"},
		{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAInewkey", Comment: "new"},
	}})
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.onboarding.tags")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(ctx) }()
	ansible, err := c.CreatePublicKey(ctx, "ssh-ed25519 "+ruleKey+" ansible", "ansible", "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetPublicKeyTags(ctx, ansible.Id, []string{"ansible"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateRule(ctx, client.Rule{PublicKeyTag: "ansible", AccountTag: "os:debian"}); err != nil {
		t.Fatal(err)
	}

	progress := make(chan client.ProgressAccount, 64)
	defer close(progress)
	inspection, err := c.InspectHost(ctx, nil, progress, "tags-test", "host.example", 22, "deploy", &client.BootstrapCredentials{UseAgent: true})
	if err != nil {
		t.Fatal(err)
	}
	account, err := c.OnboardAccount(ctx, progress, inspection.Id, "", []string{"OS:Debian"}, []int{0, 1})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(account.Tags, []string{"os:debian"}) {
		t.Fatalf("tags = %v", account.Tags)
	}
	links, err := c.ListLinksForAccount(ctx, account.Id, true)
	if err != nil || len(links) != 1 || links[0].PublicKeyId == ansible.Id {
		t.Fatalf("only the new key is linked: %+v, %v", links, err)
	}
	access, err := c.ListAccountAccess(ctx, account.Id)
	if err != nil || len(access) != 2 {
		t.Fatalf("access = %+v, %v", access, err)
	}
	if dirty, err := c.IsAccountDirty(ctx, account); err != nil || dirty {
		t.Fatalf("onboarded account must be clean: dirty=%v err=%v", dirty, err)
	}
}

func TestOnboardAccount_ExpiringRuleKeepsLink(t *testing.T) {
	ctx := context.Background()
	base, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	const mine = "AAAAC3NzaC1lZDI1NTE5AAAAIM7MFQfcHd1ylZUcKQiI8JWtuQRNG3PWlubfBl1oO9T8"
	connector.Register("tags-test-expiring", &recordsConnector{Connector: base, records: []connector.DeployRecord{
		{Algorithm: "ssh-ed25519", Data: mine, Comment: "me"},
	}})
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.onboarding.expiring")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(ctx) }()
	key, err := c.CreatePublicKey(ctx, "ssh-ed25519 "+mine+" me", "me", "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetPublicKeyTags(ctx, key.Id, []string{"mine"}); err != nil {
		t.Fatal(err)
	}
	// the rule gives the key only for a while; keeping it on the host must
	// not depend on the rule
	if _, err := c.CreateRule(ctx, client.Rule{PublicKeyTag: "mine", AccountTag: "web", ExpiresAt: time.Now().Add(24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}

	progress := make(chan client.ProgressAccount, 64)
	defer close(progress)
	inspection, err := c.InspectHost(ctx, nil, progress, "tags-test-expiring", "host.example", 22, "deploy", &client.BootstrapCredentials{UseAgent: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.OnboardAccount(ctx, progress, inspection.Id, "", []string{"not a tag!"}, []int{0}); err == nil {
		t.Fatalf("a bad tag must fail")
	}
	account, err := c.OnboardAccount(ctx, progress, inspection.Id, "", []string{"web"}, []int{0})
	if err != nil {
		t.Fatalf("a bad tag must not use up the inspection: %v", err)
	}
	links, err := c.ListLinksForAccount(ctx, account.Id, true)
	if err != nil || len(links) != 1 || links[0].PublicKeyId != key.Id {
		t.Fatalf("the kept key needs its own link: %+v, %v", links, err)
	}
	if dirty, err := c.IsAccountDirty(ctx, account); err != nil || dirty {
		t.Fatalf("onboarded account must be clean: dirty=%v err=%v", dirty, err)
	}
}
