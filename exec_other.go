//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

func prepareCommand(plan *Plan) (string, []string) {
	argv := plan.Argv()
	return argv[0], argv[1:]
}

func signalExitCode(err *exec.ExitError) int {
	if status, ok := err.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	code := err.ExitCode()
	if code < 0 {
		return 1
	}
	return code
}
