package main

import (
	"os"
	"strings"
	"testing"

	"sql.garden/internal/tunnel/tunneltest"
)

func TestSSHHostOnConnections(t *testing.T) {
	useTestState(t)
	t.Setenv("PG_DSN", pgDSN)
	add := []string{"connection", "add", "Far", "--type", "postgres", "--from-env", "PG_DSN", "--ssh-host"}
	if code, _, stderr := runCLI(append(add, "-oProxyCommand=true")...); code == exitOK {
		t.Fatalf("an ssh option was accepted as a host: %s", stderr)
	}
	if code, _, stderr := runCLI(append(add, "bastion")...); code != exitOK {
		t.Fatal(stderr)
	}
	if _, stdout, _ := runCLI("connection", "list"); !strings.Contains(stdout, "(via bastion)") {
		t.Fatalf("list: %s", stdout)
	}
	if code, _, stderr := runCLI("connection", "set", "far", "--ssh-host", ""); code != exitOK {
		t.Fatal(stderr)
	}
	if _, stdout, _ := runCLI("connection", "list"); strings.Contains(stdout, "via") {
		t.Fatalf("still tunnelled: %s", stdout)
	}
}

// Set SQG_TEST_POSTGRES to a throwaway database to run this.
func TestRunOnThroughSSH(t *testing.T) {
	if os.Getenv("SQG_TEST_POSTGRES") == "" {
		t.Skip("SQG_TEST_POSTGRES isn't set")
	}
	host := tunneltest.SSH(t)
	useTestState(t)
	if code, _, stderr := runCLI("connection", "add", "Far", "--type", "postgres", "--from-env", "SQG_TEST_POSTGRES", "--ssh-host", host); code != exitOK {
		t.Fatal(stderr)
	}
	code, stdout, stderr := runCLI("run", "--on", "far", "-f", "csv", "-e", "SELECT 41 + 1 AS n")
	if code != exitOK || !strings.Contains(stdout, "42") {
		t.Fatalf("%d %s%s", code, stdout, stderr)
	}
}
