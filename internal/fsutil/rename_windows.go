//go:build windows

package fsutil

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// renameAtomic retries transient Windows sharing/access errors caused by
// antivirus scanners, file indexers, or concurrent multi-instance reads.
func renameAtomic(from, to string) error {
	var err error
	for attempt := range 6 {
		err = os.Rename(from, to)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.Errno(32)) && !errors.Is(err, syscall.Errno(5)) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 15 * time.Millisecond)
	}
	return err
}
