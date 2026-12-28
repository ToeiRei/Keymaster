//go:build !js

package bunrewrite

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"strconv"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/browserview"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	_ "modernc.org/sqlite"
)

// ReadBrowserSnapshot opens only the supplied backup. It bypasses the live
// database bootstrap so it cannot migrate the file or write a database lock.
func ReadBrowserSnapshot(ctx context.Context, path, source string) (browserview.Snapshot, error) {
	return readWebSnapshot(ctx, path, source, "mode=ro&immutable=1")
}

// ReadWebSnapshot uses SQLite read-only mode with WAL visibility.
func ReadWebSnapshot(ctx context.Context, path string) (browserview.Snapshot, error) {
	return readWebSnapshot(ctx, path, "production", "mode=ro&_pragma=busy_timeout(1000)")
}

func readWebSnapshot(ctx context.Context, path, source, query string) (browserview.Snapshot, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return browserview.Snapshot{}, err
	}
	dsn := url.URL{Scheme: "file", Path: absolute, RawQuery: query}
	conn, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return browserview.Snapshot{}, err
	}
	db := bun.NewDB(conn, sqlitedialect.New())
	defer db.Close()
	reader := &Client{bun: db, lock: context.Background()}
	var view browserview.Snapshot
	view.Source = source
	err = reader.readInTx(ctx, func(ctx context.Context, tx *Client) error {
		return loadBrowserSnapshot(ctx, tx, &view)
	})
	return view, err
}

func loadBrowserSnapshot(ctx context.Context, c *Client, view *browserview.Snapshot) error {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return err
	}
	view.Accounts = make([]browserview.Account, 0, len(accounts))
	for _, account := range accounts {
		view.Accounts = append(view.Accounts, browserview.AccountView(account))
	}
	dirty, err := c.ListAccountsDirty(ctx)
	if err != nil {
		return err
	}
	for _, account := range dirty {
		view.Dirty = append(view.Dirty, account.Id)
	}
	if view.Keys, err = c.ListPublicKeys(ctx); err != nil {
		return err
	}
	if view.Rules, err = c.ListRules(ctx, true); err != nil {
		return err
	}
	if view.Tags, err = c.ListTags(ctx); err != nil {
		return err
	}
	if view.Servers, err = c.ListServers(ctx); err != nil {
		return err
	}
	if view.Health, err = c.ListAccountHealth(ctx); err != nil {
		return err
	}
	events, err := c.ListAuditLogs(ctx, 0, 100)
	if err != nil {
		return err
	}
	for _, event := range events {
		view.Audit = append(view.Audit, client.AuditLog{
			Id: event.Id, Timestamp: event.Timestamp, Action: event.Action,
			Details: safeAuditDetails(event.Details),
		})
	}
	return nil
}

// Omit free-form legacy details, errors and audit metadata from browser responses.
func safeAuditDetails(details client.AuditLogDetails) client.AuditLogDetails {
	var safe client.AuditLogDetails
	for _, detail := range details {
		switch detail.Key {
		case "accountId", "keyCount":
			if n, err := strconv.Atoi(detail.Value); err == nil && n >= 0 {
				safe = append(safe, detail)
			}
		case "result":
			switch detail.Value {
			case "success", "error", "partial", "failed":
				safe = append(safe, detail)
			}
		}
	}
	return safe
}
