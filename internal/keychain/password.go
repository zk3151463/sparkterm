package keychain

// The local master password was only for the former encrypted store. With
// secrets in a plain JSON file there is no master key to protect and no
// password to set or change.

// PasswordProtected always reports false.
func (k *Keychain) PasswordProtected() bool { return false }

// CanUsePassword always reports false.
func (k *Keychain) CanUsePassword() bool { return false }

func (k *Keychain) SetupPassword([]byte) error {
	return &OpError{Op: "master-password", Err: ErrNoPassword}
}
func (k *Keychain) UnlockPassword([]byte) error {
	return &OpError{Op: "master-password", Err: ErrNoPassword}
}
func (k *Keychain) ChangePassword([]byte, []byte) error {
	return &OpError{Op: "master-password", Err: ErrNoPassword}
}
func (k *Keychain) UseSystem([]byte) error {
	return &OpError{Op: "master-password", Err: ErrNoPassword}
}
