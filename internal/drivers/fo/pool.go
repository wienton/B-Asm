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

package fo

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
)

type Task struct {
	Fn  func(arg unsafe.Pointer) error
	Arg unsafe.Pointer
}

func (t Task) Run() error {
	if t.Fn == nil {
		return nil
	}
	return t.Fn(t.Arg)
}

type Pool struct {
	queue    []Task
	head     int
	submitMu sync.RWMutex
	wakeMu   sync.Mutex
	wakeCond *sync.Cond
	stopped  bool
	workers  sync.WaitGroup
}

var globalPool atomic.Pointer[Pool]

func NewPool(size int) *Pool {
	if size <= 0 {
		size = runtime.NumCPU()
	}
	p := &Pool{queue: make([]Task, 0, 4096)}
	p.wakeCond = sync.NewCond(&p.wakeMu)
	for range size {
		p.workers.Add(1)
		go p.worker()
	}
	return p
}

func InitGlobalPool(size int) *Pool {
	if pool := globalPool.Load(); pool != nil {
		return pool
	}
	pool := NewPool(size)
	if globalPool.CompareAndSwap(nil, pool) {
		return pool
	}
	pool.Stop()
	return globalPool.Load()
}

func (p *Pool) Submit(task Task) bool {
	if p == nil || task.Fn == nil {
		return false
	}
	p.submitMu.RLock()
	defer p.submitMu.RUnlock()
	p.wakeMu.Lock()
	defer p.wakeMu.Unlock()
	if p.stopped {
		return false
	}
	p.queue = append(p.queue, task)
	p.wakeCond.Signal()
	return true
}

func (p *Pool) SubmitBatch(tasks []Task) bool {
	if p == nil || len(tasks) == 0 {
		return false
	}
	p.submitMu.RLock()
	defer p.submitMu.RUnlock()
	p.wakeMu.Lock()
	defer p.wakeMu.Unlock()
	if p.stopped {
		return false
	}
	p.queue = append(p.queue, tasks...)
	p.wakeCond.Broadcast()
	return true
}

func (p *Pool) Stop() {
	if p == nil || p == globalPool.Load() {
		return
	}
	p.submitMu.Lock()
	p.wakeMu.Lock()
	p.stopped = true
	p.wakeCond.Broadcast()
	p.wakeMu.Unlock()
	p.submitMu.Unlock()
	p.workers.Wait()
}

func (p *Pool) worker() {
	defer p.workers.Done()
	for {
		p.wakeMu.Lock()
		for p.head == len(p.queue) && !p.stopped {
			p.wakeCond.Wait()
		}
		if p.head == len(p.queue) {
			p.wakeMu.Unlock()
			return
		}
		task := p.queue[p.head]
		p.queue[p.head] = Task{}
		p.head++
		if p.head == len(p.queue) {
			p.queue = p.queue[:0]
			p.head = 0
		} else if p.head >= 1024 && p.head*2 >= len(p.queue) {
			copy(p.queue, p.queue[p.head:])
			p.queue = p.queue[:len(p.queue)-p.head]
			p.head = 0
		}
		p.wakeMu.Unlock()
		_ = task.Run()
	}
}
