//go:build windows

package acp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// agentCommand builds the agent's process. On Windows a .cmd or .bat shim
// (npm's global installs, such as opencode.cmd) only starts through
// cmd.exe, and the agent runs without a console window of its own.
func agentCommand(command string, args ...string) *exec.Cmd {
	if isBatch(command) {
		comspec := os.Getenv("ComSpec")
		if comspec == "" {
			comspec = "cmd.exe"
		}
		cmd := exec.Command(comspec)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: windows.CREATE_NO_WINDOW,
			CmdLine:       syscall.EscapeArg(comspec) + ` /d /s /c "` + batchLine(command, args) + `"`,
		}
		return cmd
	}
	cmd := exec.Command(command, args...)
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

// setGroup ensures the agent runs hidden even for commands built without
// agentCommand.
func setGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	}
}

func killProc(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	// A .cmd agent runs under cmd.exe: end its child process tree too.
	if strings.EqualFold(filepath.Base(cmd.Path), "cmd.exe") {
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
		_ = kill.Run()
	}
	_ = cmd.Process.Kill()
}
