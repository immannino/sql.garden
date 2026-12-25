package appstate

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/zalando/go-keyring"
)

// Connection strings can carry passwords and cloud keys, so they live in the
// OS credential store (macOS Keychain, Windows Credential Manager, Linux
// Secret Service), keyed by connection ID. saved_connections keeps only a
// marker (dsn_in_keyring = 1, dsn = '').
//
// When no credential store is usable (a headless Linux box, a sandboxed
// test HOME) the string stays in SQLite as before, so connections keep
// working; the failure is logged once.

const KeyringService = "sql.garden"

// settings key recording that state.db was rewritten once to drop old plain-text strings.
const secretsScrubbedKey = "connection_secrets_scrubbed_v1"

// Secrets is the credential-store surface the app uses; tests swap in a map.
// Keys are account names (KeyringAccount, SettingAccount).
type Secrets interface {
	Set(id, secret string) error
	Get(id string) (string, error)
	Delete(id string) error
}

var ErrSecretNotFound = errors.New("secret not found")

// OSKeyring stores secrets under one credential-store service name.
type OSKeyring struct{ service string }

func KeyringAccount(id string) string { return "connection:" + id }

// SettingAccount names the credential-store entry for one secret field of a JSON setting.
func SettingAccount(key, field string) string { return "setting:" + key + "." + field }

func (k OSKeyring) Set(id, secret string) error {
	return keyring.Set(k.service, id, secret)
}

func (k OSKeyring) Get(id string) (string, error) {
	s, err := keyring.Get(k.service, id)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrSecretNotFound
	}
	return s, err
}

func (k OSKeyring) Delete(id string) error {
	err := keyring.Delete(k.service, id)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// addColumnIfMissing adds a column to an existing table (SQLite has no
// ADD COLUMN IF NOT EXISTS).
func addColumnIfMissing(db *sql.DB, table, column, decl string) error {
	rows, err := db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid     int
			name    string
			typ     string
			notnull int
			dflt    sql.NullString
			pk      int
		)
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	_, err = db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, decl))
	return err
}

// storeDSN puts the DSN in the credential store when it can. It returns the
// value to write to the dsn column and the dsn_in_keyring flag.
func (p *DB) storeDSN(id, dsn string) (string, int) {
	if dsn == "" || p.secrets == nil {
		return dsn, 0
	}
	if err := p.secrets.Set(KeyringAccount(id), dsn); err != nil {
		p.warnKeyring(err)
		return dsn, 0
	}
	return "", 1
}

// loadDSN returns the DSN for a row, reading the credential store when the
// row says it lives there.
func (p *DB) loadDSN(id, column string, inKeyring int) string {
	if inKeyring == 0 {
		return column
	}
	if p.secrets == nil {
		return ""
	}
	s, err := p.secrets.Get(KeyringAccount(id))
	if err != nil {
		log.Printf("sql.garden: connection %s: reading its connection string from the credential store: %v", id, err)
		return ""
	}
	return s
}

func (p *DB) warnKeyring(err error) {
	if p.keyringWarned {
		return
	}
	p.keyringWarned = true
	log.Printf("sql.garden: OS credential store unavailable (%v); connection strings stay in state.db", err)
}

// unreadable reports that a secret may exist but can't be read now, such as
// when the credential store is locked.
func (p *DB) unreadable(account string) bool {
	if p.secrets == nil {
		return true
	}
	_, err := p.secrets.Get(account)
	return err != nil && !errors.Is(err, ErrSecretNotFound)
}

// DSNUnreadable reports that a connection's string is in the credential store
// and can't be read, so the empty one it loads with mustn't be saved over it.
func (p *DB) DSNUnreadable(id string) bool {
	var inKeyring int
	err := p.db.QueryRow(`SELECT dsn_in_keyring FROM saved_connections WHERE id = ?`, id).Scan(&inKeyring)
	return err == nil && inKeyring != 0 && p.unreadable(KeyringAccount(id))
}

// SettingUnreadable is DSNUnreadable for one secret field of a setting.
func (p *DB) SettingUnreadable(key, field string) bool {
	raw, err := p.Setting(key)
	var m map[string]any
	if err != nil || json.Unmarshal([]byte(raw), &m) != nil {
		return false
	}
	v, _ := m[field].(string)
	return v == keyringMarker && p.unreadable(SettingAccount(key, field))
}

// MigrateSecrets moves connection strings and secret settings still stored
// in plain text into the credential store, then rewrites the database file
// so the old values don't linger in free pages. The app runs it at launch;
// the CLI doesn't, so a command never waits on a credential-store prompt for
// entries it wasn't asked to touch.
func (p *DB) MigrateSecrets() error {
	if p.secrets == nil {
		return nil
	}
	rows, err := p.db.Query(`SELECT id, dsn FROM saved_connections WHERE dsn_in_keyring = 0 AND dsn IS NOT NULL AND dsn != ''`)
	if err != nil {
		return err
	}
	type pending struct{ id, dsn string }
	var todo []pending
	for rows.Next() {
		var r pending
		if err := rows.Scan(&r.id, &r.dsn); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// Older versions stored connection strings in plain text without
	// secure_delete, so deleted connections can still sit in free pages.
	// Rewrite the file once, whether or not anything moves now.
	scrubbed, err := p.Setting(secretsScrubbedKey)
	if err != nil {
		return err
	}

	moved := 0
	for key, fields := range secretSettingFields {
		n, err := p.migrateSecretSetting(key, fields)
		if err != nil {
			return err
		}
		moved += n
	}
	n, err := p.migrateEnvSecrets()
	if err != nil {
		return err
	}
	moved += n
	for _, r := range todo {
		if err := p.secrets.Set(KeyringAccount(r.id), r.dsn); err != nil {
			p.warnKeyring(err)
			return nil // leave the rest in place; try again next launch
		}
		if _, err := p.db.Exec(`UPDATE saved_connections SET dsn = '', dsn_in_keyring = 1 WHERE id = ?`, r.id); err != nil {
			return err
		}
		moved++
	}
	if moved > 0 || scrubbed == "" {
		if _, err := p.db.Exec(`VACUUM`); err != nil {
			return fmt.Errorf("compacting state db after moving connection strings: %w", err)
		}
		if err := p.SetSetting(secretsScrubbedKey, "1"); err != nil {
			return err
		}
	}
	if moved > 0 {
		log.Printf("sql.garden: moved %d secret(s) into the OS credential store", moved)
	}
	return nil
}

// migrateEnvSecrets moves secret environment variables that were kept in
// state.db (no credential store at the time) into the credential store.
func (p *DB) migrateEnvSecrets() (int, error) {
	rows, err := p.db.Query(`SELECT env, name, value FROM environment_vars WHERE secret = 1 AND in_keyring = 0 AND value != ''`)
	if err != nil {
		return 0, err
	}
	type pending struct{ env, name, value string }
	var todo []pending
	for rows.Next() {
		var r pending
		if err := rows.Scan(&r.env, &r.name, &r.value); err != nil {
			rows.Close()
			return 0, err
		}
		todo = append(todo, r)
	}
	rows.Close()
	moved := 0
	for _, r := range todo {
		if err := p.secrets.Set(EnvAccount(r.env, r.name), r.value); err != nil {
			p.warnKeyring(err)
			return moved, nil
		}
		if _, err := p.db.Exec(`UPDATE environment_vars SET value = '', in_keyring = 1 WHERE env = ? AND name = ?`, r.env, r.name); err != nil {
			return moved, err
		}
		moved++
	}
	return moved, nil
}

// ── Secret fields inside JSON settings ───────────────────────────────────────

// secretSettingFields lists, per settings key, the JSON fields that hold
// secrets. Only these go to the credential store; the rest of the setting
// (region, model, prompt, …) stays in SQLite.
var secretSettingFields = map[string][]string{
	S3CredentialsKey: {"key", "secret"},
	AISettingsKey:    {"apiKey"},
}

// keyringMarker replaces a secret field's value in SQLite once the value lives
// in the credential store.
const keyringMarker = "@keyring"

// saveSecretSetting stores a JSON setting, moving its secret fields to the
// credential store when it can.
func (p *DB) SetSecretSetting(key, raw string) error {
	sealed, err := p.sealSettingFields(key, raw)
	if err != nil {
		return err
	}
	return p.SetSetting(key, sealed)
}

// getSecretSetting returns a JSON setting with its secret fields filled back in.
func (p *DB) SecretSetting(key string) (string, error) {
	raw, err := p.Setting(key)
	if err != nil || raw == "" {
		return raw, err
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return raw, nil
	}
	changed := false
	for _, f := range secretSettingFields[key] {
		if v, _ := m[f].(string); v == keyringMarker {
			got := ""
			if p.secrets != nil {
				if s, err := p.secrets.Get(SettingAccount(key, f)); err == nil {
					got = s
				} else {
					log.Printf("sql.garden: setting %s.%s: reading it from the credential store: %v", key, f, err)
				}
			}
			m[f] = got
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	out, err := json.Marshal(m)
	return string(out), err
}

func (p *DB) sealSettingFields(key, raw string) (string, error) {
	fields := secretSettingFields[key]
	var m map[string]any
	if len(fields) == 0 || json.Unmarshal([]byte(raw), &m) != nil {
		return raw, nil
	}
	for _, f := range fields {
		v, _ := m[f].(string)
		if v == keyringMarker {
			continue
		}
		if v == "" && p.SettingUnreadable(key, f) {
			m[f] = keyringMarker // empty because it couldn't be read
			continue
		}
		if v == "" || p.secrets == nil {
			if p.secrets != nil {
				_ = p.secrets.Delete(SettingAccount(key, f))
			}
			continue
		}
		if err := p.secrets.Set(SettingAccount(key, f), v); err != nil {
			p.warnKeyring(err)
			continue // keep it in SQLite
		}
		m[f] = keyringMarker
	}
	out, err := json.Marshal(m)
	return string(out), err
}

// migrateSecretSetting seals the secret fields of a setting written by an
// older version. It returns 1 if anything moved.
func (p *DB) migrateSecretSetting(key string, fields []string) (int, error) {
	raw, err := p.Setting(key)
	if err != nil || raw == "" {
		return 0, err
	}
	sealed, err := p.sealSettingFields(key, raw)
	if err != nil || sealed == raw {
		return 0, err
	}
	// Re-marshalling reorders keys even when nothing was sealed; only count real moves.
	var before, after map[string]any
	_ = json.Unmarshal([]byte(raw), &before)
	_ = json.Unmarshal([]byte(sealed), &after)
	moved := false
	for _, f := range fields {
		if before[f] != after[f] {
			moved = true
		}
	}
	if !moved {
		return 0, nil
	}
	return 1, p.SetSetting(key, sealed)
}

// NewOSKeyring returns the OS credential store the app uses.
func NewOSKeyring() OSKeyring { return OSKeyring{service: KeyringService} }
