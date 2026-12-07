// Package watch polls a file and emits an event when it changes.
package watch

import (
	"log"
	"os"
	"time"
)

type Watcher struct {
	path    string
	modTime time.Time
	size    int64
	events  chan struct{}
}

func New(path string) *Watcher {
	watcher := &Watcher{
		path:   path,
		events: make(chan struct{}, 1),
	}

	info, err := os.Stat(path)
	if err != nil {
		log.Printf("watch %s: %v", path, err)

		return watcher
	}

	watcher.modTime = info.ModTime()
	watcher.size = info.Size()

	return watcher
}

func (w *Watcher) isChanged() bool {
	info, err := os.Stat(w.path)
	if err != nil {
		log.Printf("watch %s: %v", w.path, err)

		return false
	}

	if info.ModTime().Equal(w.modTime) && info.Size() == w.size {
		return false
	}

	w.modTime = info.ModTime()
	w.size = info.Size()

	return true
}

func (w *Watcher) Events() <-chan struct{} {
	return w.events
}

// Run sends an event to Events every time the file changes.
func (w *Watcher) Run() {
	ticker := time.NewTicker(300 * time.Millisecond)

	defer ticker.Stop()

	for range ticker.C {
		if !w.isChanged() {
			continue
		}

		// Give editors and other writers a moment to finish their save.
		time.Sleep(100 * time.Millisecond)

		w.events <- struct{}{}
	}
}
