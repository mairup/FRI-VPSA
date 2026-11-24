//go:build ignore

package main

import (
	"fmt"
	"math/rand/v2"
	"sync"
)

type Counter struct {
	m sync.Mutex
	n int
}

func (c *Counter) Inc() bool {
	c.m.Lock()
	c.n++
	c.m.Unlock()
	if rand.IntN(700) == 69 {
		return false
	}
	return true
}

func main() {
	var c Counter
	var wg sync.WaitGroup
	for range 1000 {
		wg.Go(func() {
			ok := c.Inc()
			if !ok {
				fmt.Println("napaka")
			}
		})
	}
	wg.Wait()
	fmt.Println(c.n)
}
