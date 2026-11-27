package config

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

// watchSettle is how long a burst of file events must go quiet before it
// counts as one change: a save is a create, a write and a rename.
const watchSettle = 150 * time.Millisecond

// Watch calls onChange after the file at path changes, until ctx is cancelled.
// It watches the directory rather than the file, because Save replaces the
// file by renaming a new one over it, which would end a watch on the file
// itself. onChange runs on Watch's goroutine.
func Watch(ctx context.Context, path string, onChange func()) error {
	path = filepath.Clean(path)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	if err := w.Add(dir); err != nil {
		return err
	}

	var settle <-chan time.Time // nil until an event arms it
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-w.Events:
			if !ok {
				return nil
			}
			if filepath.Clean(e.Name) == path && e.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) != 0 {
				settle = time.After(watchSettle)
			}
		case _, ok := <-w.Errors:
			if !ok {
				return nil
			}
		case <-settle:
			settle = nil
			onChange()
		}
	}
}
