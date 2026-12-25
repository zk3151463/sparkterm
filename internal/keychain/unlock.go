package keychain

// Unlock is a no-op kept for callers of the former encrypted store: the
// plain JSON store is ready as soon as it is opened.
func (k *Keychain) Unlock() error {
	k.unlockMu.Lock()
	defer k.unlockMu.Unlock()
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.closed {
		return &OpError{Op: "closed", Err: ErrLocked}
	}
	if b, ok := k.b.(*fileStore); ok {
		if a, ok := b.system.(testAuthorizer); ok {
			return a.TestAuthorize()
		}
	}
	return nil
}

// Silent is a system Backend that can read without asking the user.
type Silent interface {
	GetSilently(key string) ([]byte, error)
}

// TryUnlock is a no-op kept for callers of the former encrypted store.
func (k *Keychain) TryUnlock() error { return k.Unlock() }

// Unlocked reports whether this open store is ready for secret operations.
func (k *Keychain) Unlocked() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return !k.closed && !k.testLocked()
}
