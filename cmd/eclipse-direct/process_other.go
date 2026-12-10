//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

func configureComponent(*exec.Cmd) {}

func shutdownSunshine(process *os.Process) error {
	return process.Signal(syscall.SIGTERM)
}
