package keychain

import (
	"bytes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"

	"golang.org/x/crypto/chacha20poly1305"
)

// Data kept outside the secret store that must not reach the disk in plain
// text (as the AI conversations) is sealed under a local key derived from
// the key kept in the plain store for this purpose.

const (
	sealMagic     = "SPARKTERM-SEALED\x00"
	sealVersion   = byte(1)
	chachaKeySize = chacha20poly1305.KeySize
)

// sealer is a backend that seals data under its local key.
type sealer interface {
	seal(purpose string, plain, aad []byte) ([]byte, error)
	unseal(purpose string, sealed, aad []byte) ([]byte, error)
}

// Seal encrypts plain for purpose, bound to aad, which Unseal must be
// given again. It fails with ErrUnavailable on a backend without a key.
func (k *Keychain) Seal(purpose string, plain, aad []byte) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.closed || k.testLocked() {
		return nil, &OpError{Op: "closed", Err: ErrLocked}
	}
	s, ok := k.b.(sealer)
	if !ok {
		return nil, ErrUnavailable
	}
	return s.seal(purpose, plain, aad)
}

// Unseal decrypts what Seal gave for purpose and aad; ErrCorrupt when it
// was not, or was changed since.
func (k *Keychain) Unseal(purpose string, sealed, aad []byte) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.closed || k.testLocked() {
		return nil, &OpError{Op: "closed", Err: ErrLocked}
	}
	s, ok := k.b.(sealer)
	if !ok {
		return nil, ErrUnavailable
	}
	return s.unseal(purpose, sealed, aad)
}

// derive is the cipher for purpose: XChaCha20-Poly1305 under a key HKDF
// derives from the local seal key.
func (b *fileStore) derive(purpose string) (cipher.AEAD, error) {
	if purpose == "" {
		return nil, ErrLocked
	}
	key, err := b.ensureSealKey()
	if err != nil {
		return nil, err
	}
	derived, err := hkdf.Key(sha256.New, key, nil, "sparkterm/seal/"+purpose, chachaKeySize)
	if err != nil {
		return nil, err
	}
	defer clear(derived)
	return chacha20poly1305.NewX(derived)
}

// sealAAD binds sealed data to its format, this store's scope, its
// purpose and the caller's aad.
func (b *fileStore) sealAAD(purpose string, aad []byte) []byte {
	out := append([]byte(sealMagic), sealVersion)
	out = append(out, b.aad...)
	out = append(out, 0)
	out = append(out, purpose...)
	out = append(out, 0)
	return append(out, aad...)
}

func (b *fileStore) seal(purpose string, plain, aad []byte) ([]byte, error) {
	aead, err := b.derive(purpose)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append(append([]byte(sealMagic), sealVersion), nonce...)
	return aead.Seal(out, nonce, plain, b.sealAAD(purpose, aad)), nil
}

func (b *fileStore) unseal(purpose string, sealed, aad []byte) ([]byte, error) {
	aead, err := b.derive(purpose)
	if err != nil {
		return nil, err
	}
	h := len(sealMagic) + 1
	if len(sealed) < h+chacha20poly1305.NonceSizeX+chacha20poly1305.Overhead || !bytes.HasPrefix(sealed, []byte(sealMagic)) {
		return nil, ErrCorrupt
	}
	if sealed[len(sealMagic)] != sealVersion {
		return nil, ErrVersion
	}
	plain, err := aead.Open(nil, sealed[h:h+chacha20poly1305.NonceSizeX], sealed[h+chacha20poly1305.NonceSizeX:], b.sealAAD(purpose, aad))
	if err != nil {
		return nil, ErrCorrupt
	}
	return plain, nil
}
