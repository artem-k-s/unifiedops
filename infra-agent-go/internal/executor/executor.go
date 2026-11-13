package executor

import (
	"bytes"
	"context"
	"os/exec"
	"runtime"
	"time"
)

type Result struct {
	ExitCode int
	Stdout   string
	Stderr   string
	Error    string
}

// Execute runs a command with timeout
func Execute(command string, timeoutSeconds int) *Result {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSeconds)*time.Second)
	defer cancel()
	
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// Force UTF-8 output from PowerShell directly (no cmd.exe wrapper to avoid quote issues)
		psCommand := "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; " + command
		cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psCommand)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	
	err := cmd.Run()
	
	result := &Result{
		Stdout: stdout.String(),
		Stderr: stderr.String(),
	}
	
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		} else if ctx.Err() == context.DeadlineExceeded {
			result.Error = "command timeout"
			result.ExitCode = -1
		} else {
			result.Error = err.Error()
			result.ExitCode = -1
		}
	}
	
	return result
}