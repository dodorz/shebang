//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// prepareCommand returns the executable and arguments to pass to os/exec.
// Batch files cannot be started by CreateProcess directly, so they are run
// through cmd.exe /d /c.
func prepareCommand(plan *Plan) (string, []string) {
	argv := plan.Argv()
	if isBatchTarget(argv[0]) {
		comspec := os.Getenv("COMSPEC")
		if comspec == "" {
			comspec = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
		}
		if comspec == "" {
			comspec = "cmd.exe"
		}
		return comspec, append([]string{"/d", "/c"}, argv...)
	}
	return argv[0], argv[1:]
}

func isBatchTarget(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".bat", ".cmd":
		return true
	}
	return false
}

func signalExitCode(err *exec.ExitError) int {
	code := err.ExitCode()
	if code < 0 {
		return 1
	}
	return code
}
