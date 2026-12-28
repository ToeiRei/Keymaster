//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/browserview"
	"github.com/toeirei/keymaster/v2/i18n"
)

type liveClient struct {
	*snapshotClient
	origin string
	http   *http.Client
	mu     sync.Mutex
	loaded time.Time
}

func (c *liveClient) refresh(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.loaded) < time.Second {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+"/api/v1/snapshot", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return apiError(resp)
	}
	var snapshot browserview.Snapshot
	if err := json.NewDecoder(resp.Body).Decode(&snapshot); err != nil {
		return err
	}
	c.snapshotClient = newSnapshotClient(snapshot)
	c.loaded = time.Now()
	return nil
}

func (c *liveClient) ListAccounts(ctx context.Context) ([]client.Account, error) {
	if err := c.refresh(ctx); err != nil {
		return nil, err
	}
	return c.snapshotClient.ListAccounts(ctx)
}
func (c *liveClient) ListPublicKeys(ctx context.Context) ([]client.PublicKey, error) {
	if err := c.refresh(ctx); err != nil {
		return nil, err
	}
	return c.snapshotClient.ListPublicKeys(ctx)
}

func (c *liveClient) operation(ctx context.Context, op browserview.Operation) (browserview.Result, error) {
	var result browserview.Result
	data, err := json.Marshal(op)
	if err != nil {
		return result, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+"/api/v1/operations", bytes.NewReader(data))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return result, apiError(resp)
	}
	c.mu.Lock()
	c.loaded = time.Time{}
	c.mu.Unlock()
	err = json.NewDecoder(resp.Body).Decode(&result)
	return result, err
}

func apiError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return errors.New(strings.TrimSpace(string(body)))
}

func (c *liveClient) AddWebKey(ctx context.Context, key client.NewPublicKey) (client.PublicKey, error) {
	result, err := c.operation(ctx, browserview.Operation{Action: "key.add", Key: key})
	return result.Key, err
}
func (c *liveClient) EditWebKey(ctx context.Context, id client.PublicKeyId, key client.NewPublicKey) (client.PublicKey, error) {
	result, err := c.operation(ctx, browserview.Operation{Action: "key.edit", KeyID: id, Key: key})
	return result.Key, err
}
func (c *liveClient) DeletePublicKeys(ctx context.Context, ids ...client.PublicKeyId) error {
	_, err := c.operation(ctx, browserview.Operation{Action: "key.delete", KeyIDs: ids})
	return err
}
func (c *liveClient) CreateRule(ctx context.Context, rule client.Rule) (client.Rule, error) {
	result, err := c.operation(ctx, browserview.Operation{Action: "rule.add", Rule: rule})
	return result.Rule, err
}
func (c *liveClient) UpdateRule(ctx context.Context, id client.RuleId, expiry time.Time) (client.Rule, error) {
	result, err := c.operation(ctx, browserview.Operation{Action: "rule.edit", RuleID: id, ExpiresAt: expiry})
	return result.Rule, err
}
func (c *liveClient) DeleteWebRules(ctx context.Context, ids []client.RuleId) error {
	_, err := c.operation(ctx, browserview.Operation{Action: "rule.delete", RuleIDs: ids})
	return err
}

func (c *liveClient) target(ctx context.Context, action string, progress chan<- client.ProgressAccounts, ids []client.AccountId) error {
	if len(ids) != 1 {
		return errors.New("Select exactly one approved account")
	}
	id := ids[0]
	progress <- client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{
		id: {ProgressAccount: client.ProgressAccount{Progress: 0.2, Status: i18n.RawText("Waiting for Keymaster")}},
	}}
	_, err := c.operation(ctx, browserview.Operation{Action: action, AccountID: id})
	status := "Finished"
	if err != nil {
		status = err.Error()
	}
	progress <- client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{
		id: {ProgressAccount: client.ProgressAccount{Progress: 1, Status: i18n.RawText(status)}, Err: err},
	}}
	return err
}
func (c *liveClient) DeployAccounts(ctx context.Context, _ client.UserRequester, p chan<- client.DeployProgressAccounts, ids ...client.AccountId) error {
	return c.target(ctx, "deploy", p, ids)
}
func (c *liveClient) VerifyAccounts(ctx context.Context, _ client.UserRequester, p chan<- client.VerifyProgressAccounts, ids ...client.AccountId) error {
	return c.target(ctx, "audit", p, ids)
}

func (c *liveClient) AccountHostInfo(ctx context.Context, id client.AccountId) ([]client.HostInfo, error) {
	if err := c.refresh(ctx); err != nil {
		return nil, err
	}
	for _, health := range c.view.Health {
		if health.Account != id {
			continue
		}
		var info []client.HostInfo
		if health.Server != "" {
			info = append(info, client.HostInfo{Label: i18n.RawText("SSH server"), Value: i18n.RawText(strings.TrimSpace(health.Server + " " + health.Version))})
		}
		if !health.LastContact.IsZero() {
			info = append(info, client.HostInfo{Label: i18n.RawText("Last successful contact"), Value: i18n.RawText(health.LastContact.Local().Format("2006-01-02 15:04:05"))})
		}
		return info, nil
	}
	return nil, nil
}

// Check every explicit sidebar selection, even if the page already has
// cached data or the passive activity heartbeat was recently sent.
func (c *liveClient) checkNavigation(ctx context.Context) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+"/api/v1/session/activity", strings.NewReader("{}"))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(req)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusNoContent:
		return true, nil
	case http.StatusUnauthorized:
		redirectToSignIn()
		return false, nil
	default:
		return false, apiError(response)
	}
}
