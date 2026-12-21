//go:build windows

package detect

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// TestCmdShimIsDetectedHidden: npm installs CLI tools as .cmd shims, which
// only start through cmd.exe and must not open a console window.
func TestCmdShimIsDetectedHidden(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with space")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, "opencode.cmd")
	script := "@echo off\r\n" +
		"if \"%1\"==\"--version\" (\r\n" +
		"  echo opencode v2.3.0\r\n" +
		") else (\r\n" +
		"  echo SUBCOMMANDS\r\n" +
		"  echo   acp                Start an Agent Client Protocol server\r\n" +
		")\r\n"
	if err := os.WriteFile(shim, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := command(context.Background(), shim, "--version")
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow || cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("probe would open a console window: %+v", cmd.SysProcAttr)
	}

	s := newScanner(dir)
	out := s.output(context.Background(), shim, []string{"--version"})
	if !strings.Contains(out, "2.3.0") {
		t.Fatalf("shim output = %q", out)
	}

	for _, e := range catalog {
		if e.id != "opencode" {
			continue
		}
		found := s.scan(context.Background(), []entry{e})
		if len(found) != 1 || found[0].ID != "opencode" || found[0].Installable || found[0].Command != shim ||
			strings.Join(found[0].Args, " ") != "acp" || found[0].Version != "2.3.0" {
			t.Fatalf("opencode shim not detected: %+v", found)
		}
		return
	}
	t.Fatal("opencode missing from catalog")
}
