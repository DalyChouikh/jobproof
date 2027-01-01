// Package disk reads and replaces jobproof's own files, also while something else reads them.
package disk

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	untilFree = 2 * time.Second
	pause     = 10 * time.Millisecond
)

// Windows refuses to replace a file that is open, so reading and replacing take turns here.
// Other programs, such as a virus scanner, don't know of turns: for those there is whenFree.
var turns sync.RWMutex

func whenFree(do func() error) error {
	for begin := time.Now(); ; time.Sleep(pause) {
		if err := do(); err == nil || !busy(err) || time.Since(begin) > untilFree {
			return err
		}
	}
}

// Read returns nothing for a file that isn't there.
func Read(path string) (b []byte, err error) {
	turns.RLock()
	defer turns.RUnlock()
	err = whenFree(func() error {
		b, err = os.ReadFile(path)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// Write replaces a file in one step, so a crash never leaves half a file.
func Write(path string, b []byte) error {
	dir, name := filepath.Dir(path), filepath.Base(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	next, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return err
	}
	_, err = next.Write(b)
	if err = errors.Join(err, next.Close()); err == nil {
		err = change(path, func() error { return os.Rename(next.Name(), path) })
	}
	if err != nil {
		_ = os.Remove(next.Name())
	}
	return err
}

// Remove is also fine with a file that isn't there.
func Remove(path string) error {
	err := change(path, func() error { return os.Remove(path) })
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func change(path string, do func() error) error {
	turns.Lock()
	defer turns.Unlock()
	err := whenFree(do)
	if err != nil && busy(err) {
		return fmt.Errorf("I can't change %s. If it's open in another program, close it there and try again", filepath.Base(path))
	}
	return err
}
