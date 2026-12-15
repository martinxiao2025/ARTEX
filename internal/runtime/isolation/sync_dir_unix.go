//go:build unix

package isolation

import (
	"errors"
	"os"
)

// SyncDir flushes a directory, so that an entry just created or renamed in it
// survives a crash.
func SyncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
