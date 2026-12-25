package keychain

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/chacha20poly1305"
)

const (
	// MasterKey is the system keychain entry holding the random data key.
	MasterKey = "master/v1"

	maxStoreSize = 64 << 20
	storeMagic   = "SPARKTERM-SECRETS\x00"
	storeVersion = byte(1)

	// keyFile is the automatic fallback when the system keychain cannot
	// hold the key; it is written beside the encrypted store.
	keyFile = "secrets.key"
	// plainFile is the short-lived unencrypted file from builds that
	// stored secrets as base64 JSON; it is encrypted and removed on open.
	plainFile = "secrets.json"

	sealKeyEntry = "internal/seal-key"
)

// OpenOptions separates the per-app lifetime lock from an overridden data
// path. Secrets are encrypted with a random master key that is obtained
// automatically from the system keychain, or from an automatically created
// local key file when that is unavailable: there is no password to enter.
type OpenOptions struct {
	Path     string
	LockPath string
	Scope    string
	// FallbackScopes are older AAD scopes tried when an existing file was
	// sealed by another build name of the same app (for example "SparkTerm"
	// for the packaged app and "SparkTerm Dev" for mygo dev).
	FallbackScopes []string
	System         Backend
	KDF            any
}

// fileStore keeps secrets in an encrypted file beside the app's other data.
// Its master key is managed transparently: stored in the system keychain
// when possible, otherwise in a random key file. Several copies of the app
// may hold the shared lifetime lock at once; writes refresh and decrypt the
// current ciphertext, then replace it atomically only when it is unchanged.
type fileStore struct {
	path      string
	keyPath   string
	plainPath string
	// aads are the additional authenticated data values to try, canonical
	// scope first; aad is the one that opened the current file.
	aads   [][]byte
	aad    []byte
	lock   *fileLock
	system Backend
	key    []byte
	// sealKey is the local key used by Seal/Unseal for AI history; it lives
	// encrypted inside the store under sealKeyEntry.
	sealKey []byte
}

// testAuthorizer is implemented only by injected test backends to simulate
// a locked store and system authorization. Production never implements it.
type testAuthorizer interface {
	TestUnlocked() bool
	TestAuthorize() error
}

func (b *fileStore) testLocked() bool {
	// The store opens automatically and has no locked state; the old
	// test-only authorization hooks are kept only so legacy test types compile.
	return false
}

// Open acquires the shared store lock and opens the encrypted file.
func Open(o OpenOptions) (*Keychain, error) { return OpenLocked(o) }

// OpenLocked acquires the shared store lock and opens the encrypted file.
// The master key is resolved automatically with no user interaction: a
// missing key for a fresh store is created, an existing store is decrypted
// before it is returned, and a failure never replaces existing ciphertext.
func OpenLocked(o OpenOptions) (_ *Keychain, err error) {
	if o.Path == "" || o.LockPath == "" || o.Scope == "" {
		return nil, &OpError{Op: "lock", Err: errors.New("missing persistent store options")}
	}
	lock, err := acquireSharedLock(o.LockPath)
	if err != nil {
		return nil, &OpError{Op: "lock", Err: err}
	}
	dir := filepath.Dir(o.Path)
	aads := make([][]byte, 0, 1+len(o.FallbackScopes))
	seen := map[string]bool{}
	for _, scope := range append([]string{o.Scope}, o.FallbackScopes...) {
		if scope == "" || seen[scope] {
			continue
		}
		seen[scope] = true
		aads = append(aads, append(append([]byte(storeMagic), storeVersion), []byte(scope)...))
	}
	b := &fileStore{
		path:      o.Path,
		keyPath:   filepath.Join(dir, keyFile),
		plainPath: filepath.Join(dir, plainFile),
		aads:      aads,
		lock:      lock,
		system:    o.System,
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, b.close())
		}
	}()
	if err := b.open(); err != nil {
		return nil, err
	}
	return New(b), nil
}

func (b *fileStore) open() error {
	for range 10 {
		data, err := readFile(b.path)
		if err == nil {
			key, aad, kerr := b.resolveKey(data)
			if kerr != nil {
				return kerr
			}
			b.key = key
			b.aad = aad
			b.sealKey = nil
			// The pointer file is stale once the encrypted store opens.
			_ = os.Remove(b.plainPath)
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return &OpError{Op: "file-read", Err: err}
		}
		values, plainExists, perr := readPlainFile(b.plainPath)
		if perr != nil {
			return &OpError{Op: "file-read", Err: perr}
		}
		key, aad, kerr := b.resolveKey(nil)
		if kerr != nil {
			return kerr
		}
		b.key = key
		b.aad = aad
		b.sealKey = nil
		if values == nil {
			values = map[string][]byte{}
		}
		if err := b.commit(values, nil); err != nil {
			clear(b.key)
			b.key = nil
			if errors.Is(err, ErrBusy) {
				continue
			}
			return err
		}
		if plainExists {
			_ = os.Remove(b.plainPath)
		}
		return nil
	}
	return &OpError{Op: "file-write", Err: ErrBusy}
}

// resolveKey picks the key and AAD that open data, or creates a key for a
// new store. Candidates from every configured system service and a local
// key file are tried against existing ciphertext so a key left in one
// location cannot shadow the one that actually encrypted the file.
func (b *fileStore) resolveKey(data []byte) ([]byte, []byte, error) {
	keys, sysErr := readSystemMasters(b.system)
	if fileKey, fileErr := readKeyFile(b.keyPath); fileErr == nil {
		keys = append(keys, fileKey)
	} else if errors.Is(fileErr, ErrMasterInvalid) {
		if sysErr == nil {
			sysErr = ErrMasterInvalid
		}
	} else if !errors.Is(fileErr, os.ErrNotExist) {
		clearKeys(keys)
		return nil, nil, &OpError{Op: "master-read", Err: fileErr}
	}

	if data != nil {
		for i, k := range keys {
			for _, aad := range b.aads {
				if _, derr := decryptStore(k, aad, data); derr == nil {
					for j, other := range keys {
						if j != i {
							clear(other)
						}
					}
					return k, append([]byte(nil), aad...), nil
				}
			}
		}
		hadKeys := len(keys) > 0
		clearKeys(keys)
		if !hadKeys {
			if sysErr != nil && !errors.Is(sysErr, ErrNotFound) {
				return nil, nil, &OpError{Op: "master-read", Err: errors.Join(ErrMasterMissing, sysErr)}
			}
			return nil, nil, &OpError{Op: "master-read", Err: ErrMasterMissing}
		}
		return nil, nil, &OpError{Op: "file-decrypt", Err: ErrCorrupt}
	}

	if len(keys) > 0 {
		chosen := keys[0]
		for _, other := range keys[1:] {
			clear(other)
		}
		return chosen, append([]byte(nil), b.aads[0]...), nil
	}
	if errors.Is(sysErr, ErrMasterInvalid) {
		return nil, nil, &OpError{Op: "master-read", Err: ErrMasterInvalid}
	}

	// Fresh store: create a random data key and store it automatically.
	key := make([]byte, chacha20poly1305.KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, nil, &OpError{Op: "master-write", Err: err}
	}
	if b.system != nil && !errors.Is(sysErr, ErrUnavailable) {
		if err := b.system.Set(MasterKey, key); err == nil {
			if got, verr := readPrimarySystemMaster(b.system); verr == nil {
				ok := len(got) == chacha20poly1305.KeySize && bytes.Equal(got, key)
				clear(got)
				if ok {
					return key, append([]byte(nil), b.aads[0]...), nil
				}
			}
		}
	}
	stored, err := ensureKeyFile(b.keyPath, key)
	clear(key)
	if err != nil {
		return nil, nil, &OpError{Op: "master-write", Err: err}
	}
	if len(stored) != chacha20poly1305.KeySize {
		clear(stored)
		return nil, nil, &OpError{Op: "master-write", Err: ErrMasterInvalid}
	}
	return stored, append([]byte(nil), b.aads[0]...), nil
}

// readSystemMasters returns every valid key the system keychain backend can
// offer for the master key, or one key from an injected test backend.
func readSystemMasters(system Backend) ([][]byte, error) {
	if system == nil {
		return nil, ErrUnavailable
	}
	if lister, ok := system.(interface {
		masterKeys(string) ([][]byte, error)
	}); ok {
		return lister.masterKeys(MasterKey)
	}
	value, err := readPrimarySystemMaster(system)
	if err != nil {
		return nil, err
	}
	if len(value) != chacha20poly1305.KeySize {
		clear(value)
		return nil, ErrMasterInvalid
	}
	return [][]byte{value}, nil
}

func readPrimarySystemMaster(system Backend) ([]byte, error) {
	if silent, ok := system.(Silent); ok {
		return silent.GetSilently(MasterKey)
	}
	return system.Get(MasterKey)
}

func clearKeys(keys [][]byte) {
	for _, k := range keys {
		clear(k)
	}
}

func readKeyFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	if len(data) != chacha20poly1305.KeySize {
		clear(data)
		return nil, ErrMasterInvalid
	}
	return data, nil
}

// ensureKeyFile creates path with key, or reads the key another copy
// already created, so two instances starting together share one key.
func ensureKeyFile(path string, key []byte) ([]byte, error) {
	if existing, err := readKeyFile(path); err == nil {
		return existing, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".secrets-key-*")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if _, err := tmp.Write(key); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Link(tmpName, path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return readKeyFile(path)
		}
		// Filesystems without hard links: fall back to exclusive create.
		f, oerr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if oerr != nil {
			if errors.Is(oerr, os.ErrExist) {
				return readKeyFile(path)
			}
			return nil, err
		}
		n, werr := f.Write(key)
		cerr := f.Close()
		if werr != nil || n != len(key) || cerr != nil {
			_ = os.Remove(path)
			return nil, errors.Join(werr, cerr)
		}
		return append([]byte(nil), key...), nil
	}
	return append([]byte(nil), key...), nil
}

func decryptStore(key, aad, sealed []byte) (map[string][]byte, error) {
	if len(key) != chacha20poly1305.KeySize {
		return nil, ErrMasterInvalid
	}
	h := len(storeMagic) + 1
	if len(sealed) < h+chacha20poly1305.NonceSizeX+chacha20poly1305.Overhead || !bytes.HasPrefix(sealed, []byte(storeMagic)) {
		return nil, ErrCorrupt
	}
	if sealed[len(storeMagic)] != storeVersion {
		return nil, ErrVersion
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, sealed[h:h+chacha20poly1305.NonceSizeX], sealed[h+chacha20poly1305.NonceSizeX:], aad)
	if err != nil {
		return nil, ErrCorrupt
	}
	defer clear(plain)
	var values map[string][]byte
	if json.Unmarshal(plain, &values) != nil || values == nil {
		return nil, ErrCorrupt
	}
	return values, nil
}

func encryptStore(key, aad []byte, values map[string][]byte) ([]byte, error) {
	if len(key) != chacha20poly1305.KeySize {
		return nil, ErrLocked
	}
	plain, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	if len(plain) > maxStoreSize-128 {
		return nil, fmt.Errorf("encrypted store exceeds size limit")
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sealed := append(append([]byte(storeMagic), storeVersion), nonce...)
	return aead.Seal(sealed, nonce, plain, aad), nil
}

func (b *fileStore) Get(key string) ([]byte, error) {
	if b.testLocked() {
		return nil, ErrLocked
	}
	values, err := b.load()
	if err != nil {
		return nil, err
	}
	value, ok := values[key]
	if !ok {
		return nil, ErrNotFound
	}
	return append([]byte(nil), value...), nil
}

func (b *fileStore) Set(key string, value []byte) error {
	return b.apply([]Change{{Key: key, Value: value}})
}
func (b *fileStore) Delete(key string) error { return b.apply([]Change{{Key: key, Delete: true}}) }
func (b *fileStore) apply(changes []Change) error {
	if b.testLocked() {
		return ErrLocked
	}
	return b.withWrite(func(values map[string][]byte, expect []byte) error {
		changed := false
		for _, c := range changes {
			if c.Key == "" {
				return errors.New("keychain: empty secret key")
			}
			if c.Delete {
				if _, ok := values[c.Key]; ok {
					delete(values, c.Key)
					changed = true
				}
			} else if old, ok := values[c.Key]; !ok || !bytes.Equal(old, c.Value) {
				values[c.Key] = append([]byte(nil), c.Value...)
				changed = true
			}
		}
		if !changed {
			return nil
		}
		return b.commit(values, expect)
	})
}

// withWrite runs a read-modify-write cycle against the current ciphertext,
// retrying when another copy of the app wrote in between.
func (b *fileStore) withWrite(fn func(values map[string][]byte, expect []byte) error) error {
	for range 10 {
		current, err := readFile(b.path)
		expect := current
		values := map[string][]byte{}
		if errors.Is(err, os.ErrNotExist) {
			expect = nil
		} else if err != nil {
			return &OpError{Op: "file-read", Err: err}
		} else {
			dec, derr := decryptStore(b.key, b.aad, current)
			if derr != nil {
				return &OpError{Op: "file-decrypt", Err: derr}
			}
			values = dec
		}
		err = fn(values, expect)
		if !errors.Is(err, ErrBusy) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return &OpError{Op: "file-write", Err: ErrBusy}
}

// commit replaces the encrypted file only if it is still what the caller read.
func (b *fileStore) commit(values map[string][]byte, expect []byte) error {
	current, err := readFile(b.path)
	if errors.Is(err, os.ErrNotExist) {
		current = nil
	} else if err != nil {
		return &OpError{Op: "file-read", Err: err}
	}
	if !bytes.Equal(current, expect) {
		return ErrBusy
	}
	data, err := encryptStore(b.key, b.aad, values)
	if err != nil {
		return &OpError{Op: "file-write", Err: err}
	}
	if err := writeFile(b.path, data); err != nil {
		return &OpError{Op: "file-write", Err: err}
	}
	b.sealKey = nil
	return nil
}

func (b *fileStore) wipe() error {
	return b.withWrite(func(_ map[string][]byte, expect []byte) error {
		if err := b.commit(map[string][]byte{}, expect); err != nil {
			return err
		}
		_ = os.Remove(b.plainPath)
		return nil
	})
}

func (b *fileStore) close() error {
	clear(b.key)
	b.key = nil
	clear(b.sealKey)
	b.sealKey = nil
	if b.lock == nil {
		return nil
	}
	lock := b.lock
	b.lock = nil
	return lock.Close()
}

func (b *fileStore) load() (map[string][]byte, error) {
	if len(b.key) != chacha20poly1305.KeySize {
		return nil, ErrLocked
	}
	data, err := readFile(b.path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string][]byte{}, nil
	}
	if err != nil {
		return nil, &OpError{Op: "file-read", Err: err}
	}
	values, err := decryptStore(b.key, b.aad, data)
	if err != nil {
		return nil, &OpError{Op: "file-decrypt", Err: err}
	}
	return values, nil
}

// decodeValues reads the temporary base64 JSON plaintext store.
func decodeValues(data []byte) (map[string][]byte, error) {
	var encoded map[string]string
	if err := json.Unmarshal(data, &encoded); err != nil || encoded == nil {
		return nil, ErrCorrupt
	}
	values := make(map[string][]byte, len(encoded))
	for k, v := range encoded {
		raw, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			return nil, ErrCorrupt
		}
		values[k] = raw
	}
	return values, nil
}

func readFile(path string) (data []byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	data, err = io.ReadAll(io.LimitReader(f, maxStoreSize+1))
	if err == nil && len(data) > maxStoreSize {
		return nil, fmt.Errorf("%w: secret store exceeds size limit", ErrCorrupt)
	}
	return data, err
}

func writeFile(path string, data []byte) (err error) {
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".secrets-*")
	if err != nil {
		return err
	}
	defer func() {
		if f != nil {
			err = errors.Join(err, f.Close())
		}
	}()
	tmp := f.Name()
	defer func() {
		if removeErr := os.Remove(tmp); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	if err = f.Chmod(0o600); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	err = f.Close()
	f = nil
	if err != nil {
		return err
	}
	return atomicReplace(tmp, path)
}

func (b *fileStore) ensureSealKey() ([]byte, error) {
	if b.testLocked() {
		return nil, ErrLocked
	}
	if len(b.sealKey) == chachaKeySize {
		return b.sealKey, nil
	}
	values, err := b.load()
	if err != nil {
		return nil, err
	}
	if key, ok := values[sealKeyEntry]; ok && len(key) == chachaKeySize {
		b.sealKey = append([]byte(nil), key...)
		return b.sealKey, nil
	}
	key := make([]byte, chachaKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := b.withWrite(func(values map[string][]byte, expect []byte) error {
		if existing, ok := values[sealKeyEntry]; ok && len(existing) == chachaKeySize {
			b.sealKey = append([]byte(nil), existing...)
			return nil
		}
		values[sealKeyEntry] = append([]byte(nil), key...)
		if err := b.commit(values, expect); err != nil {
			return err
		}
		b.sealKey = append([]byte(nil), key...)
		return nil
	}); err != nil {
		clear(key)
		return nil, err
	}
	clear(key)
	return b.sealKey, nil
}
