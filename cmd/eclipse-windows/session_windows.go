package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/tiltozavr2545/Eclipse/internal/sunshine"
	"golang.org/x/sys/windows"
)

type sessionEvent struct {
	line string
	done bool
	err  error
}

type session struct {
	cancel  context.CancelFunc
	direct  bool
	failure string
}

func isDirectInvitation(line string) bool {
	return strings.HasPrefix(line, "eclipse2:")
}

func startSession(path string, args []string, direct, host bool, invitation string, notify func(sessionEvent)) (*session, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = filepath.Dir(path)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.WaitDelay = 5 * time.Second

	var input io.WriteCloser
	if direct {
		cmd.WaitDelay += sunshine.ShutdownGrace
		var err error
		input, err = cmd.StdinPipe()
		if err != nil {
			cancel()
			return nil, err
		}
		cmd.Cancel = input.Close
	}
	job, err := newSessionJob()
	if err != nil {
		cancel()
		if input != nil {
			_ = input.Close()
		}
		return nil, err
	}

	var output *io.PipeReader
	var outputWriter *io.PipeWriter
	if direct {
		output, outputWriter = io.Pipe()
		cmd.Stdout = outputWriter
	}
	if err := cmd.Start(); err != nil {
		cancel()
		_ = windows.CloseHandle(job)
		if input != nil {
			_ = input.Close()
			_ = outputWriter.Close()
			_ = output.Close()
		}
		return nil, err
	}

	var readDone chan struct{}
	if direct {
		readDone = make(chan struct{})
		go func() {
			defer close(readDone)
			defer output.Close()
			scanner := bufio.NewScanner(output)
			for scanner.Scan() {
				line := scanner.Text()
				if line == "READY" || strings.HasPrefix(line, "STATUS ") || strings.HasPrefix(line, "ERROR ") || (host && isDirectInvitation(line)) {
					notify(sessionEvent{line: line})
				}
			}
			// Drain any remaining stdout even if a line exceeded the scanner limit.
			_, _ = io.Copy(io.Discard, output)
		}()
	}

	// Assign the helper before sending guest input. Normal stops close stdin so
	// the helper can release its tunnel and router mapping before the job closes.
	assignErr := assignSessionJob(job, cmd.Process.Pid)
	if assignErr != nil {
		cancel()
	} else if direct && !host {
		go func() {
			if _, err := fmt.Fprintln(input, invitation); err != nil {
				cancel()
			}
		}()
	}
	go func() {
		defer cancel()
		err := cmd.Wait()
		_ = windows.CloseHandle(job)
		if direct {
			_ = outputWriter.Close()
			<-readDone
		}
		if assignErr != nil {
			err = assignErr
		}
		notify(sessionEvent{done: true, err: err})
	}()
	return &session{cancel: cancel, direct: direct}, nil
}

func newSessionJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	configured, _, err := kernel32.NewProc("SetInformationJobObject").Call(
		uintptr(job), windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info))
	if configured == 0 {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func assignSessionJob(job windows.Handle, pid int) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	return windows.AssignProcessToJobObject(job, process)
}
