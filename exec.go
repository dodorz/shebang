package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
)

// runPlan executes the resolved plan and returns its exit code.
func runPlan(plan *Plan) (int, error) {
	name, args := prepareCommand(plan)
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = plan.ChildEnv

	// Let the child handle Ctrl+C while still waiting for it to exit.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	go func() {
		for range sig {
		}
	}()

	err := cmd.Run()
	if err == nil {
		return 0, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return signalExitCode(exitErr), nil
	}

	var execErr *exec.Error
	if errors.As(err, &execErr) {
		return 127, fmt.Errorf("无法启动解释器 %q: %w", plan.Interpreter, execErr)
	}
	return 126, fmt.Errorf("无法启动解释器 %q: %w", plan.Interpreter, err)
}
