//go:build !windows

package acp

import (
	"os/exec"
	"syscall"
)

// agentCommand builds the agent's process.
func agentCommand(command string, args ...string) *exec.Cmd {
	return exec.Command(command, args...)
}

func setGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProc(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}
