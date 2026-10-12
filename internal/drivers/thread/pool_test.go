/*
 *   Copyright (c) 2026 forgezero-cli
 *
 *   This program is free software: you can redistribute it and/or modify
 *   it under the terms of the GNU General Public License as published by
 *   the Free Software Foundation, either version 3 of the License, or
 *   (at your option) any later version.
 *
 *   This program is distributed in the hope that it will be useful,
 *   but WITHOUT ANY WARRANTY; without even even the implied warranty of
 *   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 *   GNU General Public License for more details.
 *
 *   You should have received a copy of the GNU General Public License
 *   along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package thread

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPoolSubmit(t *testing.T) {
	p := NewPool(2)
	var c int32
	for i := 0; i < 100; i++ {
		p.Submit(func() { atomic.AddInt32(&c, 1) })
	}
	time.Sleep(50 * time.Millisecond)
	p.Stop()
	if atomic.LoadInt32(&c) != 100 {
		t.Fatalf("expected 100 got %d", c)
	}
}

func TestPoolStopDrainsAcceptedTasks(t *testing.T) {
	p := NewPool(1)
	if p.Submit(nil) {
		t.Fatal("nil task was accepted")
	}
	started := make(chan struct{})
	release := make(chan struct{})
	if !p.Submit(func() {
		close(started)
		<-release
	}) {
		t.Fatal("blocking task was rejected")
	}
	<-started

	const queued = 100
	var completed atomic.Int32
	for index := 0; index < queued; index++ {
		if !p.Submit(func() { completed.Add(1) }) {
			t.Fatalf("queued task %d was rejected", index)
		}
	}

	stopped := make(chan struct{})
	stopStarted := make(chan struct{})
	go func() {
		close(stopStarted)
		p.Stop()
		close(stopped)
	}()
	<-stopStarted
	close(release)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("Stop did not finish after queued tasks became runnable")
	}
	if got := completed.Load(); got != queued {
		t.Fatalf("Stop completed %d queued tasks, want %d", got, queued)
	}
}

func TestPoolConcurrentSubmitAndStop(t *testing.T) {
	p := NewPool(4)
	const submitters = 8
	const tasksPerSubmitter = 256
	var accepted atomic.Int32
	var completed atomic.Int32
	var submitterGroup sync.WaitGroup
	ready := make(chan struct{}, submitters)
	start := make(chan struct{})
	for submitter := 0; submitter < submitters; submitter++ {
		submitterGroup.Add(1)
		go func() {
			defer submitterGroup.Done()
			ready <- struct{}{}
			<-start
			for taskIndex := 0; taskIndex < tasksPerSubmitter; taskIndex++ {
				if !p.Submit(func() { completed.Add(1) }) {
					return
				}
				accepted.Add(1)
			}
		}()
	}
	for submitter := 0; submitter < submitters; submitter++ {
		<-ready
	}
	close(start)
	p.Stop()
	submitterGroup.Wait()
	p.Stop()
	if got, want := completed.Load(), accepted.Load(); got != want {
		t.Fatalf("completed %d accepted tasks, want %d", got, want)
	}
	if p.Submit(func() {}) {
		t.Fatal("task was accepted after Stop")
	}
}
