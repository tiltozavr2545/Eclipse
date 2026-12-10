package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func configureComponent(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

func shutdownSunshine(process *os.Process) error {
	// Bundled Sunshine handles WM_ENDSESSION on its hidden session monitor.
	// Check the owner so an independently installed Sunshine is never stopped.
	user32 := windows.NewLazySystemDLL("user32.dll")
	findWindow := user32.NewProc("FindWindowExW")
	getOwner := user32.NewProc("GetWindowThreadProcessId")
	postMessage := user32.NewProc("PostMessageW")
	class, err := windows.UTF16PtrFromString("SunshineSessionMonitorClass")
	if err != nil {
		return err
	}
	deadline := time.Now().Add(time.Second)
	for {
		var window uintptr
		for {
			window, _, _ = findWindow.Call(0, window, uintptr(unsafe.Pointer(class)), 0)
			runtime.KeepAlive(class)
			if window == 0 {
				break
			}
			var pid uint32
			thread, _, _ := getOwner.Call(window, uintptr(unsafe.Pointer(&pid)))
			if thread == 0 || pid != uint32(process.Pid) {
				continue
			}
			const wmEndSession = 0x0016
			const endSessionCloseApp = 1
			if ok, _, err := postMessage.Call(window, wmEndSession, 1, endSessionCloseApp); ok == 0 {
				return err
			}
			return nil
		}
		// During early startup Sunshine may still be creating the monitor.
		if !time.Now().Before(deadline) {
			return errors.New("Sunshine session monitor window unavailable")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
