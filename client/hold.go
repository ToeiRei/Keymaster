// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

// releaseTimeout bounds telling the server that an editor closed.
const releaseTimeout = 10 * time.Second

// Hold reserves a record for an editor and reads it as it is now, since what
// a list shows may be older than someone's last change. The record stays
// reserved until release is called or ctx is done; release does not block.
func Hold[R any](ctx context.Context, c Client, record Record, read func(context.Context) (R, error)) (r R, release func(), err error) {
	id, err := c.LeaseRecord(ctx, record)
	if err != nil {
		return r, nil, err
	}
	held, stop := context.WithCancel(ctx)
	go keep(held, c, record, id)
	if r, err = read(ctx); err != nil {
		stop()
		return r, nil, err
	}
	return r, sync.OnceFunc(stop), nil
}

// keep renews the lease until ctx is done, then ends it. A lease lost while
// the machine slept is taken again if it is still free.
func keep(ctx context.Context, c Client, record Record, id LeaseId) {
	ticker := time.NewTicker(LeaseTTL / 3)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
			defer cancel()
			c.ReleaseLease(ctx, id)
			return
		case <-ticker.C:
			if err := c.RenewLease(ctx, id); errors.Is(err, ErrLeaseLost) {
				if again, err := c.LeaseRecord(ctx, record); err == nil {
					id = again
				}
			}
		}
	}
}

// HoldPublicKey is [Hold] for a public key.
func HoldPublicKey(ctx context.Context, c Client, id PublicKeyId) (PublicKey, func(), error) {
	return Hold(ctx, c, Record{PublicKeyRecord, int(id), ""}, func(ctx context.Context) (PublicKey, error) {
		return c.GetPublicKey(ctx, id)
	})
}

// HoldAccount is [Hold] for an account.
func HoldAccount(ctx context.Context, c Client, id AccountId) (Account, func(), error) {
	return Hold(ctx, c, Record{AccountRecord, int(id), ""}, func(ctx context.Context) (Account, error) {
		return c.GetAccount(ctx, id)
	})
}

// HoldTag is [Hold] for a tag.
func HoldTag(ctx context.Context, c Client, name string) (Tag, func(), error) {
	return Hold(ctx, c, Record{TagRecord, 0, name}, func(ctx context.Context) (Tag, error) {
		tags, err := c.ListTags(ctx)
		if err != nil {
			return Tag{}, err
		}
		if i := slices.IndexFunc(tags, func(t Tag) bool { return t.Name == name }); i >= 0 {
			return tags[i], nil
		}
		return Tag{}, i18n.NewError("errors.client.tag_not_found", name)
	})
}

// HoldRule is [Hold] for a rule.
func HoldRule(ctx context.Context, c Client, id RuleId) (Rule, func(), error) {
	return Hold(ctx, c, Record{RuleRecord, int(id), ""}, func(ctx context.Context) (Rule, error) {
		rules, err := c.ListRules(ctx, true)
		if err != nil {
			return Rule{}, err
		}
		if i := slices.IndexFunc(rules, func(r Rule) bool { return r.Id == id }); i >= 0 {
			return rules[i], nil
		}
		return Rule{}, i18n.NewError("errors.client.rule_not_found", id)
	})
}
