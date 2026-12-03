// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/toeirei/keymaster/client"
	"github.com/toeirei/keymaster/connector"
	"github.com/toeirei/keymaster/ui/i18n"
)

type transferPackage struct {
	Format      string `json:"format"`
	Version     int    `json:"version"`
	Connector   string `json:"connector"`
	Username    string `json:"username"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Description string `json:"description"`
	PrivateKey  []byte `json:"private_key"`
}

// CreateAccountTransfer implements client.Client.
func (c *Client) CreateAccountTransfer(ctx context.Context, requester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, w io.Writer) error {
	if w == nil {
		return errors.New("transfer output is required")
	}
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
	}); err != nil {
		return i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	var preparation connector.TransferPreparation
	forwardProgress(progress, func(p chan<- connector.Progress) {
		preparation, err = preparer.PrepareTransfer(ctx, data, accountConnectionData(account), requester, p)
	})
	if err != nil {
		return err
	}

	key := preparation.PrivateKey()
	defer clear(key)
	pkg := transferPackage{
		Format: "keymaster-transfer", Version: 1, Connector: account.Connector,
		Username: account.Username, Host: account.Host, Port: account.Port,
		Description: account.Description, PrivateKey: key,
	}
	encoded, err := json.Marshal(pkg)
	if err == nil {
		defer clear(encoded)
		_, err = io.Copy(w, bytes.NewReader(encoded))
	}
	if err == nil {
		_, err = c.SetAccountActive(ctx, id, false)
	}
	if err != nil {
		if abortErr := preparation.Abort(); abortErr != nil {
			err = errors.Join(err, fmt.Errorf("could not remove the temporary transfer key: %w", abortErr))
		}
		return err
	}
	preparation.Commit()
	return nil
}
