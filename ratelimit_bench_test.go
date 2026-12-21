package ratelimit

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

func BenchmarkRateLimiter(b *testing.B) {
	var count atomic.Int64
	procsList := []int{1, 4, 8, 16}
	if testing.Short() {
		procsList = []int{1, 4}
	}
	for _, procs := range procsList {
		runtime.GOMAXPROCS(procs)
		for name, limiter := range map[string]Limiter{
			"atomic":       newAtomicBased(b.N * 1000000000000),
			"atomic_int64": newAtomicInt64Based(b.N * 1000000000000),
			"mutex":        newMutexBased(b.N * 1000000000000),
		} {
			if testing.Short() {
				for _, ng := range []int{1, 16, 256, 4096} {
					runner(b, name, procs, ng, limiter, &count)
				}
				continue
			}
			for ng := 1; ng < 16; ng++ {
				runner(b, name, procs, ng, limiter, &count)
			}
			for ng := 16; ng < 128; ng += 8 {
				runner(b, name, procs, ng, limiter, &count)
			}
			for ng := 128; ng < 512; ng += 16 {
				runner(b, name, procs, ng, limiter, &count)
			}
			for ng := 512; ng < 1024; ng += 32 {
				runner(b, name, procs, ng, limiter, &count)
			}
			for ng := 1024; ng < 2048; ng += 64 {
				runner(b, name, procs, ng, limiter, &count)
			}
			for ng := 2048; ng < 4096; ng += 128 {
				runner(b, name, procs, ng, limiter, &count)
			}
			for ng := 4096; ng < 16384; ng += 512 {
				runner(b, name, procs, ng, limiter, &count)
			}
			for ng := 16384; ng < 65536; ng += 2048 {
				runner(b, name, procs, ng, limiter, &count)
			}
		}
	}
	fmt.Printf("\nmark%d\n", count.Load())
}

func runner(b *testing.B, name string, procs int, ng int, limiter Limiter, count *atomic.Int64) bool {
	return b.Run(fmt.Sprintf("type:%s;max_procs:%d;goroutines:%d", name, procs, ng), func(b *testing.B) {
		b.ReportAllocs()

		var wg sync.WaitGroup
		var trigger atomic.Bool
		trigger.Store(true)
		n := b.N
		batchSize := n / ng
		if batchSize == 0 {
			batchSize = n
		}
		for n > 0 {
			wg.Add(1)
			batch := min(n, batchSize)
			n -= batch
			go func(quota int) {
				for trigger.Load() {
					runtime.Gosched()
				}
				localCnt := 0
				for i := 0; i < quota; i++ {
					res := limiter.Take()
					localCnt += res.Nanosecond()
				}
				count.Add(int64(localCnt))
				wg.Done()
			}(batch)
		}

		b.StartTimer()
		trigger.Store(false)
		wg.Wait()
		b.StopTimer()
	})
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
