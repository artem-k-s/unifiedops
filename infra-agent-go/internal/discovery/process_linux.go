package discovery

import (
	"context"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

func runCollector(ctx context.Context, cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Keep the leader unreaped until group cleanup. Its PID cannot be reused
	// for an unrelated process group while it is still our child.
	cmd.Cancel = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	pid := cmd.Process.Pid
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(done)
		if err := unix.Kill(-pid, unix.SIGKILL); err != nil {
			_ = cmd.Process.Kill()
		}
	})
	var info unix.Siginfo
	var err error
	for {
		err = unix.Waitid(unix.P_PID, pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if err != unix.EINTR {
			break
		}
	}
	if !stop() {
		<-done
	}
	// A command may exit before descendants that inherited its output pipe.
	if err != unix.ECHILD {
		if killErr := unix.Kill(-pid, unix.SIGKILL); killErr != nil && killErr != unix.ESRCH {
			_ = cmd.Process.Kill()
			err = killErr
		}
	}
	waitErr := cmd.Wait()
	if err != nil {
		return err
	}
	return waitErr
}
