//go:build darwin || linux

package deployment

import (
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
)

func lock(f *os.File) error {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
		return fmt.Errorf("%w: %w", ErrBusy, err)
	}
	return err
}
