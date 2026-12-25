package keychain

import (
	"errors"
	"os"
)

// readPlainFile reads the unencrypted base64 JSON store written by the
// build that temporarily disabled encryption. It is migrated into the
// encrypted store and removed once that write succeeds.
func readPlainFile(path string) (map[string][]byte, bool, error) {
	data, err := readFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	values, err := decodeValues(data)
	if err != nil {
		return nil, false, err
	}
	return values, true, nil
}

// No local master-password fallback or other unlock prompt is supported:
// keys are managed automatically and secrets are opened at startup.
