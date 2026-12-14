// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package db holds the Bun ORM models and schema migrations owned by the
// bunrewrite client.
package db

import (
	"database/sql"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/uptrace/bun"
)

type AccountModel struct {
	bun.BaseModel `bun:"table:accounts"`

	ID                      int            `bun:"id,pk,autoincrement"`
	Username                string         `bun:"username"`
	Host                    string         `bun:"host"`
	Port                    int            `bun:"port"`
	Description             string         `bun:"description"`
	Serial                  int            `bun:"serial"`
	IsActive                bool           `bun:"is_active"`
	IsDirty                 bool           `bun:"is_dirty"`
	Connector               string         `bun:"connector"`
	ConnectorSecret         string         `bun:"connector_secret"`
	ConnectorSecretRollback sql.NullString `bun:"connector_secret_rollback"`
	ConnectorCache          string         `bun:"connector_cache"`

	Links []LinkModel `bun:"rel:has-many,join:id=account_id"`
}

type PublicKeyModel struct {
	bun.BaseModel `bun:"table:public_keys"`

	ID          int          `bun:"id,pk,autoincrement"`
	Algorithm   string       `bun:"algorithm"`
	Data        string       `bun:"data"`
	Comment     string       `bun:"comment"`
	Description string       `bun:"description"`
	ExpiresAt   sql.NullTime `bun:"expires_at"`

	Links []LinkModel `bun:"rel:has-many,join:id=public_key_id"`
}

// PublicKeyTagModel is one tag of a public key.
type PublicKeyTagModel struct {
	bun.BaseModel `bun:"table:public_key_tags"`

	PublicKeyId int    `bun:"public_key_id,pk"`
	Tag         string `bun:"tag,pk"`
}

// AccountTagModel is one tag of an account.
type AccountTagModel struct {
	bun.BaseModel `bun:"table:account_tags"`

	AccountId int    `bun:"account_id,pk"`
	Tag       string `bun:"tag,pk"`
}

// RuleModel gives keys to accounts; see [client.Rule]. Unset ids are NULL,
// unset tags empty.
type RuleModel struct {
	bun.BaseModel `bun:"table:rules"`

	ID           int           `bun:"id,pk,autoincrement"`
	PublicKeyId  sql.NullInt64 `bun:"public_key_id"`
	PublicKeyTag string        `bun:"public_key_tag"`
	AccountId    sql.NullInt64 `bun:"account_id"`
	AccountTag   string        `bun:"account_tag"`
	ExpiresAt    sql.NullTime  `bun:"expires_at"`
}

// TagModel holds the metadata of a tag; a tag needs none to exist.
type TagModel struct {
	bun.BaseModel `bun:"table:tags"`

	Name        string `bun:"name,pk"`
	Color       string `bun:"color"`
	Description string `bun:"description"`
}

type LinkModel struct {
	bun.BaseModel `bun:"table:links"`

	AccountId   int          `bun:"account_id,pk"`
	PublicKeyId int          `bun:"public_key_id,pk"`
	ExpiresAt   sql.NullTime `bun:"expires_at"`

	Account   *AccountModel   `bun:"rel:belongs-to,join:account_id=id"`
	PublicKey *PublicKeyModel `bun:"rel:belongs-to,join:public_key_id=id"`
}

type AuditLogModel struct {
	bun.BaseModel `bun:"table:audit_log"`

	ID         int                    `bun:"id,pk,autoincrement"`
	Timestamp  time.Time              `bun:"timestamp"`
	Username   string                 `bun:"username"`
	Hostname   sql.NullString         `bun:"hostname"`
	ClientImpl sql.NullString         `bun:"client_impl"`
	Referrer   sql.NullString         `bun:"referrer"`
	Action     string                 `bun:"action"`
	Details    client.AuditLogDetails `bun:"details,type:text"`
}
