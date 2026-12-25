package app

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zk3151463/sparkterm/internal/keychain"
)

// Authorization runs off the UI thread; completed actions return through post.
type unlockState struct {
	mu              sync.Mutex
	closed          bool
	ready           atomic.Bool
	secretsReady    atomic.Bool
	busy            bool
	probing         bool
	completed       bool
	err             error
	closeErr        error
	modal           bool
	hold            focusHold
	after           func()
	servicesStarted bool
	started         bool
	stored          bool
}

type lockedSecrets struct{}

func (lockedSecrets) Get(string) ([]byte, error) { return nil, keychain.ErrLocked }
func (lockedSecrets) Set(string, []byte) error   { return keychain.ErrLocked }
func (lockedSecrets) Delete(string) error        { return keychain.ErrLocked }

func (a *App) ready() bool    { return a.unlock.ready.Load() }
func (a *App) unlocked() bool { return a.ready() }

// withSecrets runs after at once: secrets are opened automatically with the
// store and there is no unlock state.
func (a *App) withSecrets(after func()) {
	if after != nil && a.ready() {
		after()
	}
}

func (a *App) prepareStorage() error {
	if err := a.resolveStorage(); err != nil {
		a.unlock.err = err
		return err
	}
	kc, err := a.openSecrets()
	if err != nil {
		kc, err = a.recoverSecrets(err)
	}
	if err != nil {
		a.unlock.err = err
		return err
	}
	if err := a.loadData(); err != nil {
		a.closeSecrets(kc)
		return &keychain.OpError{Op: "file-read", Err: err}
	}
	info, statErr := os.Stat(filepath.Join(a.p.DataDir, "secrets.enc"))
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		a.closeSecrets(kc)
		return &keychain.OpError{Op: "file-read", Err: statErr}
	}
	a.unlock.stored = statErr == nil && info.Size() > 2
	a.kc = kc
	a.keychainOK = true
	a.unlock.err = nil
	a.unlock.modal = false
	a.unlock.secretsReady.Store(true)
	a.unlock.ready.Store(true)
	a.syncChoices()
	a.resolveFonts(false, false, false)
	a.updateCheck = a.settings.CheckUpdates
	// The updater keeps its own choice: follow the settings.
	a.upd.SetAutomatic(a.settings.CheckUpdates)
	a.routeUpdates()
	return nil
}

// recoverSecrets handles an unrecoverable key or ciphertext failure without
// asking to unlock: the unreadable file is kept beside the store under a
// backup name and a fresh encrypted store is opened with a new key.
func (a *App) recoverSecrets(err error) (*keychain.Keychain, error) {
	if !errors.Is(err, keychain.ErrCorrupt) && !errors.Is(err, keychain.ErrMasterMissing) &&
		!errors.Is(err, keychain.ErrMasterInvalid) && !errors.Is(err, keychain.ErrVersion) {
		return nil, err
	}
	path := filepath.Join(a.p.DataDir, "secrets.enc")
	backup := path + ".bak-" + time.Now().Format("20060102-150405")
	if rerr := os.Rename(path, backup); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		return nil, err
	}
	log.Printf("sparkterm: encrypted secrets could not be opened automatically; old file kept as %s", filepath.Base(backup))
	return a.openSecrets()
}

func (a *App) retryUnlock() {
	if !a.ready() {
		if err := a.prepareStorage(); err != nil {
			a.unlock.err = err
			return
		}
	}
	a.unlock.mu.Lock()
	after := a.unlock.after
	a.unlock.after = nil
	a.unlock.busy = false
	a.unlock.err = nil
	a.unlock.modal = false
	a.unlock.secretsReady.Store(true)
	a.unlock.mu.Unlock()
	if after != nil {
		after()
	}
}

// probeUnlock is kept for startup callers: secrets are opened eagerly, so
// there is nothing to probe or authorize.
func (a *App) probeUnlock() {}

func (a *App) openSecrets() (*keychain.Keychain, error) {
	lock := a.p.SecretLockPath
	if lock == "" {
		lock = filepath.Join(a.p.DataDir, "secrets.lock")
	}
	scope := a.p.SecretScope
	if scope == "" {
		scope = "sparkterm"
	}
	return keychain.OpenLocked(keychain.OpenOptions{Path: filepath.Join(a.p.DataDir, "secrets.enc"), LockPath: lock, Scope: scope, FallbackScopes: a.p.SecretFallbackScopes, System: a.p.Secrets, KDF: a.kdf})
}

func (a *App) acceptUnlock(err error) {
	a.unlock.mu.Lock()
	if a.unlock.closed {
		a.unlock.mu.Unlock()
		return
	}
	a.unlock.busy = false
	if err != nil {
		a.unlock.err, a.unlock.modal = err, true
		a.unlock.mu.Unlock()
		return
	}
	a.unlock.secretsReady.Store(true)
	after := a.unlock.after
	a.unlock.after = nil
	a.unlock.mu.Unlock()
	a.startRestoredConnections()
	if !a.unlock.servicesStarted {
		a.unlock.servicesStarted = true
		a.autoStartForwards()
		a.syncMCP()
		a.startAutoBackup()
	}
	if after != nil {
		after()
	}
}

// StoragePaths keeps the canonical lifetime lock separate from overridden data.
type StoragePaths struct {
	DataDir        string
	LockPath       string
	Scope          string
	FallbackScopes []string
}

func (a *App) resolveStorage() error {
	if a.p.ResolveStorage != nil {
		paths, err := a.p.ResolveStorage()
		if err != nil {
			return &keychain.OpError{Op: "file-read", Err: err}
		}
		a.p.DataDir, a.p.SecretLockPath, a.p.SecretScope, a.p.SecretFallbackScopes = paths.DataDir, paths.LockPath, paths.Scope, paths.FallbackScopes
	} else if a.p.StartupError != nil {
		return &keychain.OpError{Op: "file-read", Err: a.p.StartupError}
	}
	if a.p.DataDir == "" {
		return &keychain.OpError{Op: "file-read", Err: errors.New("data directory unavailable")}
	}
	return nil
}

// Cleanup errors remain observable without exposing system diagnostic strings.
// Callers hold unlock.mu, including the worker that receives a late result.
func (a *App) closeSecrets(kc *keychain.Keychain) {
	if err := kc.Close(); err != nil {
		a.unlock.closeErr = err
		code := "unknown"
		var system *keychain.SystemError
		if errors.As(err, &system) {
			code = strconv.Itoa(system.Code)
		}
		log.Printf("sparkterm: credential store cleanup failed (stage=close, code=%s)", code)
	}
}

// A compact status appears only when saved data or pending services need it.
func (a *App) showSecretsStatus() bool { return false }
