package tunnel

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestCheckHost(t *testing.T) {
	for _, ok := range []string{"bastion", "me@jump.example.com", "10.0.0.1", "[::1]"} {
		if err := CheckHost(ok); err != nil {
			t.Error(err)
		}
	}
	for _, bad := range []string{"", "-oProxyCommand=sh", "a b", "host;rm", "$(x)"} {
		if CheckHost(bad) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestTarget(t *testing.T) {
	for _, dsn := range []string{"postgres://u:p@db.internal:6000/x", "host=db.internal port=6000 user=u"} {
		if host, port, err := Target(dsn); err != nil || host != "db.internal" || port != 6000 {
			t.Errorf("%s: %s %d %v", dsn, host, port, err)
		}
	}
	for _, dsn := range []string{"host=/var/run/postgresql", "host=a,b port=5432"} {
		if _, _, err := Target(dsn); err == nil {
			t.Errorf("%s was accepted", dsn)
		}
	}
}

func TestPointingAtTheTunnelKeepsTheDatabasesName(t *testing.T) {
	const dsn = "postgres://u:pa%27ss@db.internal/x?sslmode=verify-full"
	tun := &Tunnel{Port: 1234}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	tun.Apply(cfg)
	if cfg.Host != "127.0.0.1" || cfg.Port != 1234 || cfg.TLSConfig.ServerName != "db.internal" {
		t.Fatalf("%s:%d, checking %q", cfg.Host, cfg.Port, cfg.TLSConfig.ServerName)
	}
	kw, err := tun.Keywords(dsn)
	if err != nil || kw != ` host='db.internal' hostaddr=127.0.0.1 port=1234 password='pa\'ss'` {
		t.Fatalf("%q %v", kw, err)
	}
}

func TestOpenReportsWhatSSHSaid(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	script := filepath.Join(t.TempDir(), "ssh")
	os.WriteFile(script, []byte("#!/bin/sh\necho 'Permission denied (publickey).' >&2\nexit 255\n"), 0o755)
	defer func(old string) { Command = old }(Command)
	Command = script
	if _, err := Open("bastion", "db", 5432); err == nil || !strings.Contains(err.Error(), "Permission denied") {
		t.Fatalf("err = %v", err)
	}
}
