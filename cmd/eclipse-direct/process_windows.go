package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/tiltozavr2545/Eclipse/internal/sunshine"
	"golang.org/x/sys/windows"
)

func configureComponent(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

func configureSunshine(command *exec.Cmd) {
	// Sunshine's web restart requires a console. Its window stays hidden.
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
}

func waitSunshine(command *exec.Cmd) (bool, error) {
	pid := uint32(command.Process.Pid)
	// Keep the original process object alive while identifying its successor.
	parent, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false, command.Wait()
	}
	defer windows.CloseHandle(parent)
	exitErr := command.Wait()
	child, childPID, err := sunshineReplacement(pid, command.Path)
	if err != nil || child == 0 {
		return false, errors.Join(exitErr, err)
	}
	defer windows.CloseHandle(child)

	// Sunshine respawns without inheriting stdin. Let Eclipse relaunch with
	// the original working directory, output handles and pairing PIN.
	var grace uint32
	if signalSunshine(childPID) == nil {
		grace = uint32(sunshine.ShutdownGrace / time.Millisecond)
	}
	result, err := windows.WaitForSingleObject(child, grace)
	if err != nil {
		return false, err
	}
	if result == uint32(windows.WAIT_TIMEOUT) {
		if err := windows.TerminateProcess(child, 1); err != nil {
			return false, err
		}
		result, err = windows.WaitForSingleObject(child, 1000)
	}
	if result != windows.WAIT_OBJECT_0 {
		return false, errors.Join(err, errors.New("Sunshine replacement did not exit"))
	}
	return true, err
}

func sunshineReplacement(parent uint32, path string) (windows.Handle, uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, 0, err
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ParentProcessID != parent || !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), filepath.Base(path)) {
			continue
		}
		process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, entry.ProcessID)
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			continue
		}
		if err != nil {
			return 0, 0, err
		}
		var image [32768]uint16
		size := uint32(len(image))
		if err := windows.QueryFullProcessImageName(process, 0, &image[0], &size); err == nil &&
			strings.EqualFold(filepath.Clean(windows.UTF16ToString(image[:size])), filepath.Clean(path)) {
			return process, entry.ProcessID, nil
		}
		_ = windows.CloseHandle(process)
	}
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		err = nil
	}
	return 0, 0, err
}

func shutdownSunshine(process *os.Process) error {
	return signalSunshine(uint32(process.Pid))
}

func signalSunshine(processID uint32) error {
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
			if thread == 0 || pid != processID {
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
