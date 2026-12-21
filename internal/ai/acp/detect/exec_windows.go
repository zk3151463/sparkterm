//go:build windows

package detect

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// command builds a probe that runs without opening a console window. A
// .cmd or .bat script, such as npm's global shims (opencode.cmd), only
// starts through cmd.exe on Windows.
func command(ctx context.Context, bin string, args ...string) *exec.Cmd {
	if isBatch(bin) {
		comspec := os.Getenv("ComSpec")
		if comspec == "" {
			comspec = "cmd.exe"
		}
		cmd := exec.CommandContext(ctx, comspec)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: windows.CREATE_NO_WINDOW,
			CmdLine:       syscall.EscapeArg(comspec) + ` /d /s /c "` + batchLine(bin, args) + `"`,
		}
		return cmd
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}

// isBatch reports whether name is a cmd.exe script.
func isBatch(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".cmd", ".bat":
		return true
	}
	return false
}

// batchLine quotes a script and its arguments for cmd.exe's command line.
func batchLine(name string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, syscall.EscapeArg(name))
	for _, a := range args {
		parts = append(parts, syscall.EscapeArg(a))
	}
	return strings.Join(parts, " ")
}
