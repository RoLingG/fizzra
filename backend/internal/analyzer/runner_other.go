//go:build !windows

package analyzer

import (
	"context"
	"os/exec"
)

func buildCommand(ctx context.Context, resolved string, args []string) *exec.Cmd {
	return exec.CommandContext(ctx, resolved, args...)
}
