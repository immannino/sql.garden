package appstate

import (
	"errors"
	"strings"
	"testing"
)

// lockedSecrets is a credential store that stops answering, like a locked keychain.
type lockedSecrets struct {
	*MemSecrets
	locked bool
}

func (s *lockedSecrets) Get(id string) (string, error) {
	if s.locked {
		return "", errors.New("keychain is locked")
	}
	return s.MemSecrets.Get(id)
}

// Saving what was loaded while the store couldn't be read keeps the secret.
func TestUnreadableSecretsSurviveASave(t *testing.T) {
	secrets := &lockedSecrets{MemSecrets: NewMemSecrets()}
	p, err := Open(t.TempDir(), secrets)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	c, err := p.SaveConnection(Connection{Name: "prod", Type: "postgres", DSN: testDSN})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetSecretSetting(AISettingsKey, `{"apiKey":"sk-test","model":"a"}`); err != nil {
		t.Fatal(err)
	}

	secrets.locked = true
	got, err := p.GetConnection(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	got.Name = "renamed"
	if _, err := p.SaveConnection(got); err != nil {
		t.Fatal(err)
	}
	raw, err := p.SecretSetting(AISettingsKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetSecretSetting(AISettingsKey, strings.Replace(raw, `"a"`, `"b"`, 1)); err != nil {
		t.Fatal(err)
	}
	if !p.SettingUnreadable(AISettingsKey, "apiKey") || !p.DSNUnreadable(c.ID) {
		t.Fatal("secrets not reported as unreadable")
	}

	secrets.locked = false
	if got, _ = p.GetConnection(c.ID); got.DSN != testDSN || got.Name != "renamed" {
		t.Fatalf("connection = %+v", got)
	}
	if raw, _ = p.SecretSetting(AISettingsKey); !strings.Contains(raw, "sk-test") || !strings.Contains(raw, `"b"`) {
		t.Fatalf("setting = %s", raw)
	}

	// Readable and empty is a real removal.
	if err := p.SetSecretSetting(AISettingsKey, `{"apiKey":"","model":"b"}`); err != nil {
		t.Fatal(err)
	}
	if raw, _ = p.SecretSetting(AISettingsKey); strings.Contains(raw, "sk-test") {
		t.Fatalf("secret not removed: %s", raw)
	}
}
