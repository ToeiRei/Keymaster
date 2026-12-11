// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package main

import (
	"context"
	"errors"
	"fmt"
	stdlog "log"

	log "github.com/charmbracelet/log"
	bun "github.com/toeirei/keymaster/v2/client/bunrewrite"
	_ "github.com/toeirei/keymaster/v2/connector/mock"
	"github.com/toeirei/keymaster/v2/i18n"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (err error) {
	ctx := context.Background()
	i18n.Init("en")
	c, err := bun.NewDefaultBunClient(stdlog.Default(), "debug export")
	if err != nil {
		return fmt.Errorf("open client: %w", err)
	}
	defer func() {
		err = errors.Join(err, c.Close(ctx))
	}()

	accounts := []struct {
		username    string
		host        string
		description string
	}{
		{"user1", "host1.com", "prod-web-1"},
		{"user2", "host2.com", ""},
		{"user3", "host3.com", "inactive-host"},
	}
	for i, account := range accounts {
		created, err := c.CreateAccount(ctx, account.username, account.host, 22, account.description, "mock", map[string]string{"succeed": "true"})
		if err != nil {
			return fmt.Errorf("create account %s: %w", account.username, err)
		}
		if i == len(accounts)-1 {
			if _, err := c.SetAccountActive(ctx, created.Id, false); err != nil {
				return fmt.Errorf("deactivate account %s: %w", account.username, err)
			}
		}
	}

	all, err := c.ListAccounts(ctx)
	if err != nil {
		return fmt.Errorf("list accounts: %w", err)
	}
	var activeCount int
	for _, account := range all {
		if account.IsActive {
			activeCount++
		}
	}
	log.Infof("active accounts: %d", activeCount)
	for _, account := range all {
		if account.IsActive {
			log.Infof("account: %+v", account)
		}
	}

	log.Infof("all accounts: %d", len(all))
	for _, account := range all {
		log.Infof("all account: %+v", account)
	}
	return nil
}
