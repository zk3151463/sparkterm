package keychain

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func mustGetMissing(t *testing.T, k *Keychain, key string) {
	t.Helper()
	if _, err := k.Get(key); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestTwoCopiesShareEncryptedStore(t *testing.T) {
	o := options(t)
	a := openTest(t, o)
	b := openTest(t, o)
	if err := a.Set("cred/1/password", []byte("first")); err != nil {
		t.Fatal(err)
	}
	mustGet(t, b, "cred/1/password", []byte("first"))
	if err := b.Apply([]Change{
		{Key: "cred/1/password", Value: []byte("second")},
		{Key: "cred/1/passphrase", Value: []byte("phrase")},
		{Key: "cred/1/key", Delete: true},
	}); err != nil {
		t.Fatal(err)
	}
	mustGet(t, a, "cred/1/password", []byte("second"))
	mustGet(t, a, "cred/1/passphrase", []byte("phrase"))
	mustGetMissing(t, a, "cred/1/key")
	if err := a.Wipe(); err != nil {
		t.Fatal(err)
	}
	mustGetMissing(t, b, "cred/1/password")
}

func TestConcurrentWritesStayConsistent(t *testing.T) {
	o := options(t)
	k := openTest(t, o)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			key := "cred/" + string(rune('a'+i)) + "/password"
			for range 5 {
				if err := k.Set(key, []byte("value")); err != nil {
					t.Error(err)
					return
				}
				mustGet(t, k, key, []byte("value"))
			}
		})
	}
	wg.Wait()
	values, err := k.b.(*fileStore).load()
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 8 {
		t.Fatalf("lost writes: %d entries", len(values))
	}
}

func TestStaleCommitIsRejected(t *testing.T) {
	o := options(t)
	k := openTest(t, o)
	if err := k.Apply([]Change{{Key: "one", Value: []byte("old")}}); err != nil {
		t.Fatal(err)
	}
	b := k.b.(*fileStore)
	if err := b.commit(map[string][]byte{"one": []byte("new")}, []byte("stale")); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy, got %v", err)
	}
	mustGet(t, k, "one", []byte("old"))
}

func TestWipeRemovesLegacyFiles(t *testing.T) {
	o := options(t)
	k := openTest(t, o)
	if err := k.Set("secret", []byte("value")); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(filepath.Dir(o.Path), plainFile)
	if err := os.WriteFile(legacy, []byte(`{"secret":"dmFsdWU="}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := k.Wipe(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("legacy plaintext file left")
	}
	data, err := os.ReadFile(o.Path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("value")) {
		t.Fatal("secret left after wipe")
	}
	mustGetMissing(t, k, "secret")
}
