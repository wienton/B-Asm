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
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestWatcherAddRecursive(t *testing.T) {
	dir := t.TempDir()
	w, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	err = w.AddRecursive(dir)
	if err != nil {
		t.Fatal(err)
	}
}

func TestWatcherWatchEvent(t *testing.T) {
	dir := t.TempDir()
	w, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	err = w.AddRecursive(dir)
	if err != nil {
		t.Fatal(err)
	}
	eventReceived := make(chan bool, 1)
	go w.Watch(100*time.Millisecond, func(string) error {
		eventReceived <- true
		return nil
	})
	time.Sleep(50 * time.Millisecond)
	f, err := os.Create(filepath.Join(dir, "test.txt"))
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	select {
	case <-eventReceived:
	case <-time.After(2 * time.Second):
		t.Error("event not received")
	}
}

func TestWatcherDebouncesBurst(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "burst"), 0o755); err != nil {
		t.Fatal(err)
	}
	w, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err := w.AddRecursive(dir); err != nil {
		t.Fatal(err)
	}
	builds := make(chan struct{}, 4)
	go w.Watch(100*time.Millisecond, func(string) error {
		builds <- struct{}{}
		return nil
	})
	for i := 0; i < 50; i++ {
		path := filepath.Join(dir, "burst", "file"+strconv.Itoa(i)+".c")
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-builds:
	case <-time.After(2 * time.Second):
		t.Fatal("debounced build not triggered")
	}
	select {
	case <-builds:
		t.Fatal("event burst triggered more than one build")
	case <-time.After(250 * time.Millisecond):
	}
}

func TestWatcherIgnoreArtifacts(t *testing.T) {
	dir := t.TempDir()
	w, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	err = w.AddRecursive(dir)
	if err != nil {
		t.Fatal(err)
	}
	eventReceived := make(chan bool, 1)
	go w.Watch(100*time.Millisecond, func(string) error {
		eventReceived <- true
		return nil
	})
	time.Sleep(50 * time.Millisecond)
	objDir := filepath.Join(dir, ".fz_objs")
	err = os.MkdirAll(objDir, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(objDir, "test.o"))
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	select {
	case <-eventReceived:
		t.Error("should ignore .fz_objs")
	case <-time.After(500 * time.Millisecond):
	}
}
