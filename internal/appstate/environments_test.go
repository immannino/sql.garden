package appstate

import (
	"errors"
	"strings"
	"testing"
)

func TestEnvironments(t *testing.T) {
	secrets := NewMemSecrets()
	p, err := Open(t.TempDir(), secrets)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	// Setting a variable creates the environment.
	if err := p.SetVariable("prod", Variable{Name: "WAREHOUSE_HOST", Value: "db.prod"}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetVariable("prod", Variable{Name: "WAREHOUSE_PASSWORD", Value: "s3cret", Secret: true}); err != nil {
		t.Fatal(err)
	}
	if err := p.CreateEnvironment("dev"); err != nil {
		t.Fatal(err)
	}
	if names, _ := p.Environments(); strings.Join(names, ",") != "prod,dev" {
		t.Fatalf("environments: %v", names)
	}

	// The secret is in the credential store, not state.db.
	if !secrets.Has(EnvAccount("prod", "WAREHOUSE_PASSWORD")) {
		t.Fatal("secret not in the credential store")
	}
	var column string
	p.db.QueryRow(`SELECT value FROM environment_vars WHERE name = 'WAREHOUSE_PASSWORD'`).Scan(&column)
	if column != "" {
		t.Fatalf("secret written to state.db: %q", column)
	}

	// Listing hides secrets unless revealed.
	vars, _ := p.Variables("prod", false)
	if len(vars) != 2 || vars[1].Name != "WAREHOUSE_PASSWORD" || vars[1].Value != "" || !vars[1].Secret {
		t.Fatalf("hidden: %+v", vars)
	}
	vars, _ = p.Variables("prod", true)
	if vars[1].Value != "s3cret" || vars[0].Value != "db.prod" {
		t.Fatalf("revealed: %+v", vars)
	}

	// Lookup: the environment first, then the process environment.
	t.Setenv("WAREHOUSE_HOST", "db.shell")
	t.Setenv("ONLY_IN_SHELL", "yes")
	if v, ok := p.Lookup("prod", "WAREHOUSE_HOST"); !ok || v != "db.prod" {
		t.Fatalf("lookup in prod: %q %v", v, ok)
	}
	if v, ok := p.Lookup("", "WAREHOUSE_HOST"); !ok || v != "db.shell" {
		t.Fatalf("lookup with none active: %q %v", v, ok)
	}
	if v, ok := p.Lookup("prod", "ONLY_IN_SHELL"); !ok || v != "yes" {
		t.Fatalf("fallback: %q %v", v, ok)
	}
	if _, ok := p.Lookup("dev", "NOPE_NOT_SET_ANYWHERE"); ok {
		t.Fatal("found a variable that isn't set")
	}

	// Making a secret plain removes it from the credential store.
	p.SetVariable("prod", Variable{Name: "WAREHOUSE_PASSWORD", Value: "plain"})
	if secrets.Has(EnvAccount("prod", "WAREHOUSE_PASSWORD")) {
		t.Fatal("old secret left in the credential store")
	}
	p.SetVariable("prod", Variable{Name: "WAREHOUSE_PASSWORD", Value: "s3cret", Secret: true})

	// Active environment.
	if err := p.SetActiveEnvironment("staging"); !errors.Is(err, ErrNoEnvironment) {
		t.Fatalf("activating a missing environment: %v", err)
	}
	p.SetActiveEnvironment("prod")
	if a, _ := p.ActiveEnvironment(); a != "prod" {
		t.Fatalf("active: %q", a)
	}

	// Unset, then delete: secrets go, and prod stops being active.
	if err := p.UnsetVariable("prod", "NOPE"); !errors.Is(err, ErrNoVariable) {
		t.Fatalf("unset missing: %v", err)
	}
	if err := p.DeleteEnvironment("prod"); err != nil {
		t.Fatal(err)
	}
	if secrets.Has(EnvAccount("prod", "WAREHOUSE_PASSWORD")) {
		t.Fatal("secret left after deleting the environment")
	}
	if a, _ := p.ActiveEnvironment(); a != "" {
		t.Fatalf("still active after delete: %q", a)
	}
	if _, err := p.Variables("prod", false); !errors.Is(err, ErrNoEnvironment) {
		t.Fatalf("variables of a deleted environment: %v", err)
	}
}

func TestEnvironmentSecretsWithoutCredentialStore(t *testing.T) {
	p, err := Open(t.TempDir(), NewMemSecrets().Failing())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.SetVariable("ci", Variable{Name: "TOKEN", Value: "t", Secret: true}); err != nil {
		t.Fatal(err)
	}
	if v, err := p.Variable("ci", "TOKEN"); err != nil || v.Value != "t" || !v.Secret {
		t.Fatalf("got %+v, %v", v, err)
	}
}

func TestEnvironmentSecretsMigrateLater(t *testing.T) {
	dir := t.TempDir()
	p, _ := Open(dir, NewMemSecrets().Failing())
	p.SetVariable("ci", Variable{Name: "TOKEN", Value: "t", Secret: true})
	p.Close()

	secrets := NewMemSecrets()
	p, _ = Open(dir, secrets)
	defer p.Close()
	if err := p.MigrateSecrets(); err != nil {
		t.Fatal(err)
	}
	if !secrets.Has(EnvAccount("ci", "TOKEN")) {
		t.Fatal("secret not moved to the credential store")
	}
	var column string
	p.db.QueryRow(`SELECT value FROM environment_vars WHERE name = 'TOKEN'`).Scan(&column)
	if v, _ := p.Variable("ci", "TOKEN"); column != "" || v.Value != "t" {
		t.Fatalf("after migrating: column %q, value %q", column, v.Value)
	}
}

func TestEnvironmentNames(t *testing.T) {
	for _, ok := range []string{"prod", "dev-eu", "staging.2", "Q4_2026"} {
		if ValidEnvironmentName(ok) != nil {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "-x", "has space", "a/b", strings.Repeat("x", 65)} {
		if ValidEnvironmentName(bad) == nil {
			t.Errorf("%q should be invalid", bad)
		}
	}
	if ValidVariableName("1X") == nil || ValidVariableName("A-B") == nil || ValidVariableName("PG_HOST") != nil {
		t.Error("variable name rules")
	}
	if !LooksSecret("warehouse_password") || !LooksSecret("API_TOKEN") || LooksSecret("WAREHOUSE_HOST") {
		t.Error("LooksSecret")
	}
}
