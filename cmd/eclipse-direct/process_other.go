//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

func configureComponent(*exec.Cmd) {}

func configureSunshine(*exec.Cmd) {}

func waitSunshine(command *exec.Cmd) (bool, error) {
	return false, command.Wait()
}

func shutdownSunshine(process *os.Process) error {
	return process.Signal(syscall.SIGTERM)
}
