//go:build linux || darwin

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

func takeLock(path string) (*os.File, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func timerWindow(ctx context.Context, timerNames []string) (time.Duration, error) {
	args := append([]string{"list-timers", "--all", "--output=json", "--"}, timerNames...)
	raw, err := exec.CommandContext(ctx, "/usr/bin/systemctl", args...).Output()
	if err != nil {
		return 0, err
	}
	var timers []struct {
		Unit string
		Next int64
	}
	if err := json.Unmarshal(raw, &timers); err != nil {
		return 0, err
	}
	remaining := time.Hour
	seen := make(map[string]bool)
	for _, timer := range timers {
		if timer.Next <= 0 || seen[timer.Unit] {
			return 0, errors.New("timer deadline unavailable")
		}
		seen[timer.Unit] = true
		remaining = min(remaining, time.Until(time.UnixMicro(timer.Next)))
	}
	for _, name := range timerNames {
		if !seen[name] {
			return 0, errors.New("timer is not scheduled")
		}
	}
	return remaining, nil
}

type target struct{ user, host string }

type inventory map[target]string

func loadInventory(path string) (inventory, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows [][]*string
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, errors.New("approved SSH account list must be a JSON array")
	}
	allowed := make(inventory)
	for _, row := range rows {
		if len(row) != 3 || row[0] == nil || row[1] == nil || *row[0] == "" || *row[1] == "" {
			return nil, errors.New("invalid approved SSH account list")
		}
		path := ""
		if row[2] != nil {
			path = *row[2]
		}
		account := target{*row[0], *row[1]}
		if _, exists := allowed[account]; exists {
			return nil, fmt.Errorf("duplicate approved SSH account %s@%s", account.user, account.host)
		}
		allowed[account] = path
	}
	return allowed, nil
}

// Check under the same operation lock used by scheduled sync, audit and backup.
func (s *service) checkInventory(ctx context.Context, accountID client.AccountId) error {
	conn, err := sql.Open("sqlite", "file:"+s.database+"?mode=ro")
	if err != nil {
		return err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, `
		SELECT a.id,a.username,a.host,a.port,a.is_active,a.connector,
			COALESCE(json_extract(a.connector_secret,'$.hardening.profile'),''),
			COALESCE(json_extract(a.connector_cache,'$.known_host'),''),
			(SELECT COUNT(*) FROM account_tags t WHERE t.account_id=a.id
			  AND (t.tag LIKE 'authorized_keys_path:%' OR t.tag='authorized_keys_path')),
			COALESCE((SELECT MAX(t.tag) FROM account_tags t WHERE t.account_id=a.id
			  AND (t.tag LIKE 'authorized_keys_path:%' OR t.tag='authorized_keys_path')),'')
		FROM accounts a`)
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := make(map[target]bool)
	validTarget := accountID == 0
	for rows.Next() {
		var id client.AccountId
		var user, host, connector, hardening, pinned, tag string
		var port, count int
		var active bool
		if err := rows.Scan(&id, &user, &host, &port, &active, &connector, &hardening, &pinned, &count, &tag); err != nil {
			return err
		}
		t := target{user, host}
		path, allowed := s.allowed[t]
		expected := ""
		if path != "" {
			expected = "authorized_keys_path:" + path
		}
		if !allowed || !active || seen[t] || port != 22 || connector != "ssh" ||
			(hardening != "" && hardening != "sftp") || pinned == "" || count > 1 || tag != expected {
			return fmt.Errorf("approved account or SSH path check failed for %s@%s", user, host)
		}
		seen[t] = true
		validTarget = validTarget || id == accountID
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(seen) != len(s.allowed) || !validTarget {
		return errors.New("request does not match the approved SSH account list")
	}
	return nil
}

// Compare the resolver against the same explicit rule evaluation used by the runner.
func (s *service) verifyTargetKeys(ctx context.Context, c client.Client, id client.AccountId) error {
	conn, err := sql.Open("sqlite", "file:"+s.database+"?mode=ro")
	if err != nil {
		return err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, `
		SELECT DISTINCT p.algorithm,p.data
		FROM public_keys p JOIN rules r ON (r.public_key_id=p.id OR (
			r.public_key_id IS NULL AND (r.public_key_tag='' OR EXISTS
			 (SELECT 1 FROM public_key_tags t WHERE t.public_key_id=p.id AND t.tag=r.public_key_tag))))
		WHERE (r.account_id=? OR (r.account_id IS NULL AND
			(r.account_tag='' OR EXISTS
			 (SELECT 1 FROM account_tags t WHERE t.account_id=? AND t.tag=r.account_tag))))
		  AND (r.expires_at IS NULL OR julianday(r.expires_at)>julianday('now'))
		  AND (p.expires_at IS NULL OR julianday(p.expires_at)>julianday('now'))`, id, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	expected := make(map[[2]string]bool)
	for rows.Next() {
		var key [2]string
		if err := rows.Scan(&key[0], &key[1]); err != nil {
			return err
		}
		expected[key] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	actual, err := c.ListAccountKeys(ctx, id, false)
	if err != nil {
		return err
	}
	if len(actual) != len(expected) {
		return errors.New("effective key count differs from SQL rules")
	}
	for _, key := range actual {
		signature := [2]string{key.Algorithm, key.Data}
		if !expected[signature] {
			return errors.New("unexpected or duplicate effective key")
		}
		delete(expected, signature)
	}
	return nil
}
