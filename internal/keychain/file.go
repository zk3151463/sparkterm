package keychain

import (
	"io"
	"os"
	"path/filepath"
)

// Lock takes the exclusive lock at path used while moving a data folder,
// failing with ErrBusy while another copy of the app holds a shared lock.
func Lock(path string) (io.Closer, error) { return acquireLock(path) }

func openLock(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
}
