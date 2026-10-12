/*
 *   Copyright (c) 2026 forgezero-cli
 *
 *   This program is free software: you can redistribute it and/or modify
 *   it under the terms of the GNU General Public License as published by
 *   the Free Software Foundation, either version 3 of the License, or
 *   (at your option) any later version.
 *
 *   This program is distributed in the hope that it will be useful,
 *   but WITHOUT ANY WARRANTY; without even the implied warranty of
 *   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 *   GNU General Public License for more details.
 *
 *   You should have received a copy of the GNU General Public License
 *   along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */
package watcher

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

type EventHandler func(string) error

type Watcher struct {
	watcher *fsnotify.Watcher
	events  chan string
	done    chan struct{}
	close   sync.Once
}

func New() (*Watcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	return &Watcher{
		watcher: w,
		events:  make(chan string, 1024),
		done:    make(chan struct{}),
	}, nil
}

func (w *Watcher) Add(path string) error {
	return w.watcher.Add(path)
}

func (w *Watcher) AddRecursive(root string) error {
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New(root + " is not a directory")
	}
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if shouldIgnore(path) {
				return filepath.SkipDir
			}
			return w.watcher.Add(path)
		}
		return nil
	})
}

func (w *Watcher) Watch(debounceDelay time.Duration, handler EventHandler) {
	go func() {
		for {
			select {
			case event, ok := <-w.watcher.Events:
				if !ok {
					return
				}
				if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0 {
					if !shouldIgnore(event.Name) {
						select {
						case w.events <- event.Name:
						case <-w.done:
							return
						}
					}
				}
			case err, ok := <-w.watcher.Errors:
				if !ok {
					return
				}
				_, _ = os.Stderr.WriteString("watcher error: " + err.Error() + "\n")
			}
		}
	}()

	timer := time.NewTimer(debounceDelay)
	if !timer.Stop() {
		<-timer.C
	}

	resetTimer := func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(debounceDelay)
	}

	changed := false
	for {
		select {
		case <-w.events:
			changed = true
			resetTimer()
		case <-timer.C:
			if changed {
				changed = false
				if err := handler("change"); err != nil {
					_, _ = os.Stderr.WriteString("rebuild error: " + err.Error() + "\n")
				}
			}
		case <-w.done:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return
		}
	}
}

func shouldIgnore(name string) bool {
	parts := strings.Split(filepath.ToSlash(name), "/")
	for _, p := range parts {
		if strings.HasPrefix(p, ".fz_objs") || strings.HasPrefix(p, ".fz_cache") {
			return true
		}
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".o" || ext == ".out" || ext == ".exe" {
		return true
	}
	return false
}

func (w *Watcher) Close() {
	w.close.Do(func() {
		close(w.done)
		_ = w.watcher.Close()
	})
}
