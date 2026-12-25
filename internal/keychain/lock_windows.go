package keychain

import (
	"errors"
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// LockFileEx grants a shared lock when LOCKFILE_EXCLUSIVE_LOCK is absent.
const lockfileSharedLock = 0

type fileLock struct {
	file       *os.File
	overlapped windows.Overlapped
	ex         bool
}

func (l *fileLock) lock(flags uint32) error {
	err := windows.LockFileEx(windows.Handle(l.file.Fd()), flags, 0, 1, 0, &l.overlapped)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return errors.Join(ErrBusy, err)
	}
	return err
}

func (l *fileLock) unlock() error {
	return windows.UnlockFileEx(windows.Handle(l.file.Fd()), 0, 1, 0, &l.overlapped)
}

// acquireLock takes the exclusive lifetime lock, used while moving the
// data folder between storage locations.
func acquireLock(path string) (io.Closer, error) {
	l, err := acquireSharedLock(path)
	if err != nil {
		return nil, err
	}
	if err := l.exclusive(); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// acquireSharedLock lets several copies of the app read the same store;
// writes upgrade to an exclusive lock for the duration of the write.
func acquireSharedLock(path string) (*fileLock, error) {
	f, err := openLock(path)
	if err != nil {
		return nil, err
	}
	l := &fileLock{file: f}
	if err := l.lock(lockfileSharedLock | windows.LOCKFILE_FAIL_IMMEDIATELY); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return l, nil
}

func (l *fileLock) exclusive() error {
	if l.ex {
		return nil
	}
	if err := l.unlock(); err != nil {
		return err
	}
	if err := l.lock(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY); err != nil {
		_ = l.lock(lockfileSharedLock | windows.LOCKFILE_FAIL_IMMEDIATELY)
		return err
	}
	l.ex = true
	return nil
}

func (l *fileLock) shared() error {
	if !l.ex {
		return nil
	}
	if err := l.unlock(); err != nil {
		return err
	}
	if err := l.lock(lockfileSharedLock | windows.LOCKFILE_FAIL_IMMEDIATELY); err != nil {
		l.ex = false
		return err
	}
	l.ex = false
	return nil
}

func (l *fileLock) Close() error {
	return errors.Join(windows.UnlockFileEx(windows.Handle(l.file.Fd()), 0, 1, 0, &l.overlapped), l.file.Close())
}
func atomicReplace(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
