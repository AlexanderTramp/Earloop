package desktop

import (
	"errors"
	"testing"

	"github.com/egoist/mygo"
)

type memorySecrets map[string][]byte

func (m memorySecrets) Get(name string) ([]byte, error) {
	if v, ok := m[name]; ok {
		return v, nil
	}
	return nil, mygo.ErrSecretNotFound
}
func (m memorySecrets) Set(name string, value []byte) error { m[name] = value; return nil }
func (m memorySecrets) Delete(name string) error            { delete(m, name); return nil }

func TestKeysMoveFromTheOldKeychainService(t *testing.T) {
	current, legacy := memorySecrets{}, memorySecrets{"ai-key-p": []byte("sk-old")}
	s := movingSecrets{current, legacy}
	got, err := s.Get("ai-key-p")
	if err != nil || string(got) != "sk-old" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if string(current["ai-key-p"]) != "sk-old" || len(legacy) != 0 {
		t.Fatalf("the key must move: current %v, legacy %v", current, legacy)
	}
	if _, err = s.Get("none"); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatalf("a missing key must stay missing: %v", err)
	}
	if err = s.Set("ai-key-q", []byte("new")); err != nil || len(legacy) != 0 || string(current["ai-key-q"]) != "new" {
		t.Fatalf("new keys go to the current service only: %v %v", current, legacy)
	}
	legacy["ai-key-q"] = []byte("stale")
	_ = s.Delete("ai-key-q")
	if _, ok := current["ai-key-q"]; ok || len(legacy) != 0 {
		t.Fatal("deleting must clear both services")
	}
}

// countingSecrets counts how often the keychain is asked.
type countingSecrets struct {
	memorySecrets
	gets int
}

func (c *countingSecrets) Get(name string) ([]byte, error) {
	c.gets++
	return c.memorySecrets.Get(name)
}

// TestKeychainIsAskedOncePerKey: the system asks the user each time a key is
// read, so a request per sentence must not read it per sentence.
func TestKeychainIsAskedOncePerKey(t *testing.T) {
	secrets := &countingSecrets{memorySecrets: memorySecrets{"ai-key-p": []byte("sk-1")}}
	a, _ := newProviderApp(t)
	a.secrets = secrets
	for range 5 {
		if got := a.providerKey("p"); got != "sk-1" {
			t.Fatalf("key = %q", got)
		}
	}
	if secrets.gets != 1 {
		t.Fatalf("the keychain was read %d times", secrets.gets)
	}
	a.storeKey("p", "sk-2")
	if got := a.providerKey("p"); got != "sk-2" || secrets.gets != 1 {
		t.Fatalf("a stored key replaces the remembered one: %q after %d reads", got, secrets.gets)
	}
	a.deleteProvider("p")
	if got := a.providerKey("p"); got != "" {
		t.Fatalf("a deleted key must be forgotten: %q", got)
	}
}
