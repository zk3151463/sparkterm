package app

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/zk3151463/sparkterm/internal/keychain"
	"github.com/zk3151463/sparkterm/locales"
)

func TestTwoInstancesShareMetadataAndSecrets(t *testing.T) {
	dir := t.TempDir()
	system := &authorizationBackend{Memory: keychain.NewMemory()}
	first, _ := appIn(t, dir, system)
	second, err := New(Platform{DataDir: dir, Secrets: system, HomeDir: dir, CacheDir: filepath.Join(dir, "cache")})
	if err != nil {
		t.Fatalf("second instance could not open: %v", err)
	}
	defer second.Close()
	if second.Store() == nil {
		t.Fatal("second instance has no metadata")
	}
	second.Start()
	tt := ui.NewTester(second.View, 1200, 760)
	second.withSecrets(nil)
	waitFor(t, tt, "second instance unlocked", second.unlocked)
	if second.unlock.err != nil {
		t.Fatalf("second launch: %v", second.unlock.err)
	}
	if err := first.kc.Set("shared", []byte("from-first")); err != nil {
		t.Fatal(err)
	}
	if got, err := second.kc.Get("shared"); err != nil || string(got) != "from-first" {
		t.Fatalf("second copy could not read shared secret: %q, %v", got, err)
	}
}

func TestUnlockFileErrorsAreSafeAndSpecific(t *testing.T) {
	t.Skip("obsolete: local secrets are no longer locked")
	for _, locale := range []string{"en", "zh-Hans"} {
		m := locales.In(locale)
		for _, tc := range []struct {
			err  error
			want string
		}{
			{os.ErrPermission, m.SecretsReasonPermission()},
			{os.ErrNotExist, m.SecretsReasonNotFound()},
			{syscall.ENOSPC, m.SecretsReasonDiskFull()},
		} {
			err := &keychain.OpError{Op: "file-read", Err: &os.PathError{Op: "open", Path: "/private/sensitive/user-file", Err: tc.err}}
			got := unlockErrorText(m, err)
			if !strings.Contains(got, tc.want) || strings.Contains(got, "/private/") {
				t.Fatalf("unsafe or vague file error: %q", got)
			}
		}
	}
}

func TestUnlockKeepsWindowControls(t *testing.T) {
	t.Skip("obsolete: local secrets are no longer locked")
	b := &authorizationBackend{Memory: keychain.NewMemory()}
	b.fail.Store(true)
	a, tt := lockedTestApp(t, b)
	closed := false
	a.withSecrets(nil)
	a.SetWindow(WindowControls{Minimize: func() {}, Maximize: func() {}, Unmaximize: func() {}, Close: func() { closed = true }})
	waitFor(t, tt, "modal", func() bool { return a.unlock.modal })
	mustClick(t, tt, locales.In("en").Cancel())
	tt.Frame()
	mustClick(t, tt, locales.In("en").WindowClose())
	if !closed {
		t.Fatal("locked page did not retain window close action")
	}
}
