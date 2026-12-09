package main

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureComponent(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
