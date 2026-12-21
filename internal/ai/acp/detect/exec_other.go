//go:build !windows

package detect

import (
	"context"
	"os/exec"
)

// command builds a probe process.
func command(ctx context.Context, bin string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, bin, args...)
}
