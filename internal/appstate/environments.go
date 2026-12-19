package appstate

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
)

// Environments are named sets of variables (dev, staging, prod…). The active
// one resolves the { env: NAME } references in a workspace's connections.yml,
// so the same workspace connects to dev or prod depending on which is active.
// Secret values live in the credential store (EnvAccount), like connection
// strings; other values stay in state.db.

// ActiveEnvironmentKey is the setting holding the active environment's name.
const ActiveEnvironmentKey = "active_environment"

// Variable is one variable of an environment. Value is empty for a secret
// unless it was read with reveal.
type Variable struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
}

// EnvAccount names the credential-store entry for a secret variable.
func EnvAccount(env, name string) string { return "env:" + env + "/" + name }

var (
	envNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	varNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

	ErrNoEnvironment = errors.New("no such environment")
	ErrNoVariable    = errors.New("no such variable")
)

// ValidEnvironmentName reports whether name can name an environment: letters,
// digits, '.', '_' and '-', starting with a letter or digit.
func ValidEnvironmentName(name string) error {
	if !envNameRE.MatchString(name) {
		return fmt.Errorf("environment names use letters, digits, '.', '_' and '-' (got %q)", name)
	}
	return nil
}

// ValidVariableName reports whether name can name a variable: the rules of
// shell environment variables (letters, digits and '_', not starting with a digit).
func ValidVariableName(name string) error {
	if !varNameRE.MatchString(name) {
		return fmt.Errorf("variable names use letters, digits and '_', and don't start with a digit (got %q)", name)
	}
	return nil
}

// LooksSecret reports whether a variable name suggests a secret value
// (PASSWORD, TOKEN, SECRET, KEY, …), so it's stored as one by default.
func LooksSecret(name string) bool {
	n := strings.ToUpper(name)
	for _, w := range []string{"PASS", "PWD", "SECRET", "TOKEN", "KEY", "CREDENTIAL", "DSN", "PRIVATE"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

func migrateEnvironments(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS environments (
			name       TEXT PRIMARY KEY,
			created_at INTEGER NOT NULL DEFAULT (strftime('%s','now'))
		);
		CREATE TABLE IF NOT EXISTS environment_vars (
			env        TEXT NOT NULL,
			name       TEXT NOT NULL,
			value      TEXT NOT NULL DEFAULT '',
			secret     INTEGER NOT NULL DEFAULT 0,
			in_keyring INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (env, name)
		);
	`)
	return err
}

// Environments lists the environments' names, oldest first.
func (p *DB) Environments() ([]string, error) {
	rows, err := p.db.Query(`SELECT name FROM environments ORDER BY created_at, rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// HasEnvironment reports whether an environment exists.
func (p *DB) HasEnvironment(name string) (bool, error) {
	var n int
	err := p.db.QueryRow(`SELECT count(*) FROM environments WHERE name = ?`, name).Scan(&n)
	return n > 0, err
}

// CreateEnvironment adds an empty environment. Creating one that exists is
// not an error.
func (p *DB) CreateEnvironment(name string) error {
	if err := ValidEnvironmentName(name); err != nil {
		return err
	}
	_, err := p.db.Exec(`INSERT OR IGNORE INTO environments (name) VALUES (?)`, name)
	return err
}

// DeleteEnvironment removes an environment, its variables and their stored
// secrets. If it was active, no environment is active afterwards.
func (p *DB) DeleteEnvironment(name string) error {
	ok, err := p.HasEnvironment(name)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w %q", ErrNoEnvironment, name)
	}
	rows, err := p.db.Query(`SELECT name FROM environment_vars WHERE env = ? AND in_keyring = 1`, name)
	if err != nil {
		return err
	}
	var secrets []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		secrets = append(secrets, v)
	}
	rows.Close()

	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM environment_vars WHERE env = ?`, name); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM environments WHERE name = ?`, name); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM settings WHERE key = ? AND value = ?`, ActiveEnvironmentKey, name); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, v := range secrets {
		p.deleteEnvSecret(name, v)
	}
	return nil
}

// Variables lists an environment's variables by name. Secret values are
// read from the credential store only with reveal; otherwise they're empty.
func (p *DB) Variables(env string, reveal bool) ([]Variable, error) {
	ok, err := p.HasEnvironment(env)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w %q", ErrNoEnvironment, env)
	}
	rows, err := p.db.Query(`SELECT name, value, secret, in_keyring FROM environment_vars WHERE env = ? ORDER BY name`, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var vars []Variable
	for rows.Next() {
		var v Variable
		var secret, inKeyring int
		if err := rows.Scan(&v.Name, &v.Value, &secret, &inKeyring); err != nil {
			return nil, err
		}
		v.Secret = secret != 0
		if v.Secret && !reveal {
			v.Value = ""
		} else if inKeyring != 0 {
			v.Value = p.readEnvSecret(env, v.Name)
		}
		vars = append(vars, v)
	}
	return vars, rows.Err()
}

// Variable returns one variable, with its value (secrets included).
func (p *DB) Variable(env, name string) (Variable, error) {
	var v Variable
	var secret, inKeyring int
	err := p.db.QueryRow(`SELECT name, value, secret, in_keyring FROM environment_vars WHERE env = ? AND name = ?`, env, name).
		Scan(&v.Name, &v.Value, &secret, &inKeyring)
	if err == sql.ErrNoRows {
		return Variable{}, fmt.Errorf("%w %s in %s", ErrNoVariable, name, env)
	}
	if err != nil {
		return Variable{}, err
	}
	v.Secret = secret != 0
	if inKeyring != 0 {
		v.Value = p.readEnvSecret(env, name)
	}
	return v, nil
}

// SetVariable sets a variable, creating the environment if needed. A secret
// value goes to the credential store (or stays in state.db when there is
// none, as connection strings do).
func (p *DB) SetVariable(env string, v Variable) error {
	if err := ValidVariableName(v.Name); err != nil {
		return err
	}
	if err := p.CreateEnvironment(env); err != nil {
		return err
	}
	column, inKeyring := v.Value, 0
	if v.Secret && p.secrets != nil {
		if err := p.secrets.Set(EnvAccount(env, v.Name), v.Value); err != nil {
			p.warnKeyring(err)
		} else {
			column, inKeyring = "", 1
		}
	}
	if inKeyring == 0 {
		// A secret that was stored before, now plain or unstorable: drop it.
		p.deleteEnvSecret(env, v.Name)
	}
	_, err := p.db.Exec(
		`INSERT OR REPLACE INTO environment_vars (env, name, value, secret, in_keyring) VALUES (?, ?, ?, ?, ?)`,
		env, v.Name, column, boolToInt(v.Secret), inKeyring)
	return err
}

// UnsetVariable removes a variable and its stored secret.
func (p *DB) UnsetVariable(env, name string) error {
	res, err := p.db.Exec(`DELETE FROM environment_vars WHERE env = ? AND name = ?`, env, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w %s in %s", ErrNoVariable, name, env)
	}
	p.deleteEnvSecret(env, name)
	return nil
}

// ActiveEnvironment returns the active environment's name, or "" for none.
func (p *DB) ActiveEnvironment() (string, error) {
	name, err := p.Setting(ActiveEnvironmentKey)
	if err != nil || name == "" {
		return "", err
	}
	if ok, err := p.HasEnvironment(name); err != nil || !ok {
		return "", err // deleted behind our back
	}
	return name, nil
}

// SetActiveEnvironment makes an environment active; "" makes none active.
func (p *DB) SetActiveEnvironment(name string) error {
	if name != "" {
		ok, err := p.HasEnvironment(name)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w %q", ErrNoEnvironment, name)
		}
	}
	return p.SetSetting(ActiveEnvironmentKey, name)
}

// Lookup resolves a variable the way { env: NAME } references are resolved:
// from the environment env (if not ""), then from this process's environment.
func (p *DB) Lookup(env, name string) (string, bool) {
	if env != "" {
		if v, err := p.Variable(env, name); err == nil {
			return v.Value, true
		}
	}
	return os.LookupEnv(name)
}

func (p *DB) readEnvSecret(env, name string) string {
	if p.secrets == nil {
		return ""
	}
	s, err := p.secrets.Get(EnvAccount(env, name))
	if err != nil {
		log.Printf("sql.garden: environment %s: reading %s from the credential store: %v", env, name, err)
		return ""
	}
	return s
}

func (p *DB) deleteEnvSecret(env, name string) {
	if p.secrets == nil {
		return
	}
	if err := p.secrets.Delete(EnvAccount(env, name)); err != nil {
		log.Printf("sql.garden: environment %s: removing %s from the credential store: %v", env, name, err)
	}
}
