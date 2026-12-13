// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// CreateAccountTransfer implements client.Client.
func (c *Client) CreateAccountTransfer(ctx context.Context, requester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, ttl time.Duration, w io.Writer) (err error) {
	done := logOperation(ctx, "account.transfer", "account_id", id)
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	if w == nil {
		return errors.New("transfer output is required")
	}
	if ttl <= 0 || ttl > client.MaxTransferTTL {
		return i18n.NewError("errors.client.transfer_ttl_invalid", client.MaxTransferTTL)
	}
	expiresAt := time.Now().Add(ttl)
	account, err := c.GetAccount(ctx, id)
	if err != nil {
		return err
	}
	if !account.IsActive {
		return fmt.Errorf("account %d is inactive", id)
	}
	con, err := connector.Resolve(account.Connector)
	if err != nil {
		return err
	}
	preparer, ok := con.(connector.TransferPreparer)
	if !ok {
		return fmt.Errorf("connector %q does not support account transfers", account.Connector)
	}
	data, err := c.accountDeployData(ctx, con, account)
	if err != nil {
		return err
	}
	if err := c.writeAuditLog(ctx, c.bun, "account.transfer.requested", client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "expiresAt", Value: auditTime(expiresAt)},
	}); err != nil {
		return i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	cleanupFailed, transferErr := c.transferAccount(ctx, preparer, data, account, expiresAt, requester, progress, w)

	details := client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "connection", Value: fmt.Sprintf("%s@%s:%d", account.Username, account.Host, account.Port)},
		{Key: "connector", Value: account.Connector},
		{Key: "expiresAt", Value: auditTime(expiresAt)},
	}
	if transferErr != nil {
		details = append(details, client.AuditLogDetail{Key: "result", Value: "error"}, client.AuditLogDetail{Key: "error", Value: transferErr.Error()})
		if cleanupFailed {
			details = append(details, client.AuditLogDetail{Key: "cleanup", Value: "failed"})
		}
	} else {
		details = append(details, client.AuditLogDetail{Key: "result", Value: "success"})
	}
	if err := c.writeAuditLog(context.WithoutCancel(ctx), c.bun, "account.transfer", details); err != nil {
		return errors.Join(transferErr, i18n.WrapError(err, "errors.client.audit_write_failed"))
	}
	return transferErr
}

// transferAccount installs the temporary key, writes it to w and deactivates
// the account. cleanupFailed reports that the key may still be on the target.
func (c *Client) transferAccount(ctx context.Context, preparer connector.TransferPreparer, data connector.DeployData, account client.Account, expiresAt time.Time, requester client.UserRequester, progress chan<- client.ProgressAccount, w io.Writer) (cleanupFailed bool, err error) {
	var preparation connector.TransferPreparation
	forwardProgress(progress, func(p chan<- connector.Progress) {
		preparation, err = preparer.PrepareTransfer(ctx, data, accountConnectionData(account), expiresAt, requester, p)
	})
	if err != nil {
		return false, err
	}

	key := preparation.PrivateKey()
	defer clear(key)
	if len(key) == 0 {
		err = errors.New("connector returned an empty transfer key")
	} else {
		_, err = io.Copy(w, bytes.NewReader(key))
	}
	if err == nil {
		_, err = c.SetAccountActive(ctx, account.Id, false)
	}
	if err != nil {
		if abortErr := preparation.Abort(); abortErr != nil {
			return true, errors.Join(err, fmt.Errorf("could not remove the temporary transfer key: %w", abortErr))
		}
		return false, err
	}
	preparation.Commit()
	return false, nil
}
