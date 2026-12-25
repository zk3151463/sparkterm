package keychain

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"golang.org/x/crypto/chacha20poly1305"
)

type trackedSystem struct {
	*Memory
	reads, writes, deletes int
}

func (s *trackedSystem) Get(key string) ([]byte, error) {
	s.reads++
	return s.Memory.Get(key)
}
func (s *trackedSystem) Set(key string, value []byte) error {
	s.writes++
	return s.Memory.Set(key, value)
}
func (s *trackedSystem) Delete(key string) error {
	s.deletes++
	return s.Memory.Delete(key)
}

func openLockedTest(t *testing.T, o OpenOptions) *Keychain {
	t.Helper()
	k, err := OpenLocked(o)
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

func assertMissing(t *testing.T, k *Keychain, key string) {
	t.Helper()
	if _, err := k.Get(key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestStoreReadyWithAutomaticSystemKey(t *testing.T) {
	o := options(t)
	s := &trackedSystem{Memory: NewMemory()}
	o.System = s
	k := openLockedTest(t, o)
	if !k.Unlocked() {
		t.Fatal("store should be ready as soon as it opens")
	}
	assertMissing(t, k, "missing")
	if exists, err := k.Exists("missing"); exists || err != nil {
		t.Fatalf("empty store existence: %v %v", exists, err)
	}
	if err := k.Delete("missing"); err != nil {
		t.Fatal(err)
	}
	if err := k.DeleteCred("missing"); err != nil {
		t.Fatal(err)
	}
	if err := k.Apply(nil); err != nil {
		t.Fatal(err)
	}
	if err := k.Set("secret", []byte("value")); err != nil {
		t.Fatal(err)
	}
	mustGet(t, k, "secret", []byte("value"))
	sealed, err := k.Seal("test", []byte("value"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("value")) {
		t.Fatal("sealed data exposes plaintext")
	}
	if plain, err := k.Unseal("test", sealed, nil); err != nil || string(plain) != "value" {
		t.Fatalf("seal roundtrip: %q %v", plain, err)
	}
	if keys := s.Keys(); len(keys) != 1 || keys[0] != MasterKey {
		t.Fatalf("system keychain entries: %q", keys)
	}
	if got, err := s.Get(MasterKey); err != nil || len(got) != chacha20poly1305.KeySize {
		t.Fatalf("master key: %d %v", len(got), err)
	}
	second, err := OpenLocked(o)
	if err != nil {
		t.Fatalf("second copy could not open: %v", err)
	}
	defer second.Close()
	mustGet(t, second, "secret", []byte("value"))
}

func TestStoreFallsBackToLocalKeyFile(t *testing.T) {
	o := options(t)
	s := &trackedSystem{Memory: NewMemory()}
	s.Fail = ErrUnavailable
	o.System = s
	k := openLockedTest(t, o)
	if !k.Unlocked() {
		t.Fatal("store should be ready without the system keychain")
	}
	if err := k.Set("secret", []byte("value")); err != nil {
		t.Fatal(err)
	}
	mustGet(t, k, "secret", []byte("value"))
	if s.Memory.Len() != 0 {
		t.Fatalf("system entries written while unavailable: %q", s.Memory.Keys())
	}
	keyPath := filepath.Join(filepath.Dir(o.Path), keyFile)
	key, err := readKeyFile(keyPath)
	if err != nil || len(key) != chacha20poly1305.KeySize {
		t.Fatalf("local key file: %d %v", len(key), err)
	}
	reopened, err := OpenLocked(o)
	if err != nil {
		t.Fatalf("reopen with key file: %v", err)
	}
	defer reopened.Close()
	mustGet(t, reopened, "secret", []byte("value"))
}

func TestPlainStoreConcurrentAccess(t *testing.T) {
	o := options(t)
	k := openLockedTest(t, o)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if err := k.Unlock(); err != nil {
				t.Error(err)
			}
			if err := k.Set("secret", []byte("value")); err != nil {
				t.Error(err)
			}
			mustGet(t, k, "secret", []byte("value"))
		})
	}
	wg.Wait()
	if !k.Unlocked() {
		t.Fatal("store became locked")
	}
}

func TestInjectedBackendNeedsNoUnlock(t *testing.T) {
	k := New(NewMemory())
	if !k.Unlocked() || k.Unlock() != nil || k.TryUnlock() != nil {
		t.Fatal("injected store requires unlock")
	}
}

func TestKeyFileIsCreatedWhenSystemUnavailable(t *testing.T) {
	o := options(t)
	s := &trackedSystem{Memory: NewMemory()}
	s.Fail = ErrUnavailable
	o.System = s
	openLockedTest(t, o)
	st, err := os.Stat(filepath.Join(filepath.Dir(o.Path), keyFile))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		t.Fatalf("key file permissions: %v", st.Mode().Perm())
	}
}
