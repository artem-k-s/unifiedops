//go:build !linux && !windows

package discovery

import (
	"context"
	"os/exec"
)

func runCollector(_ context.Context, cmd *exec.Cmd) error { return cmd.Run() }
