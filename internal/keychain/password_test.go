package keychain

import (
	"errors"
	"testing"
)

func TestNoMasterPassword(t *testing.T) {
	k := openTest(t, options(t))
	if k.PasswordProtected() || k.CanUsePassword() {
		t.Fatal("plain store must not report password protection")
	}
	for _, err := range []error{
		k.SetupPassword([]byte("pw")),
		k.UnlockPassword([]byte("pw")),
		k.ChangePassword([]byte("pw"), []byte("pw2")),
		k.UseSystem([]byte("pw")),
	} {
		if !errors.Is(err, ErrNoPassword) {
			t.Fatalf("expected ErrNoPassword, got %v", err)
		}
	}
}
