// Package tunnel reaches a Postgres server through the user's own ssh, so
// their ~/.ssh/config, agent, jump hosts and known_hosts apply and sql.garden
// holds no keys.
package tunnel

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// Command is the ssh program to run.
var Command = "ssh"

// A leading "-" would be read by ssh as an option.
var hostPattern = regexp.MustCompile(`^[A-Za-z0-9_\[][A-Za-z0-9_.\-@:\[\]]*$`)

// CheckHost says whether s can name an SSH host: an alias from ~/.ssh/config,
// a host name, or user@host.
func CheckHost(s string) error {
	if !hostPattern.MatchString(s) {
		return fmt.Errorf("%q isn't an SSH host: give a host from ~/.ssh/config or user@host", s)
	}
	return nil
}

// Target is where a connection string points, as seen from the SSH host.
func Target(dsn string) (host string, port uint16, err error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		// pgx's message can quote the connection string.
		return "", 0, errors.New("the connection string couldn't be read")
	}
	for _, f := range cfg.Fallbacks {
		if f.Host != cfg.Host || f.Port != cfg.Port {
			return "", 0, errors.New("an SSH tunnel needs a connection string with one host")
		}
	}
	if strings.HasPrefix(cfg.Host, "/") || !hostPattern.MatchString(cfg.Host) {
		return "", 0, errors.New("an SSH tunnel needs the database's host name in the connection string")
	}
	return cfg.Host, cfg.Port, nil
}

// Tunnel is a local port that leads to a database.
type Tunnel struct {
	Port uint16

	cmd  *exec.Cmd
	done chan struct{}
	once sync.Once
}

const startTimeout = 30 * time.Second

// Open forwards a free local port through sshHost to host:port. It never
// prompts: a key that needs a passphrase has to be in the agent.
func Open(sshHost, host string, port uint16) (*Tunnel, error) {
	if err := CheckHost(sshHost); err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	local := l.Addr().(*net.TCPAddr).Port
	l.Close()

	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	cmd := exec.Command(Command, "-N", "-T",
		"-o", "BatchMode=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ConnectTimeout=15",
		"-o", "ServerAliveInterval=15",
		// A shared connection would keep the forward open after this process.
		"-o", "ControlMaster=no", "-o", "ControlPath=none",
		"-L", fmt.Sprintf("127.0.0.1:%d:%s:%d", local, host, port),
		"--", sshHost)
	var said bytes.Buffer
	cmd.Stderr = &said
	cmd.WaitDelay = time.Second
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting ssh: %w", err)
	}
	t := &Tunnel{Port: uint16(local), cmd: cmd, done: make(chan struct{})}
	go func() {
		cmd.Wait() //nolint:errcheck // what it printed says why
		close(t.done)
	}()

	failed := func() (*Tunnel, error) {
		msg := strings.TrimSpace(said.String())
		if msg == "" {
			msg = "ssh stopped without saying why"
		}
		return nil, fmt.Errorf("SSH tunnel through %s: %s", sshHost, msg)
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(local))
	for deadline := time.Now().Add(startTimeout); time.Now().Before(deadline); {
		if c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
			c.Close()
			// Still running, so the port that answered is ssh's.
			select {
			case <-t.done:
				return failed()
			case <-time.After(150 * time.Millisecond):
				return t, nil
			}
		}
		select {
		case <-t.done:
			return failed()
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Close()
	return nil, fmt.Errorf("SSH tunnel through %s: not ready after %s", sshHost, startTimeout)
}

// Close stops ssh. It is safe on nil and to call twice.
func (t *Tunnel) Close() {
	if t == nil {
		return
	}
	t.once.Do(func() {
		t.cmd.Process.Kill() //nolint:errcheck // it may have exited
		<-t.done
	})
}

// Apply points cfg at the tunnel. TLS still checks the database's own name.
func (t *Tunnel) Apply(cfg *pgx.ConnConfig) {
	cfg.Host, cfg.Port = "127.0.0.1", t.Port
	for _, f := range cfg.Fallbacks {
		f.Host, f.Port = "127.0.0.1", t.Port
	}
}

// Keywords are what to add to a key=value connection string so libpq uses the
// tunnel: hostaddr says where to connect, host who to expect there. dsn is the
// original string; its password is repeated when it came from ~/.pgpass, which
// libpq would otherwise look up under the local port.
func (t *Tunnel) Keywords(dsn string) (string, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return "", errors.New("the connection string couldn't be read")
	}
	out := fmt.Sprintf(" host=%s hostaddr=127.0.0.1 port=%d", quote(cfg.Host), t.Port)
	if cfg.Password != "" {
		out += " password=" + quote(cfg.Password)
	}
	return out, nil
}

// quote writes a value as libpq's key=value strings expect.
func quote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
