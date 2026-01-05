package worker

import (
	"fmt"
	"sync"
	"time"
)

func Start(statsFn func() (int64, int), interval time.Duration, stop <-chan struct{}) {
	ticker := time.NewTicker(interval)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-ticker.C:
				req, keys := statsFn()
				fmt.Printf("[worker] requests=%d keys=%d\n", req, keys)
			case <-stop:
				ticker.Stop()
				fmt.Println("[worker] stopping")
				return
			}
		}
	}()

	go func() {
		wg.Wait()
	}()
}
