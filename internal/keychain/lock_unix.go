//go:build darwin || linux

package keychain

import (
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

type fileLock struct {
	file *os.File
	ex   bool
}

func (l *fileLock) flock(cmd int) error {
	err := unix.Flock(int(l.file.Fd()), cmd)
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
		return errors.Join(ErrBusy, err)
	}
	return err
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
	if err = l.flock(unix.LOCK_SH | unix.LOCK_NB); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return l, nil
}

func (l *fileLock) exclusive() error {
	if l.ex {
		return nil
	}
	if err := l.flock(unix.LOCK_UN); err != nil {
		return err
	}
	if err := l.flock(unix.LOCK_EX | unix.LOCK_NB); err != nil {
		_ = l.flock(unix.LOCK_SH | unix.LOCK_NB)
		return err
	}
	l.ex = true
	return nil
}

func (l *fileLock) shared() error {
	if !l.ex {
		return nil
	}
	if err := l.flock(unix.LOCK_UN); err != nil {
		return err
	}
	if err := l.flock(unix.LOCK_SH | unix.LOCK_NB); err != nil {
		l.ex = false
		return err
	}
	l.ex = false
	return nil
}

func (l *fileLock) Close() error {
	return errors.Join(unix.Flock(int(l.file.Fd()), unix.LOCK_UN), l.file.Close())
}
func atomicReplace(from, to string) error { return os.Rename(from, to) }
