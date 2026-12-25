package keychain

import (
	"errors"
	"regexp"
	"strconv"

	"github.com/egoist/mygo"
)

// System is the Backend of the operating system's keychain, mygo.Secrets,
// under the app's identifier (com.sparkterm.desktop). Services lists extra
// credential service names that may hold the same master key when the app
// runs from a different build (go run, mygo dev or the packaged app) but
// opens the same data directory; reads try them after the default service.
type System struct {
	// Primary is the stable credential service used to read, write and
	// delete the master key; empty means mygo.Secrets' default service.
	Primary string
	// Services are additional services tried when reading a master key.
	Services []string
}

var osStatusSuffix = regexp.MustCompile(`\(OSStatus (-?[0-9]+)\)$`)

func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, mygo.ErrSecretNotFound):
		return ErrNotFound
	}
	err = mapLinuxServiceError(err)
	if errors.Is(err, errors.ErrUnsupported) {
		return errors.Join(ErrUnavailable, err)
	}
	if _, ok := err.(*LinuxServiceError); ok {
		return err
	}
	if matches := osStatusSuffix.FindStringSubmatch(err.Error()); len(matches) == 2 {
		if code, e := strconv.Atoi(matches[1]); e == nil {
			return &SystemError{Code: code, Err: err}
		}
	}
	return err
}

func (s System) module() mygo.SecretsModule {
	if s.Primary == "" {
		return mygo.Secrets
	}
	return mygo.Secrets.Service(s.Primary)
}

func (s System) Set(key string, v []byte) error { return mapErr(s.module().Set(key, v)) }
func (s System) Delete(key string) error        { return mapErr(s.module().Delete(key)) }
func (s System) Get(key string) ([]byte, error) {
	v, err := s.module().Get(key)
	return v, mapErr(err)
}

// GetSilently reads key without any system authorization prompt: where one
// would be needed, the read fails.
func (s System) GetSilently(key string) ([]byte, error) {
	v, err := silently(func() ([]byte, error) { return s.module().Get(key) })
	return v, mapErr(err)
}

// masterKeys returns every master key stored under key by the default
// service and the configured fallbacks, in that order. Missing entries are
// skipped so one service not holding the key does not hide another.
func (s System) masterKeys(key string) ([][]byte, error) {
	services := make([]string, 0, 1+len(s.Services))
	seen := map[string]bool{}
	add := func(service string) {
		if seen[service] {
			return
		}
		seen[service] = true
		services = append(services, service)
	}
	add(s.Primary)
	for _, service := range s.Services {
		add(service)
	}
	var keys [][]byte
	var readErr error
	for _, service := range services {
		module := mygo.Secrets
		if service != "" {
			module = mygo.Secrets.Service(service)
		}
		value, err := silently(func() ([]byte, error) { return module.Get(key) })
		if err == nil {
			if len(value) == 32 {
				keys = append(keys, value)
			} else {
				clear(value)
				if readErr == nil {
					readErr = ErrMasterInvalid
				}
			}
			continue
		}
		mapped := mapErr(err)
		if !errors.Is(mapped, ErrNotFound) && readErr == nil {
			readErr = mapped
		}
	}
	if len(keys) > 0 {
		return keys, nil
	}
	if readErr != nil {
		return nil, readErr
	}
	return nil, ErrNotFound
}
