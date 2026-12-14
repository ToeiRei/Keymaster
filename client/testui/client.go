// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package testui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/user"
	"slices"
	"strings"
	"time"

	"github.com/jinzhu/copier"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
	_ "github.com/toeirei/keymaster/v2/connector/mock" // activate the mock connector so ListConnectorKeys reports it
	_ "github.com/toeirei/keymaster/v2/connector/ssh"  // activate the ssh connector so ListConnectorKeys reports it
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/slicest"
)

type Client struct {
	// local temporary repository for testing ui features
	publicKeys   map[client.PublicKeyId]client.PublicKey
	accounts     map[client.AccountId]client.Account
	links        map[linkKey]client.Link
	rules        map[client.RuleId]client.Rule
	tagMetadata  map[string]client.Tag
	auditLogs    []client.AuditLog
	remoteStates map[client.AccountId]string
	deployCaches map[client.AccountId]string

	// id counter to simulate serial
	publicKeyIdCounter client.PublicKeyId
	accountIdCounter   client.AccountId
	auditLogIdCounter  client.AuditLogId
	ruleIdCounter      client.RuleId
}

// *[Client] implements [client.Client]
var _ client.Client = (*Client)(nil)

// --- utils ---

func (c *Client) writeAuditLog(action string, details client.AuditLogDetails) error {
	hostname, err := os.Hostname()
	if err != nil {
		return err
	}

	osuser, err := user.Current()
	if err != nil {
		return err
	}

	c.auditLogIdCounter++
	c.auditLogs = append(c.auditLogs, client.AuditLog{
		Id:        c.auditLogIdCounter,
		Timestamp: time.Now(),
		Metadata: client.AuditLogMetadata{
			Hostname: hostname,
			Hostuser: osuser.Username,
			Referer:  "testui",
		},
		Action:  action,
		Details: details,
	})

	return nil
}

func (c *Client) accountDeployData(ctx context.Context, account client.Account) (string, error) {
	publicKeys, err := c.ListPublicKeysLinkedToAccount(ctx, account.Id, false)
	if err != nil {
		return "", err
	}

	slices.SortFunc(publicKeys, func(pk1, pk2 client.PublicKey) int { return int(pk1.Id - pk2.Id) })

	return strings.Join(slicest.Map(publicKeys, func(pk client.PublicKey) string {
		return fmt.Sprintf("%s %s %s", pk.Algorithm, pk.Data, pk.Comment)
	}), "\n"), nil
}

func (c *Client) accountDeployCache(account client.Account, deployCache string) string {
	return fmt.Sprintf("%s %s@%s:%d\n%s", account.Connector, account.Username, account.Host, account.Port, deployCache)
}

// newSecret builds a connector secret from per-field values, using the connector
// that owns its shape. Accounts live in memory here, so the secret is held as
// the connector's type rather than serialized and parsed back.
func newSecret(connectorKey string, values map[string]string) (connector.Secret, error) {
	con, err := connector.Resolve(connectorKey)
	if err != nil {
		return nil, err
	}

	return con.ParseSecretFromValues(values)
}

// auditAccount renders an account for the audit log without its connector secret.
// Not every connector's secret redacts itself under %#v, which only consults
// fmt.Formatter and GoStringer, so drop it rather than trust the type.
func auditAccount(account client.Account) string {
	account.ConnectorSecret = nil
	return fmt.Sprintf("%#v", account)
}

// --- Lifecycle & Initialization ---

func NewClient() *Client {
	return &Client{
		publicKeys:   make(map[client.PublicKeyId]client.PublicKey),
		accounts:     make(map[client.AccountId]client.Account),
		links:        make(map[linkKey]client.Link),
		rules:        make(map[client.RuleId]client.Rule),
		tagMetadata:  make(map[string]client.Tag),
		remoteStates: make(map[client.AccountId]string),
		deployCaches: make(map[client.AccountId]string),
	}
}

func (c *Client) Close(ctx context.Context) error {
	return nil
}

// NOT THREAD SAFE! ONLY FOR TESTING!
func (c *Client) WithTransaction(ctx context.Context, fn func(ctx context.Context, c client.Client) error) error {
	// create copy of client to use in transaction
	transactionClient := &Client{}
	if err := copier.Copy(transactionClient, c); err != nil {
		return err
	}

	// prepare cancelable context
	cctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// run callback with transaction client
	err := fn(cctx, transactionClient)
	if err != nil {
		cancel(err)
		return err
	}

	// apply changes
	*c = *transactionClient
	return nil
}

// --- client.PublicKey Management ---

func (c *Client) CreatePublicKey(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
	c.publicKeyIdCounter++
	keyParts := strings.Split(key, " ")
	if len(keyParts) < 2 {
		return client.PublicKey{}, errors.New("invalid key provided")
	}
	// algorithm, data := keyParts[0], strings.Join(slicest.SliceTo(keyParts, 1, len(keyParts)), " ")
	algorithm, data := keyParts[0], keyParts[1]
	publicKey := client.PublicKey{Id: c.publicKeyIdCounter, Algorithm: algorithm, Data: data, Comment: comment, Description: description, ExpiresAt: expiresAt}
	c.publicKeys[publicKey.Id] = publicKey

	_ = c.writeAuditLog("public_key.create", client.AuditLogDetails{{Key: "publicKey", Value: fmt.Sprintf("%#v", publicKey)}})
	return publicKey, nil
}

func (c *Client) GetPublicKey(ctx context.Context, id client.PublicKeyId) (client.PublicKey, error) {
	if publicKey, ok := c.publicKeys[id]; ok {
		return c.withAllAccounts(publicKey), nil
	}
	return client.PublicKey{}, fmt.Errorf("public key with id %v not found", id)
}

// withAllAccounts sets AllAccounts from the rules, as bunrewrite does.
func (c *Client) withAllAccounts(publicKey client.PublicKey) client.PublicKey {
	publicKey.AllAccounts = false
	for _, r := range c.rules {
		if r.PublicKeyId == publicKey.Id && r.AllAccounts() {
			publicKey.AllAccounts = true
		}
	}
	return publicKey
}

// accessData is what client.ResolveAccess works on.
func (c *Client) accessData() client.AccessData {
	return client.AccessData{slicest.MapValues(c.publicKeys), slicest.MapValues(c.links), slicest.MapValues(c.rules)}
}

func (c *Client) accountIds() []client.AccountId {
	return slices.Sorted(maps.Keys(c.accounts))
}

// account is the account id with its tags, as ResolveAccess wants it.
func (c *Client) account(id client.AccountId) client.Account {
	return client.Account{Id: id, Tags: c.accounts[id].Tags}
}

func (c *Client) GetPublicKeys(ctx context.Context, ids ...client.PublicKeyId) ([]client.PublicKey, error) {
	return slicest.MapX(ids, func(id client.PublicKeyId) (client.PublicKey, error) {
		return c.GetPublicKey(ctx, id)
	})
}

func (c *Client) ListPublicKeys(ctx context.Context) ([]client.PublicKey, error) {
	return slicest.Map(slicest.MapValues(c.publicKeys), c.withAllAccounts), nil
}

func (c *Client) ListPublicKeysLinkedToAccount(ctx context.Context, accountId client.AccountId, expired bool) ([]client.PublicKey, error) {
	access := client.ResolveAccess(c.accessData(), []client.Account{c.account(accountId)}, time.Now(), expired)
	return slicest.Map(access[accountId], func(a client.Access) client.PublicKey { return c.withAllAccounts(a.PublicKey) }), nil
}

func (c *Client) ListAccountAccess(ctx context.Context, accountId client.AccountId) ([]client.Access, error) {
	if _, ok := c.accounts[accountId]; !ok {
		return nil, fmt.Errorf("account with id %v not found", accountId)
	}
	return client.ResolveAccess(c.accessData(), []client.Account{c.account(accountId)}, time.Now(), false)[accountId], nil
}

func (c *Client) UpdateLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId, expiresAt time.Time) (client.Link, error) {
	key := linkKey{accountId, publicKeyId}
	if link, ok := c.links[key]; ok {
		link.ExpiresAt = expiresAt
		c.links[key] = link

		_ = c.writeAuditLog("link.update", client.AuditLogDetails{{Key: "link", Value: fmt.Sprintf("%#v", link)}})
		return link, nil
	}
	return client.Link{}, fmt.Errorf("link not found: account %v, public key %v", accountId, publicKeyId)
}

func (c *Client) UpdatePublicKey(ctx context.Context, id client.PublicKeyId, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
	if publicKey, ok := c.publicKeys[id]; ok {
		publicKey.Comment = comment
		publicKey.Description = description
		publicKey.ExpiresAt = expiresAt
		c.publicKeys[id] = publicKey

		_ = c.writeAuditLog("public_key.update", client.AuditLogDetails{{Key: "publicKey", Value: fmt.Sprintf("%#v", publicKey)}})
		return c.withAllAccounts(publicKey), nil
	}
	return client.PublicKey{}, fmt.Errorf("public key with id %v not found", id)
}

func (c *Client) DeletePublicKeys(ctx context.Context, ids ...client.PublicKeyId) error {
	for _, id := range ids {
		if _, ok := c.publicKeys[id]; !ok {
			return fmt.Errorf("public key with id %v not found", id)
		}
	}

	for _, id := range ids {
		maps.DeleteFunc(c.rules, func(_ client.RuleId, r client.Rule) bool { return r.PublicKeyId == id })
		delete(c.publicKeys, id)
		_ = c.writeAuditLog("public_key.delete", client.AuditLogDetails{{Key: "id", Value: fmt.Sprintf("%#v", id)}})
	}

	return nil
}

// --- Account Management ---

func (c *Client) CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	secret, err := newSecret(connectorKey, connectorSecret)
	if err != nil {
		return client.Account{}, err
	}

	c.accountIdCounter++
	account := client.Account{Id: c.accountIdCounter, Username: username, Host: host, Port: port, Description: description, Connector: connectorKey, ConnectorSecret: secret, IsActive: true}
	c.accounts[account.Id] = account

	_ = c.writeAuditLog("account.create", client.AuditLogDetails{{Key: "account", Value: auditAccount(account)}})
	return account, nil
}

func (c *Client) GetAccount(ctx context.Context, id client.AccountId) (client.Account, error) {
	if account, ok := c.accounts[id]; ok {
		return account, nil
	}
	return client.Account{}, fmt.Errorf("account with id %v not found", id)
}

func (c *Client) GetAccounts(ctx context.Context, ids ...client.AccountId) ([]client.Account, error) {
	return slicest.MapX(ids, func(id client.AccountId) (client.Account, error) {
		return c.GetAccount(ctx, id)
	})
}

func (c *Client) ListAccounts(ctx context.Context) ([]client.Account, error) {
	return slicest.MapValues(c.accounts), nil
}

func (c *Client) ListAccountsLinkedToPublicKey(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Account, error) {
	if _, err := c.GetPublicKey(ctx, publicKeyId); err != nil {
		return nil, err
	}
	access := client.ResolveAccess(c.accessData(), slicest.Map(c.accountIds(), c.account), time.Now(), expired)
	var accounts []client.Account
	for _, id := range c.accountIds() {
		if slices.ContainsFunc(access[id], func(a client.Access) bool { return a.PublicKey.Id == publicKeyId }) {
			accounts = append(accounts, c.accounts[id])
		}
	}
	return accounts, nil
}

func (c *Client) ListAccountsDirty(ctx context.Context) ([]client.Account, error) {
	return slicest.FilterX(slicest.MapValues(c.accounts), func(account client.Account) (bool, error) {
		if !account.IsActive {
			return false, nil
		}
		return c.IsAccountDirty(ctx, account)
	})
}

func (c *Client) SetAccountActive(ctx context.Context, id client.AccountId, active bool) (client.Account, error) {
	account, ok := c.accounts[id]
	if !ok {
		return client.Account{}, fmt.Errorf("account with id %v not found", id)
	}
	account.IsActive = active
	c.accounts[id] = account

	_ = c.writeAuditLog("account.set_active", client.AuditLogDetails{{Key: "account", Value: auditAccount(account)}, {Key: "active", Value: fmt.Sprint(active)}})
	return account, nil
}

func (c *Client) UpdateAccount(ctx context.Context, id client.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	secret, err := newSecret(connectorKey, connectorSecret)
	if err != nil {
		return client.Account{}, err
	}

	if account, ok := c.accounts[id]; ok {
		account.Username = username
		account.Host = host
		account.Port = port
		account.Description = description
		account.ConnectorSecret = secret
		c.accounts[id] = account

		_ = c.writeAuditLog("account.update", client.AuditLogDetails{{Key: "account", Value: auditAccount(account)}})
		return account, nil
	}
	return client.Account{}, fmt.Errorf("account with id %v not found", id)
}

func (c *Client) DeleteAccounts(ctx context.Context, ids ...client.AccountId) error {
	for _, id := range ids {
		if _, ok := c.accounts[id]; !ok {
			return fmt.Errorf("account with id %v not found", id)
		}
	}

	for _, id := range ids {
		maps.DeleteFunc(c.rules, func(_ client.RuleId, r client.Rule) bool { return r.AccountId == id })
		delete(c.accounts, id)
		_ = c.writeAuditLog("account.delete", client.AuditLogDetails{{Key: "id", Value: fmt.Sprintf("%#v", id)}})
	}

	return nil
}

func (c *Client) IsAccountDirty(ctx context.Context, account client.Account) (bool, error) {
	deployData, err := c.accountDeployData(ctx, account)
	if err != nil {
		return true, err
	}

	return c.accountDeployCache(account, deployData) != c.deployCaches[account.Id], nil
}

// --- client.Link Management ---

func (c *Client) CreateLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId, expiresAt time.Time) (client.Link, error) {
	key := linkKey{accountId, publicKeyId}
	if _, ok := c.links[key]; ok {
		return client.Link{}, i18n.NewError("errors.client.link_exists", accountId, publicKeyId)
	}
	link := client.Link{AccountId: accountId, PublicKeyId: publicKeyId, ExpiresAt: expiresAt}
	c.links[key] = link

	_ = c.writeAuditLog("link.create", client.AuditLogDetails{{Key: "link", Value: fmt.Sprintf("%#v", link)}})
	return link, nil
}

func (c *Client) GetLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId) (client.Link, error) {
	if link, ok := c.links[linkKey{accountId, publicKeyId}]; ok {
		return link, nil
	}
	return client.Link{}, fmt.Errorf("link not found: account %v, public key %v", accountId, publicKeyId)
}

// ListLinks implements [client.Client].
func (c *Client) ListLinks(ctx context.Context, expired bool) ([]client.Link, error) {
	now := time.Now()
	return slicest.Filter(slicest.MapValues(c.links), func(link client.Link) bool {
		return expired || link.ExpiresAt.IsZero() || now.Before(link.ExpiresAt)
	}), nil
}

func (c *Client) ListLinksForAccount(ctx context.Context, accountId client.AccountId, expired bool) ([]client.Link, error) {
	return slicest.Filter(slicest.MapValues(c.links), func(link client.Link) bool {
		return link.AccountId == accountId && (expired || link.ExpiresAt.IsZero() || time.Now().Before(link.ExpiresAt))
	}), nil
}

func (c *Client) ListLinksForPublicKey(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Link, error) {
	return slicest.Filter(slicest.MapValues(c.links), func(link client.Link) bool {
		return link.PublicKeyId == publicKeyId && (expired || link.ExpiresAt.IsZero() || time.Now().Before(link.ExpiresAt))
	}), nil
}

func (c *Client) DeleteLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId) error {
	key := linkKey{accountId, publicKeyId}
	if _, ok := c.links[key]; !ok {
		return fmt.Errorf("link not found: account %v, public key %v", accountId, publicKeyId)
	}

	delete(c.links, key)
	_ = c.writeAuditLog("link.delete", client.AuditLogDetails{{Key: "key", Value: fmt.Sprintf("%#v", key)}})

	return nil
}

func (c *Client) SetLinksForAccount(ctx context.Context, accountId client.AccountId, keys map[client.PublicKeyId]time.Time) error {
	return setLinks(ctx, c, keys,
		func(id client.PublicKeyId) linkKey { return linkKey{accountId, id} },
		func(k linkKey) (client.PublicKeyId, bool) { return k.publicKeyId, k.accountId == accountId })
}

func (c *Client) SetLinksForPublicKey(ctx context.Context, publicKeyId client.PublicKeyId, accounts map[client.AccountId]time.Time) error {
	return setLinks(ctx, c, accounts,
		func(id client.AccountId) linkKey { return linkKey{id, publicKeyId} },
		func(k linkKey) (client.AccountId, bool) { return k.accountId, k.publicKeyId == publicKeyId })
}

// linkKey names a link: the account and the public key it joins.
type linkKey struct {
	accountId   client.AccountId
	publicKeyId client.PublicKeyId
}

// setLinks makes want the links of one account or key through the single link
// calls in id order. key is the link to an id, mine the id of a link of the
// account or key.
func setLinks[ID cmp.Ordered](ctx context.Context, c *Client, want map[ID]time.Time, key func(ID) linkKey, mine func(linkKey) (ID, bool)) error {
	ids := map[ID]bool{}
	for k := range c.links {
		if id, ok := mine(k); ok {
			ids[id] = true
		}
	}
	for id := range want {
		ids[id] = true
	}
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		k := key(id)
		expiresAt, wanted := want[id]
		link, exists := c.links[k]
		var err error
		switch {
		case wanted && !exists:
			_, err = c.CreateLink(ctx, k.accountId, k.publicKeyId, expiresAt)
		case wanted && !link.ExpiresAt.Equal(expiresAt):
			_, err = c.UpdateLink(ctx, k.accountId, k.publicKeyId, expiresAt)
		case !wanted:
			err = c.DeleteLink(ctx, k.accountId, k.publicKeyId)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// --- Deploy & Verify ---

func (c *Client) DeployAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccount, accountId client.AccountId) error {
	return projectSingleAccount(accountId, progress, func(p chan<- client.ProgressAccounts) error {
		return c.DeployAccounts(ctx, userRequester, p, accountId)
	})
}

func (c *Client) DeployAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccounts, accountIds ...client.AccountId) error {
	accounts, err := c.GetAccounts(ctx, accountIds...)
	if err != nil {
		return err
	}

	deployDatas, err := slicest.MapX(accounts, func(a client.Account) (string, error) {
		return c.accountDeployData(ctx, a)
	})
	if err != nil {
		return err
	}

	deployProgress := client.DeployProgressAccounts{
		Accounts: slicest.ToMap(accounts, func(account client.Account) (client.AccountId, *client.ProgressAccountWithError) {
			return account.Id, &client.ProgressAccountWithError{Progress: 0, Status: i18n.Text("client.status.not_started")}
		}),
	}

	checkContextCanceled := func(accountId client.AccountId, deployProgress client.DeployProgressAccounts) bool {
		if ctx.Err() != nil {
			deployProgress.Accounts[accountId].Progress = 1
			if errors.Is(ctx.Err(), context.Canceled) {
				deployProgress.Accounts[accountId].Status = i18n.Text("client.status.canceled")
				deployProgress.Accounts[accountId].Err = errors.New("canceled")
			} else {
				deployProgress.Accounts[accountId].Status = i18n.Text("client.status.error")
				deployProgress.Accounts[accountId].Err = ctx.Err()
			}
			return true
		}
		return false
	}

accountLoop:
	for i, account := range accounts {
		if checkContextCanceled(account.Id, deployProgress) {
			continue accountLoop
		}

		deployProgress.Accounts[account.Id].Status = i18n.Text("client.status.deploying")
		progress <- deployProgress

		// simulate deplay
		for _i := range 5 {
			time.Sleep(time.Millisecond * 100)
			if checkContextCanceled(account.Id, deployProgress) {
				continue accountLoop
			}
			deployProgress.Accounts[account.Id].Progress = float64(_i+1) / 10
			progress <- deployProgress
		}

		// potential error i guess
		ok := true
		if !ok {
			deployProgress.Accounts[account.Id].Status = i18n.Text("client.status.error")
			deployProgress.Accounts[account.Id].Progress = 1
			deployProgress.Accounts[account.Id].Err = fmt.Errorf("some weird error on account with id %v", account.Id)
			progress <- deployProgress
			continue
		}

		// simulate deplay
		for _i := range 5 {
			time.Sleep(time.Millisecond * 100)
			if checkContextCanceled(account.Id, deployProgress) {
				continue accountLoop
			}
			deployProgress.Accounts[account.Id].Progress = float64(_i+6) / 10
			progress <- deployProgress
		}

		// simulate deploying data to remote
		c.remoteStates[account.Id] = c.accountDeployCache(account, deployDatas[i])

		_ = c.writeAuditLog("account.deploy", client.AuditLogDetails{{Key: "account", Value: fmt.Sprintf("%#v", account)}})

		// update accounts deploy cache
		c.deployCaches[account.Id] = c.remoteStates[account.Id]

		deployProgress.Accounts[account.Id].Status = i18n.Text("client.status.finished")
		deployProgress.Accounts[account.Id].Progress = 1
		progress <- deployProgress
	}
	progress <- deployProgress

	return nil
}

func (c *Client) VerifyAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccount, accountId client.AccountId) error {
	return projectSingleAccount(accountId, progress, func(p chan<- client.ProgressAccounts) error {
		return c.VerifyAccounts(ctx, userRequester, p, accountId)
	})
}

func (c *Client) VerifyAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccounts, accountIds ...client.AccountId) error {
	accounts, err := c.GetAccounts(ctx, accountIds...)
	if err != nil {
		return err
	}

	deployDatas, err := slicest.MapX(accounts, func(a client.Account) (string, error) {
		return c.accountDeployData(ctx, a)
	})
	if err != nil {
		return err
	}

	verifyProgress := client.VerifyProgressAccounts{
		Accounts: slicest.ToMap(accounts, func(account client.Account) (client.AccountId, *client.ProgressAccountWithError) {
			return account.Id, &client.ProgressAccountWithError{Progress: 0, Status: i18n.Text("client.status.not_started")}
		}),
	}

	checkContextCanceled := func(accountId client.AccountId, deployProgress client.DeployProgressAccounts) bool {
		if ctx.Err() != nil {
			deployProgress.Accounts[accountId].Progress = 1
			if errors.Is(ctx.Err(), context.Canceled) {
				deployProgress.Accounts[accountId].Status = i18n.Text("client.status.canceled")
				deployProgress.Accounts[accountId].Err = errors.New("canceled")
			} else {
				deployProgress.Accounts[accountId].Status = i18n.Text("client.status.error")
				deployProgress.Accounts[accountId].Err = ctx.Err()
			}
			return true
		}
		return false
	}

accountLoop:
	for i, account := range accounts {
		if checkContextCanceled(account.Id, verifyProgress) {
			continue accountLoop
		}

		verifyProgress.Accounts[account.Id].Status = i18n.Text("client.status.verifying")
		progress <- verifyProgress

		// simulate deplay
		for _i := range 5 {
			time.Sleep(time.Millisecond * 100)
			if checkContextCanceled(account.Id, verifyProgress) {
				continue accountLoop
			}
			verifyProgress.Accounts[account.Id].Progress = float64(_i+1) / 10
			progress <- verifyProgress
		}

		ok := true
		if !ok {
			verifyProgress.Accounts[account.Id].Status = i18n.Text("client.status.error")
			verifyProgress.Accounts[account.Id].Progress = 1
			verifyProgress.Accounts[account.Id].Err = fmt.Errorf("some weird error on account with id %v", account.Id)
			progress <- verifyProgress
			continue
		}

		// simulate deplay
		for _i := range 5 {
			time.Sleep(time.Millisecond * 100)
			if checkContextCanceled(account.Id, verifyProgress) {
				continue accountLoop
			}
			verifyProgress.Accounts[account.Id].Progress = float64(_i+6) / 10
			progress <- verifyProgress
		}

		// simulate getting remoteState from remote
		remoteState, hasState := c.remoteStates[account.Id]

		if !hasState || c.accountDeployCache(account, deployDatas[i]) != remoteState {
			// update accounts deploy cache to reflect remotes state
			c.deployCaches[account.Id] = c.remoteStates[account.Id]

			verifyProgress.Accounts[account.Id].Status = i18n.Text("client.status.error")
			verifyProgress.Accounts[account.Id].Err = errors.New("account is out of sync")
		} else {
			verifyProgress.Accounts[account.Id].Status = i18n.Text("client.status.finished")
		}

		_ = c.writeAuditLog("account.verify", client.AuditLogDetails{{Key: "account", Value: fmt.Sprintf("%#v", account)}})

		verifyProgress.Accounts[account.Id].Progress = 1
		progress <- verifyProgress
	}
	progress <- verifyProgress

	return nil
}

// projectSingleAccount runs a batch operation for one account and projects the
// aggregate progress down onto that account's single-account channel, returning
// its terminal error joined with any operation-level error. The caller owns progress.
func projectSingleAccount(accountId client.AccountId, progress chan<- client.ProgressAccount, run func(chan<- client.ProgressAccounts) error) error {
	accountsProgress := make(chan client.ProgressAccounts)
	var opErr error
	go func() {
		defer close(accountsProgress)
		opErr = run(accountsProgress)
	}()

	var accountErr error
	for dp := range accountsProgress {
		if pa := dp.Accounts[accountId]; pa != nil {
			accountErr = pa.Err
			progress <- pa.ProgressAccount
		}
	}

	return errors.Join(opErr, accountErr)
}

// --- Other ---

func (c *Client) ListAuditLogs(ctx context.Context, offset int, limit int) ([]client.AuditLog, error) {
	// newest-first, mirroring the bunrewrite impl (ORDER BY id DESC)
	logs := make([]client.AuditLog, len(c.auditLogs))
	for i, log := range c.auditLogs {
		logs[len(c.auditLogs)-1-i] = log
	}

	// skip offset entries from the front (newest), guarding bounds
	if offset > 0 {
		if offset >= len(logs) {
			return []client.AuditLog{}, nil
		}
		logs = logs[offset:]
	}

	// cap to limit
	if limit > 0 && limit < len(logs) {
		logs = logs[:limit]
	}

	return append([]client.AuditLog(nil), logs...), nil
}

func (c *Client) ListConnectorKeys(ctx context.Context) ([]string, error) {
	return connector.Keys(), nil
}

func (c *Client) ConnectorSecretFields(connectorKey string) ([]client.SecretField, error) {
	con, err := connector.Resolve(connectorKey)
	if err != nil {
		// An unchosen or unregistered connector has no fields, not an error.
		return nil, nil
	}

	return con.SecretFields(), nil
}

func (c *Client) NewBootstrapKey(ctx context.Context, connectorKey string) (client.BootstrapKey, error) {
	return client.BootstrapKey{}, errors.New("client.NewBootstrapKey not implemented")
}

func (c *Client) InspectHost(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, connectorKey string, host string, port int, username string, credentials *client.BootstrapCredentials) (client.HostInspection, error) {
	return client.HostInspection{}, errors.New("client.InspectHost not implemented")
}

func (c *Client) OnboardAccount(ctx context.Context, progress chan<- client.ProgressAccount, id client.OnboardingId, description string, tags []string, selectedKeys []int) (client.Account, error) {
	return client.Account{}, errors.New("client.OnboardAccount not implemented")
}

func (c *Client) CancelOnboarding(id client.OnboardingId) {}

func (c *Client) DecommissionAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DecommissionProgressAccount, id client.AccountId, force bool) error {
	if _, ok := c.accounts[id]; !ok {
		return fmt.Errorf("account with id %v not found", id)
	}

	progress <- client.ProgressAccount{Progress: 1, Status: i18n.Text("connector.status.done")}
	delete(c.accounts, id)

	_ = c.writeAuditLog("account.decommission", client.AuditLogDetails{{Key: "id", Value: fmt.Sprintf("%#v", id)}})
	return nil
}

func (c *Client) RotateAccountKey(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, keyType string) error {
	if _, ok := c.accounts[id]; !ok {
		return fmt.Errorf("account with id %v not found", id)
	}

	progress <- client.ProgressAccount{Progress: 1, Status: i18n.Text("connector.status.done")}
	_ = c.writeAuditLog("account.rotate_key", client.AuditLogDetails{{Key: "id", Value: fmt.Sprintf("%#v", id)}})
	return nil
}

// CreateAccountTransfer implements client.Client.
func (c *Client) CreateAccountTransfer(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, ttl time.Duration, w io.Writer) error {
	return errors.New("client.CreateAccountTransfer not implemented")
}

func (c *Client) ExportData(ctx context.Context, w io.Writer, opts client.ExportOptions) error {
	return errors.New("client.ExportData not implemented")
}

func (c *Client) ImportData(ctx context.Context, r io.Reader, full bool) error {
	return errors.New("client.ImportData not implemented")
}

func (c *Client) MaintainDatabase(ctx context.Context) error { return nil }
