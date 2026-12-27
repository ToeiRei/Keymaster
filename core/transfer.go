// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// CreateAccountTransfer implements api.Service.
func (c *Core) CreateAccountTransfer(ctx context.Context, requester api.UserRequester, progress chan<- api.ProgressAccount, id api.AccountId, ttl time.Duration, w io.Writer) error {
	if w == nil {
		return errors.New("transfer output is required")
	}
	if ttl <= 0 || ttl > api.MaxTransferTTL {
		return i18n.NewError("errors.client.transfer_ttl_invalid", api.MaxTransferTTL)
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
	if err := c.writeAuditLog(ctx, c.bun, "account.transfer.requested", api.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "expiresAt", Value: auditTime(expiresAt)},
	}); err != nil {
		return i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	cleanupFailed, transferErr := c.transferAccount(ctx, preparer, data, account, expiresAt, requester, progress, w)

	details := api.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "connection", Value: fmt.Sprintf("%s@%s:%d", account.Username, account.Host, account.Port)},
		{Key: "connector", Value: account.Connector},
		{Key: "expiresAt", Value: auditTime(expiresAt)},
	}
	if transferErr != nil {
		details = append(details, api.AuditLogDetail{Key: "result", Value: "error"}, api.AuditLogDetail{Key: "error", Value: transferErr.Error()})
		if cleanupFailed {
			details = append(details, api.AuditLogDetail{Key: "cleanup", Value: "failed"})
		}
	} else {
		details = append(details, api.AuditLogDetail{Key: "result", Value: "success"})
	}
	if err := c.writeAuditLog(context.WithoutCancel(ctx), c.bun, "account.transfer", details); err != nil {
		return errors.Join(transferErr, i18n.WrapError(err, "errors.client.audit_write_failed"))
	}
	return transferErr
}

// transferAccount installs the temporary key, writes it to w and deactivates
// the account. cleanupFailed reports that the key may still be on the target.
func (c *Core) transferAccount(ctx context.Context, preparer connector.TransferPreparer, data connector.DeployData, account api.Account, expiresAt time.Time, requester api.UserRequester, progress chan<- api.ProgressAccount, w io.Writer) (cleanupFailed bool, err error) {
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
