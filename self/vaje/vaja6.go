package main

import (
	"fmt"
	"time"
)

const N int = 50000

var ch chan bool = make(chan bool)

func worker(id int) {
 fmt.Println(id)
 ch <- true
}

func main() {
 for i := range N {
  go worker(i)
 }
 for range N {
  <-ch
 }
 select {
 case <-ch:
  fmt.Println("ERROR")
 case <-time.After(333 * time.Millisecond):
  fmt.Println("Done: ", N)
 }
 close(ch)
}

