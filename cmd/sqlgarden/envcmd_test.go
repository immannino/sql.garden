package main

import (
	"encoding/json"
	"strings"
	"testing"

	"sql.garden/internal/appstate"
)

func TestEnvCommands(t *testing.T) {
	secrets, open := useTestState(t)

	if code, stdout, _ := runCLI("env", "list"); code != 0 || !strings.Contains(stdout, "no environments") {
		t.Fatalf("empty list: %d %s", code, stdout)
	}

	// A plain value, and set creating the environment.
	if code, stdout, stderr := runCLI("env", "set", "prod", "WAREHOUSE_HOST", "db.prod.internal"); code != 0 || !strings.Contains(stdout, "WAREHOUSE_HOST = db.prod.internal") {
		t.Fatalf("set plain: %d %s %s", code, stdout, stderr)
	}
	// A name that looks secret is a secret: never an argument.
	if code, _, stderr := runCLI("env", "set", "prod", "WAREHOUSE_PASSWORD", "hunter2"); code != 2 || !strings.Contains(stderr, "is a secret") {
		t.Fatalf("secret as argument: %d %s", code, stderr)
	}
	// Without a terminal, a secret needs --from-env or --stdin.
	if code, _, stderr := runCLI("env", "set", "prod", "WAREHOUSE_PASSWORD"); code != 2 || !strings.Contains(stderr, "--from-env") {
		t.Fatalf("no secret source: %d %s", code, stderr)
	}
	t.Setenv("PW", "hunter2")
	if code, stdout, stderr := runCLI("env", "set", "prod", "WAREHOUSE_PASSWORD", "--from-env", "PW"); code != 0 || strings.Contains(stdout, "hunter2") {
		t.Fatalf("set secret: %d %s %s", code, stdout, stderr)
	}
	if !secrets.Has(appstate.EnvAccount("prod", "WAREHOUSE_PASSWORD")) {
		t.Fatal("secret not in the credential store")
	}
	// --secret for a name that doesn't look secret; --stdin.
	stdin = strings.NewReader("acct-42\n")
	if code, _, stderr := runCLI("env", "set", "prod", "ACCOUNT", "--secret", "--stdin"); code != 0 {
		t.Fatalf("set --secret --stdin: %d %s", code, stderr)
	}
	if v, _ := open().Variable("prod", "ACCOUNT"); v.Value != "acct-42" || !v.Secret {
		t.Fatalf("ACCOUNT: %+v", v)
	}
	if code, _, stderr := runCLI("env", "set", "prod", "1BAD", "x"); code != 2 || !strings.Contains(stderr, "variable names") {
		t.Fatalf("bad name: %d %s", code, stderr)
	}

	// show never prints a secret.
	code, stdout, _ := runCLI("env", "show", "prod")
	if code != 0 || strings.Contains(stdout, "hunter2") || strings.Contains(stdout, "acct-42") ||
		!strings.Contains(stdout, "WAREHOUSE_PASSWORD  (secret)") || !strings.Contains(stdout, "db.prod.internal") {
		t.Fatalf("show: %d\n%s", code, stdout)
	}
	if code, _, stderr := runCLI("env", "show"); code != 2 || !strings.Contains(stderr, "no environment is active") {
		t.Fatalf("show with none active: %d %s", code, stderr)
	}

	// use, list.
	runCLI("env", "create", "dev")
	if code, _, stderr := runCLI("env", "create", "dev"); code != 2 || !strings.Contains(stderr, "already exists") {
		t.Fatalf("create twice: %d %s", code, stderr)
	}
	if code, _, stderr := runCLI("env", "use", "staging"); code != 2 || !strings.Contains(stderr, "no such environment") {
		t.Fatalf("use missing: %d %s", code, stderr)
	}
	if code, _, _ := runCLI("env", "use", "prod"); code != 0 {
		t.Fatal("use prod")
	}
	code, stdout, _ = runCLI("env", "list")
	if code != 0 || !strings.Contains(stdout, "* prod") || !strings.Contains(stdout, "  dev") {
		t.Fatalf("list:\n%s", stdout)
	}
	_, stdout, _ = runCLI("env", "list", "--json")
	var rows []struct {
		Name      string
		Active    bool
		Variables int
	}
	if err := json.Unmarshal([]byte(stdout), &rows); err != nil || len(rows) != 2 || !rows[0].Active || rows[0].Variables != 3 {
		t.Fatalf("list --json: %v %s", err, stdout)
	}
	if code, stdout, _ := runCLI("env", "show"); code != 0 || !strings.Contains(stdout, "WAREHOUSE_HOST") {
		t.Fatalf("show active: %s", stdout)
	}
	runCLI("env", "use", "--none")
	if a, _ := open().ActiveEnvironment(); a != "" {
		t.Fatalf("still active: %q", a)
	}

	// unset and rm remove stored secrets.
	if code, _, _ := runCLI("env", "unset", "prod", "ACCOUNT"); code != 0 || secrets.Has(appstate.EnvAccount("prod", "ACCOUNT")) {
		t.Fatal("unset left the secret")
	}
	if code, _, stderr := runCLI("env", "unset", "prod", "ACCOUNT"); code != 2 || !strings.Contains(stderr, "no such variable") {
		t.Fatalf("unset twice: %d %s", code, stderr)
	}
	if code, _, _ := runCLI("env", "rm", "prod"); code != 0 || secrets.Has(appstate.EnvAccount("prod", "WAREHOUSE_PASSWORD")) {
		t.Fatal("rm left the secret")
	}
	if code, _, stderr := runCLI("env", "rm", "prod"); code != 2 || !strings.Contains(stderr, "no such environment") {
		t.Fatalf("rm twice: %d %s", code, stderr)
	}
}
