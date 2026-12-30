// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/sshkey"
	"github.com/uptrace/bun"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/ssh"
)

// *[Core] implements [api.Gate]
var _ api.Gate = (*Core)(nil)

// Names of the server's settings.
const (
	identitySetting = "identity"
	passwordSetting = "password"
)

func modelToDevice(m db.DeviceModel) api.Device {
	d := api.Device{
		Id: api.DeviceId(m.ID), Name: m.Name, PublicKey: m.PublicKey, Added: time.Unix(m.CreatedAt, 0),
		LastAddress: m.LastAddress, Locked: m.FailedUnlocks >= api.MaxUnlockAttempts, Removed: !m.IsActive,
	}
	if m.LastSeenAt != 0 {
		d.LastSeen = time.Unix(m.LastSeenAt, 0)
	}
	if key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(m.PublicKey)); err == nil {
		d.Fingerprint = ssh.FingerprintSHA256(key)
	}
	return d
}

func deviceAudit(m db.DeviceModel) api.AuditLogDetails {
	return api.AuditLogDetails{{Key: "id", Value: strconv.Itoa(m.ID)}, {Key: "name", Value: m.Name}}
}

func getDevice(ctx context.Context, idb bun.IDB, id api.DeviceId) (db.DeviceModel, error) {
	m := db.DeviceModel{ID: int(id)}
	err := idb.NewSelect().Model(&m).WherePK().Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		err = i18n.NewError("errors.client.device_not_found", id)
	}
	return m, err
}

// ListDevices implements [api.Service].
func (c *Core) ListDevices(ctx context.Context) ([]api.Device, error) {
	var models []db.DeviceModel
	if err := c.bun.NewSelect().Model(&models).Order("id").Scan(ctx); err != nil {
		return nil, err
	}
	devices := make([]api.Device, len(models))
	for i, m := range models {
		devices[i] = modelToDevice(m)
	}
	slices.SortStableFunc(devices, func(a, b api.Device) int {
		if a.Removed != b.Removed {
			if b.Removed {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(b.Id, a.Id))
	})
	return devices, nil
}

// deviceTaken tells why m cannot be an active device next to the others.
func deviceTaken(ctx context.Context, idb bun.IDB, m db.DeviceModel) error {
	var others []db.DeviceModel
	if err := idb.NewSelect().Model(&others).Where("is_active = ?", true).Where("id <> ?", m.ID).Scan(ctx); err != nil {
		return err
	}
	for _, other := range others {
		if strings.EqualFold(other.Name, m.Name) {
			return i18n.NewError("errors.client.device_exists", other.Name)
		}
		if other.PublicKey == m.PublicKey {
			return i18n.NewError("errors.client.device_key_exists", other.Name)
		}
	}
	return nil
}

// AddDevice implements [api.Service].
func (c *Core) AddDevice(ctx context.Context, name string, publicKey string) (api.Device, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 64 || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return api.Device{}, i18n.NewError("errors.client.device_name")
	}
	algorithm, data, _, warning, err := sshkey.Parse(publicKey)
	if err != nil {
		return api.Device{}, err
	}
	if warning != nil {
		return api.Device{}, warning
	}
	if sshkey.Weak(algorithm, data) {
		return api.Device{}, i18n.NewError("errors.client.device_key_weak", algorithm)
	}
	m := db.DeviceModel{Name: name, PublicKey: algorithm + " " + data, IsActive: true, CreatedAt: time.Now().Unix()}
	err = c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := deviceTaken(ctx, tx, m); err != nil {
			return err
		}
		if _, err := tx.NewInsert().Model(&m).Exec(ctx); err != nil {
			return err
		}
		details := append(deviceAudit(m), api.AuditLogDetail{Key: "fingerprint", Value: modelToDevice(m).Fingerprint})
		return c.writeChange(ctx, tx, "device.create", details, watch{touched: touched{devices: []int{m.ID}}})
	})
	if err != nil {
		return api.Device{}, err
	}
	return modelToDevice(m), nil
}

// lockedByHand is more wrong passwords than anyone can give.
const lockedByHand = 1000

// LockDevice implements [api.Service].
func (c *Core) LockDevice(ctx context.Context, id api.DeviceId) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		m, err := getDevice(ctx, tx, id)
		if err != nil || !m.IsActive || m.FailedUnlocks >= lockedByHand {
			return err
		}
		if _, err := tx.NewUpdate().Model(&m).Set("failed_unlocks = ?", lockedByHand).WherePK().Exec(ctx); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, tx, "device.lock", deviceAudit(m))
	})
}

// UnlockDevice implements [api.Service].
func (c *Core) UnlockDevice(ctx context.Context, id api.DeviceId) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		m, err := getDevice(ctx, tx, id)
		if err != nil || m.FailedUnlocks == 0 {
			return err
		}
		if _, err := tx.NewUpdate().Model(&m).Set("failed_unlocks = 0").WherePK().Exec(ctx); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, tx, "device.unlock_by_hand", deviceAudit(m))
	})
}

// RemoveDevice implements [api.Service].
func (c *Core) RemoveDevice(ctx context.Context, id api.DeviceId) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		m, err := getDevice(ctx, tx, id)
		if err != nil || !m.IsActive {
			return err
		}
		watched, err := newWatch(ctx, tx, touched{devices: []int{m.ID}})
		if err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model(&m).Set("is_active = ?", false).WherePK().Exec(ctx); err != nil {
			return err
		}
		return c.writeChange(ctx, tx, "device.delete", deviceAudit(m), watched)
	})
}

// FindDevice implements [api.Gate].
func (c *Core) FindDevice(ctx context.Context, publicKey []byte) (api.Device, error) {
	key, err := ssh.ParsePublicKey(publicKey)
	if err != nil {
		return api.Device{}, api.ErrDeviceUnknown
	}
	var models []db.DeviceModel
	if err := c.bun.NewSelect().Model(&models).Where("is_active = ?", true).
		Where("public_key = ?", key.Type()+" "+base64.StdEncoding.EncodeToString(publicKey)).Limit(1).Scan(ctx); err != nil {
		return api.Device{}, err
	}
	if len(models) == 0 {
		return api.Device{}, api.ErrDeviceUnknown
	}
	d := modelToDevice(models[0])
	if d.Locked {
		return api.Device{}, api.ErrDeviceLocked
	}
	return d, nil
}

// DeviceSeen implements [api.Gate].
func (c *Core) DeviceSeen(ctx context.Context, id api.DeviceId, address string) error {
	_, err := c.bun.NewUpdate().Model((*db.DeviceModel)(nil)).Set("last_seen_at = ?", time.Now().Unix()).
		Set("last_address = ?", address).Where("id = ?", int(id)).Exec(ctx)
	return err
}

// setting reads a setting of the server, "" if there is none.
func setting(ctx context.Context, idb bun.IDB, name string) (string, error) {
	m := db.ServerSettingModel{Name: name}
	err := idb.NewSelect().Model(&m).WherePK().Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return m.Value, err
}

// putSetting stores a setting of the server; "" removes it.
func putSetting(ctx context.Context, idb bun.IDB, name, value string) error {
	if _, err := idb.NewDelete().Model((*db.ServerSettingModel)(nil)).Where("name = ?", name).Exec(ctx); err != nil || value == "" {
		return err
	}
	_, err := idb.NewInsert().Model(&db.ServerSettingModel{Name: name, Value: value}).Exec(ctx)
	return err
}

// ServerKey implements [api.Gate].
func (c *Core) ServerKey(ctx context.Context) (ed25519.PrivateKey, error) {
	var key ed25519.PrivateKey
	err := c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		stored, err := setting(ctx, tx, identitySetting)
		if err != nil {
			return err
		}
		if stored != "" {
			seed, err := base64.StdEncoding.DecodeString(stored)
			if err != nil || len(seed) != ed25519.SeedSize {
				return errors.New("the stored identity of the server is damaged")
			}
			key = ed25519.NewKeyFromSeed(seed)
			return nil
		}
		if _, key, err = ed25519.GenerateKey(rand.Reader); err != nil {
			return err
		}
		return putSetting(ctx, tx, identitySetting, base64.StdEncoding.EncodeToString(key.Seed()))
	})
	return key, err
}

// ServerFingerprint implements [api.Service].
func (c *Core) ServerFingerprint(ctx context.Context) (string, error) {
	key, err := c.ServerKey(ctx)
	if err != nil {
		return "", err
	}
	public, err := ssh.NewPublicKey(key.Public())
	if err != nil {
		return "", err
	}
	return ssh.FingerprintSHA256(public), nil
}

// --- Password ---

// The cost of a password hash: about 50 ms and 64 MiB.
const (
	argonTime    = 3
	argonMemory  = 64 << 10
	argonThreads = 1
	argonKey     = 32
)

// hashing lets one hash at a time use its memory.
var hashing sync.Mutex

func argon(password string, salt []byte, time, memory uint32, threads uint8, size uint32) []byte {
	hashing.Lock()
	defer hashing.Unlock()
	return argon2.IDKey([]byte(password), salt, time, memory, threads, size)
}

func hashPassword(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // never fails
	hash := argon(password, salt, argonTime, argonMemory, argonThreads, argonKey)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash))
}

func passwordMatches(password, hash string) (bool, error) {
	damaged := errors.New("the stored password hash is damaged")
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, damaged
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil || time == 0 || threads == 0 {
		return false, damaged
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, damaged
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, damaged
	}
	got := argon(password, salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// SetServerPassword implements [api.Service].
func (c *Core) SetServerPassword(ctx context.Context, password string) error {
	hash := ""
	if password != "" {
		if utf8.RuneCountInString(password) < api.MinServerPassword {
			return i18n.NewError("errors.client.password_short", api.MinServerPassword)
		}
		hash = hashPassword(password)
	}
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := putSetting(ctx, tx, passwordSetting, hash); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, tx, "server.password", api.AuditLogDetails{{Key: "active", Value: strconv.FormatBool(hash != "")}})
	})
}

// HasServerPassword implements [api.Gate].
func (c *Core) HasServerPassword(ctx context.Context) (bool, error) {
	hash, err := setting(ctx, c.bun, passwordSetting)
	return hash != "", err
}

// CheckServerPassword implements [api.Gate]. It counts the attempt before it
// looks at the password, so no crash and no race gives a free one.
func (c *Core) CheckServerPassword(ctx context.Context, id api.DeviceId, password string) error {
	ctx = context.WithoutCancel(ctx)
	var hash string
	var m db.DeviceModel
	err := c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		var err error
		if m, err = getDevice(ctx, tx, id); err != nil {
			return err
		}
		switch hash, err = setting(ctx, tx, passwordSetting); {
		case err != nil:
			return err
		case !m.IsActive:
			return api.ErrDeviceUnknown
		case hash == "":
			return api.ErrNoPassword
		case m.FailedUnlocks >= api.MaxUnlockAttempts:
			return api.ErrDeviceLocked
		}
		m.FailedUnlocks++
		// not the value read above: the device may have been locked since
		_, err = tx.NewUpdate().Model(&m).Set("failed_unlocks = failed_unlocks + 1").WherePK().Exec(ctx)
		return err
	})
	if err != nil {
		return err
	}
	ok, err := passwordMatches(password, hash)
	if err != nil {
		return err
	}
	if !ok {
		err := c.writeAuditLog(ctx, c.bun, "device.unlock_failed", append(deviceAudit(m),
			api.AuditLogDetail{Key: "attempt", Value: fmt.Sprintf("%d/%d", m.FailedUnlocks, api.MaxUnlockAttempts)}))
		if err == nil && m.FailedUnlocks >= api.MaxUnlockAttempts {
			err = api.ErrDeviceLocked
		}
		return cmp.Or(err, api.ErrPasswordWrong)
	}
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewUpdate().Model(&m).Set("failed_unlocks = 0").WherePK().Where("failed_unlocks < ?", lockedByHand).Exec(ctx); err != nil {
			return err
		}
		// locked by hand while the password was checked
		if m, err := getDevice(ctx, tx, id); err != nil || m.FailedUnlocks >= lockedByHand {
			return cmp.Or(err, api.ErrDeviceLocked)
		}
		return c.writeAuditLog(ctx, tx, "device.unlock", deviceAudit(m))
	})
}

// CheckAdminPassword implements [api.Gate].
func (c *Core) CheckAdminPassword(ctx context.Context, password string, again bool) error {
	if again {
		if err := c.verifyAdminPassword(ctx, password, "server.unlock_failed"); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, c.bun, "server.unlock", nil)
	}
	if err := c.VerifyAdminPassword(ctx, password); err != nil {
		return err
	}
	return c.adminLoggedIn(ctx, "password")
}

// VerifyAdminPassword checks the password for an already-authenticated admin
// action. It audits a wrong password, but does not record a login.
func (c *Core) VerifyAdminPassword(ctx context.Context, password string) error {
	return c.verifyAdminPassword(ctx, password, "server.login_failed")
}

func (c *Core) verifyAdminPassword(ctx context.Context, password, failed string) error {
	hash, err := setting(ctx, c.bun, passwordSetting)
	if err != nil {
		return err
	}
	if hash == "" {
		return api.ErrNoPassword
	}
	ok, err := passwordMatches(password, hash)
	if err != nil {
		return err
	}
	if !ok {
		return cmp.Or(c.writeAuditLog(context.WithoutCancel(ctx), c.bun, failed, nil), api.ErrPasswordWrong)
	}
	return nil
}

// AdminPasswordMark is another one after each change of the server password,
// even to the same one, and tells nothing about it.
func (c *Core) AdminPasswordMark(ctx context.Context) (string, error) {
	hash, err := setting(ctx, c.bun, passwordSetting)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte("admin passkeys\x00" + hash))
	return hex.EncodeToString(sum[:]), nil
}

// AdminLoggedIn implements [api.Gate].
func (c *Core) AdminLoggedIn(ctx context.Context) error {
	return c.adminLoggedIn(ctx, "link")
}

// AdminPasskeyLoggedIn records a verified passkey sign-in to the admin UI.
func (c *Core) AdminPasskeyLoggedIn(ctx context.Context) error {
	return c.adminLoggedIn(ctx, "passkey")
}

// AdminPasskeyLoginFailed records a refused passkey sign-in to the admin UI.
func (c *Core) AdminPasskeyLoginFailed(ctx context.Context) error {
	return c.writeAuditLog(ctx, c.bun, "server.passkey_login_failed", nil)
}

// AdminPasskeyChanged records a committed enrollment or removal.
func (c *Core) AdminPasskeyChanged(ctx context.Context, name string, added bool) error {
	action := "server.passkey_removed"
	if added {
		action = "server.passkey_added"
	}
	return c.writeAuditLog(ctx, c.bun, action, api.AuditLogDetails{{Key: "name", Value: name}})
}

// BackupTaken implements [api.Gate].
func (c *Core) BackupTaken(ctx context.Context) error {
	return c.writeAuditLog(ctx, c.bun, "server.backup", nil)
}

func (c *Core) adminLoggedIn(ctx context.Context, with string) error {
	return c.writeAuditLog(ctx, c.bun, "server.login", api.AuditLogDetails{{Key: "with", Value: with}})
}
