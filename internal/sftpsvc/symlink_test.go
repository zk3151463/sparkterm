package sftpsvc

import (
	"os"
	"runtime"
	"testing"
)

// symlink makes a symlink, or skips the test where the platform does not
// let an ordinary user make one (Windows without Developer Mode).
func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink needs Developer Mode or administrator rights: %v", err)
		}
		t.Fatal(err)
	}
}
