//go:build ignore

package main

import (
	"fmt"
	"sync"
	"time"
)

const N int = 100 // število gorutin
const K int = 3  // največje število hkrati delujočih gorutin

type Semaphore struct {
	lock  sync.Mutex
	cond  *sync.Cond
	value int
}

func NewSemaphore(value int) *Semaphore {
	s := &Semaphore{value: value}
	s.cond = sync.NewCond(&s.lock)
	return s
}

func (s *Semaphore) Acquire() {
	s.lock.Lock()
	for s.value == 0 {
		s.cond.Wait()
	}
	s.value--
	s.lock.Unlock()
}

func (s *Semaphore) Release() {
	s.lock.Lock()
	s.value++
	s.lock.Unlock()
	s.cond.Signal()
}

func main() {
	sem := NewSemaphore(K)
	var wg sync.WaitGroup
	for i := range N {
		wg.Go(func() {
			sem.Acquire()
			fmt.Println("gorutina", i, "dela")
			time.Sleep(100 * time.Millisecond)
			sem.Release()
		})
	}
	wg.Wait()
}
