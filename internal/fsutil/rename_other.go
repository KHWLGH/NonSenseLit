//go:build !windows

package fsutil

import "os"

func renameAtomic(from, to string) error {
	return os.Rename(from, to)
}
