// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package db holds the Bun ORM models and schema migrations owned by the
// core.
package db

import (
	"database/sql"
	"time"

	"github.com/toeirei/keymaster/v2/api"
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
	// ContactFailures counts failed contacts with the host since the last
	// successful one, LastContactAt.
	ContactFailures     int          `bun:"contact_failures"`
	LastContactAt       sql.NullTime `bun:"last_contact_at"`
	LastFailureAt       sql.NullTime `bun:"last_failure_at"`
	LastFailureCategory string       `bun:"last_failure_category"`
}

type PublicKeyModel struct {
	bun.BaseModel `bun:"table:public_keys"`

	ID          int          `bun:"id,pk,autoincrement"`
	Algorithm   string       `bun:"algorithm"`
	Data        string       `bun:"data"`
	Comment     string       `bun:"comment"`
	Description string       `bun:"description"`
	ExpiresAt   sql.NullTime `bun:"expires_at"`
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

// RuleModel gives keys to accounts; see [api.Rule]. Unset ids are NULL,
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

type AuditLogModel struct {
	bun.BaseModel `bun:"table:audit_log"`

	ID         int                 `bun:"id,pk,autoincrement"`
	Timestamp  time.Time           `bun:"timestamp"`
	Username   string              `bun:"username"`
	Hostname   sql.NullString      `bun:"hostname"`
	ClientImpl sql.NullString      `bun:"client_impl"`
	Referrer   sql.NullString      `bun:"referrer"`
	Action     string              `bun:"action"`
	Details    api.AuditLogDetails `bun:"details,type:text"`
	// DeviceId is the paired device that made the change. Backups leave it
	// out: devices are not in them.
	DeviceId sql.NullInt64 `bun:"device_id" json:"-"`
}

// AuditChangeModel is a row an audit entry changed; see package core. The
// values are JSON objects by field, secrets included: never log or return
// them as they are.
type AuditChangeModel struct {
	bun.BaseModel `bun:"table:audit_changes"`

	ID        int            `bun:"id,pk,autoincrement"`
	AuditId   int            `bun:"audit_id"`
	CreatedAt int64          `bun:"created_at"`
	Kind      string         `bun:"kind"`
	Record    string         `bun:"record"`
	OnHost    bool           `bun:"on_host"`
	OldValues sql.NullString `bun:"old_values"`
	NewValues sql.NullString `bun:"new_values"`
}

// DeviceModel is a paired device; removed ones are inactive. Times are Unix
// seconds, 0 for never.
type DeviceModel struct {
	bun.BaseModel `bun:"table:devices"`

	ID            int    `bun:"id,pk,autoincrement"`
	Name          string `bun:"name"`
	PublicKey     string `bun:"public_key"`
	IsActive      bool   `bun:"is_active"`
	FailedUnlocks int    `bun:"failed_unlocks"`
	CreatedAt     int64  `bun:"created_at"`
	LastSeenAt    int64  `bun:"last_seen_at"`
	LastAddress   string `bun:"last_address"`
}

// ServerSettingModel is something the server keeps for itself: its identity
// key or the hash of its password.
type ServerSettingModel struct {
	bun.BaseModel `bun:"table:server_settings"`

	Name  string `bun:"name,pk"`
	Value string `bun:"value"`
}
