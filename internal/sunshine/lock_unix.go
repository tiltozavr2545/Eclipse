//go:build unix

package sunshine

import (
	"os"

	"golang.org/x/sys/unix"
)

func lockLogin(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX)
}
