package keychain

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/chacha20poly1305"
)

func TestSetGetDelete(t *testing.T) {
	m := NewMemory()
	k := New(m)
	if _, err := k.Get("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := k.Set(Cred("h1", Password), []byte("secret")); err != nil {
		t.Fatal(err)
	}
	if value, err := k.Get(Cred("h1", Password)); err != nil || string(value) != "secret" {
		t.Fatalf("roundtrip: %q %v", value, err)
	}
	if !k.Has(Cred("h1", Password)) || k.Has(Cred("h1", PrivateKey)) {
		t.Fatal("Has")
	}
	if err := k.DeleteCred("h1"); err != nil {
		t.Fatal(err)
	}
	if err := k.Delete("missing"); err != nil {
		t.Fatal(err)
	}
	if m.Len() != 0 {
		t.Fatal("secret remains")
	}
	m.Fail = ErrUnavailable
	if err := k.Set("x", []byte("x")); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err := k.Exists("x"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestSystemErrorMapping(t *testing.T) {
	if !errors.Is(mapErr(errors.ErrUnsupported), ErrUnavailable) || mapErr(nil) != nil {
		t.Fatal("unsupported mapping")
	}
	for _, code := range []int{-128, -25293, -25308, -25291, -99999} {
		source := fmt.Errorf("native failure (OSStatus %d)", code)
		err := mapErr(source)
		var se *SystemError
		if !errors.As(err, &se) || se.Code != code || !errors.Is(err, source) {
			t.Fatalf("lost system error: %v", err)
		}
		if errors.Is(err, ErrUnavailable) != (code == -25291) {
			t.Fatalf("unavailable: %d", code)
		}
	}
	for _, message := range []string{"failure (OSStatus -128) extra", "failure OSStatus -128", "failure (OSStatus nope)"} {
		var se *SystemError
		if errors.As(mapErr(errors.New(message)), &se) {
			t.Fatalf("accepted non-suffix: %s", message)
		}
	}
}

func TestKeys(t *testing.T) {
	if Cred("c1", PrivateKey) != "cred/c1/key" || ProxyPassword("p1") != "proxy/p1/password" || ForwardPassword("f1") != "forward/f1/password" || AIKey("p1") != "ai/p1/apikey" || AIAgentEnv("codex", "API_KEY") != "ai/codex/env/API_KEY" {
		t.Fatal("keys changed")
	}
}

func options(t *testing.T) OpenOptions {
	t.Helper()
	dir := t.TempDir()
	return OpenOptions{Path: filepath.Join(dir, "data", "secrets.enc"), LockPath: filepath.Join(dir, "app", "secrets.lock"), Scope: "test.sparkterm", System: NewMemory()}
}
func openTest(t *testing.T, o OpenOptions) *Keychain {
	t.Helper()
	k, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := k.Close(); err != nil {
			t.Error(err)
		}
	})
	return k
}
func mustGet(t *testing.T, k *Keychain, key string, want []byte) {
	t.Helper()
	got, err := k.Get(key)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("value mismatch for %s: %v", key, err)
	}
}

func TestEncryptedRoundTrip(t *testing.T) {
	o := options(t)
	k := openTest(t, o)
	secret := []byte(strings.Repeat("large-private-key-", 1000))
	key := Cred("c", PrivateKey)
	if err := k.Set(key, secret); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(o.Path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(before, []byte(key)) || bytes.Contains(before, secret) || bytes.Contains(before, []byte(base64.StdEncoding.EncodeToString(secret))) {
		t.Fatal("encrypted store exposes the secret or its entry name")
	}
	if !bytes.HasPrefix(before, []byte(storeMagic)) {
		t.Fatal("store file is not in the encrypted format")
	}
	systemKeys := o.System.(*Memory).Keys()
	if len(systemKeys) != 1 || systemKeys[0] != MasterKey {
		t.Fatalf("system keychain entries: %q", systemKeys)
	}
	master, err := o.System.Get(MasterKey)
	if err != nil || len(master) != chacha20poly1305.KeySize {
		t.Fatalf("master key: %d %v", len(master), err)
	}
	if err := k.Set(key, secret); err != nil {
		t.Fatal(err)
	}
	mustGet(t, k, key, secret)
	got, _ := k.Get(key)
	got[0] ^= 1
	mustGet(t, k, key, secret)
	if err := k.Close(); err != nil {
		t.Fatal(err)
	}
	if err := k.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Get(key); !errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
	if err := k.Set(key, secret); !errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
	reopened := openTest(t, o)
	mustGet(t, reopened, key, secret)
	if err := reopened.DeleteCred("c"); err != nil {
		t.Fatal(err)
	}
	if ok, err := reopened.Exists(key); ok || err != nil {
		t.Fatal("deleted key", err)
	}
}

func TestOpenRejectsDamagedFile(t *testing.T) {
	for _, kind := range []string{"truncated", "tampered", "not-json"} {
		t.Run(kind, func(t *testing.T) {
			o := options(t)
			k := openTest(t, o)
			if err := k.Set("secret", []byte("value")); err != nil {
				t.Fatal(err)
			}
			k.Close()
			data, _ := os.ReadFile(o.Path)
			switch kind {
			case "truncated":
				data = data[:5]
			case "tampered":
				data = append(data, 'x')
			case "not-json":
				data = []byte("not json")
			}
			if err := os.WriteFile(o.Path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if got, err := Open(o); got != nil || !errors.Is(err, ErrCorrupt) {
				t.Fatalf("Open: %v %v", got, err)
			}
			after, _ := os.ReadFile(o.Path)
			if !bytes.Equal(after, data) {
				t.Fatal("existing store overwritten")
			}
		})
	}
}

func TestExistingEncryptedFileOpensAutomatically(t *testing.T) {
	o := options(t)
	dir := filepath.Dir(o.Path)
	master := make([]byte, chacha20poly1305.KeySize)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	o.System.(*Memory).Set(MasterKey, master)
	aad := append(append([]byte(storeMagic), storeVersion), []byte(o.Scope)...)
	aead, err := chacha20poly1305.NewX(master)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	_, _ = rand.Read(nonce)
	plain, _ := json.Marshal(map[string][]byte{"cred/1/password": []byte("old-secret")})
	sealed := append(append([]byte(storeMagic), storeVersion), nonce...)
	sealed = aead.Seal(sealed, nonce, plain, aad)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(o.Path, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	k := openTest(t, o)
	mustGet(t, k, "cred/1/password", []byte("old-secret"))
	sealedHistory, err := k.Seal("ai-history/v1", []byte("conversation"), []byte("host/1"))
	if err != nil {
		t.Fatal(err)
	}
	k2 := openTest(t, o)
	got, err := k2.Unseal("ai-history/v1", sealedHistory, []byte("host/1"))
	if err != nil || string(got) != "conversation" {
		t.Fatalf("seal key lost on reopen: %q %v", got, err)
	}
}

func TestPlaintextStoreMigratesToEncrypted(t *testing.T) {
	o := options(t)
	dir := filepath.Dir(o.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	plainPath := filepath.Join(dir, plainFile)
	plain := []byte(`{"cred/1/password":"b2xkLXNlY3JldA=="}`)
	if err := os.WriteFile(plainPath, plain, 0o600); err != nil {
		t.Fatal(err)
	}
	k := openTest(t, o)
	mustGet(t, k, "cred/1/password", []byte("old-secret"))
	if _, err := os.Stat(plainPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("plaintext store remains: %v", err)
	}
	sealed, err := os.ReadFile(o.Path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("old-secret")) || bytes.Contains(sealed, []byte("b2xkLXNlY3JldA==")) {
		t.Fatal("migrated store is not encrypted")
	}
	reopened := openTest(t, o)
	mustGet(t, reopened, "cred/1/password", []byte("old-secret"))
}
