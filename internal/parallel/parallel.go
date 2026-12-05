// Copyright 2026 PolitePixels Limited
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// This project stands against fascism, authoritarianism, and all forms of
// oppression. We built this to empower people, not to enable those who would
// strip others of their rights and dignity.

// Package parallel applies independent work to ordered inputs.
package parallel

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// Workers chooses the worker count for independent or ordered work.
//
// Takes independent (bool) which permits concurrent work when true.
//
// Returns int which is one for ordered work or WebAssembly, and GOMAXPROCS otherwise.
func Workers(independent bool) int {
	if !independent || runtime.GOOS == "js" && runtime.GOARCH == "wasm" {
		return 1
	}
	return runtime.GOMAXPROCS(0)
}

// Map applies work to input indexes, returning results in order or propagating the
// earliest failure's panic.
//
// A negative count panics. Work already claimed may finish after a failure. The lowest
// failing index determines the error or panic, which reaches the caller on its own
// goroutine.
//
// The callback can run concurrently when workers and count exceed one.
//
// Takes count (int) which gives the number of inputs.
// Takes workers (int) which limits the number of concurrent callbacks.
// Takes work (func(int) (T, error)) which processes one input by index.
//
// Returns []T which holds results in input order, or is nil after failure.
// Returns error which is the error from the lowest failing index.
func Map[T any](count, workers int, work func(int) (T, error)) ([]T, error) {
	results := make([]T, count)
	if workers <= 1 || count < 2 {
		for i := range count {
			value, err := work(i)
			if err != nil {
				return nil, err
			}
			results[i] = value
		}
		return results, nil
	}
	var pool workerPool
	pool.count, pool.first = count, count
	run := func(index int) error {
		value, err := work(index)
		if err == nil {
			results[index] = value
		}
		return err
	}
	var group sync.WaitGroup
	for range min(workers, count) {
		group.Go(func() { pool.run(run) })
	}
	group.Wait()
	if pool.panicked != nil {
		panic(pool.panicked)
	}
	if pool.failure != nil {
		return nil, pool.failure
	}
	return results, nil
}

// workerPool assigns independent inputs and retains their first failure in input order.
type workerPool struct {
	// failure holds the error from the lowest failing index.
	failure error

	// panicked holds the panic from the lowest failing index.
	panicked any

	// count is the number of input indexes.
	count int

	// first is the lowest failing index, or count before a failure.
	first int

	// next allocates distinct input indexes to workers.
	next atomic.Int64

	// lock protects the first failure and its index.
	lock sync.Mutex

	// stopped signals that a worker failed.
	stopped atomic.Bool
}

// run claims the next work index until none remain or one worker fails.
//
// Takes work (func(int) error) which processes one input by index.
func (p *workerPool) run(work func(int) error) {
	var index int
	defer func() {
		if value := recover(); value != nil {
			p.fail(index, nil, value)
		}
	}()
	for !p.stopped.Load() {
		index = int(p.next.Add(1) - 1)
		if index >= p.count {
			return
		}
		if err := work(index); err != nil {
			p.fail(index, err, nil)
			return
		}
	}
}

// fail saves an error or panic if its input precedes every previous failure.
//
// Takes index (int) which identifies the failed input.
// Takes err (error) which contains the callback error when the callback failed.
// Takes value (any) which holds the recovered panic when the callback panicked.
//
// Safe for concurrent use because workers serialise changes to the first failure under
// the pool mutex.
func (p *workerPool) fail(index int, err error, value any) {
	p.lock.Lock()
	defer p.lock.Unlock()
	if index < p.first {
		p.first, p.failure, p.panicked = index, err, value
	}
	p.stopped.Store(true)
}
