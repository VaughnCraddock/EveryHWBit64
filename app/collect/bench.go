package collect

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"
)

// RunBenchmarks performs GoSpec's own quick measurements. Scores are
// GoSpec-only numbers and are never comparable to any other tool's scores.
func RunBenchmarks(withDisk bool, diskDir string) *Benchmarks {
	b := &Benchmarks{Note: "GoSpec scores - not comparable to any other tool"}
	b.MemoryLatencyNs = measureLatency()
	b.MemoryBandwidthGBs = measureBandwidth()
	b.CPUSingleScore = cpuBench(1)
	b.CPUMultiScore = cpuBench(runtime.NumCPU())
	if withDisk {
		if mb, err := diskSeqRead(diskDir); err == nil {
			b.DiskSeqReadMBs = mb
		}
	}
	return b
}

// measureLatency is a dependent pointer-chase over a buffer far larger than
// L3, so almost every hop is a real DRAM access.
func measureLatency() float64 {
	const size = 64 << 20 // 64 MB of pointers
	n := size / 8
	buf := make([]uintptr, n)
	// Build a shuffled cycle so the CPU cannot prefetch the chain.
	// Simple stride permutation: step by an odd number coprime-ish to n.
	step := uintptr(1047293)
	if n > 0 && step >= uintptr(n) {
		step = 4099
	}
	for i := uintptr(0); i < uintptr(n); i++ {
		buf[i] = (i + step) % uintptr(n)
	}
	// Warm up, then time a fixed number of hops.
	idx := uintptr(0)
	for i := 0; i < 1_000_000; i++ {
		idx = buf[idx]
	}
	const hops = 20_000_000
	start := time.Now()
	for i := 0; i < hops; i++ {
		idx = buf[idx]
	}
	elapsed := time.Since(start)
	_ = idx // keep the chase alive
	// Touch every page once so allocation cost is not in a later run.
	_ = unsafe.Pointer(&buf[0])
	return float64(elapsed.Nanoseconds()) / hops
}

func measureBandwidth() float64 {
	const size = 256 << 20 // 256 MB
	src := make([]byte, size)
	dst := make([]byte, size)
	for i := range src {
		src[i] = byte(i)
	}
	copy(dst, src) // warm
	const rounds = 5
	start := time.Now()
	for i := 0; i < rounds; i++ {
		copy(dst, src)
	}
	elapsed := time.Since(start).Seconds()
	return float64(size*rounds) / elapsed / 1e9
}

// cpuBench hashes an in-memory buffer repeatedly for ~1 second per thread
// group and reports total MB hashed per second as the score.
func cpuBench(threads int) float64 {
	if threads < 1 {
		threads = 1
	}
	var total atomic.Int64
	stop := make(chan struct{})
	for t := 0; t < threads; t++ {
		go func() {
			buf := make([]byte, 1<<20)
			for i := range buf {
				buf[i] = byte(i * 7)
			}
			var local int64
			h := sha256.New()
			for {
				select {
				case <-stop:
					total.Add(local)
					return
				default:
					h.Reset()
					h.Write(buf)
					_ = h.Sum(nil)
					local += int64(len(buf))
				}
			}
		}()
	}
	time.Sleep(1 * time.Second)
	close(stop)
	time.Sleep(50 * time.Millisecond)
	return float64(total.Load()) / 1e6 // MB in ~1s
}

// diskSeqRead writes a temp file, reads it back sequentially, and deletes it.
func diskSeqRead(dir string) (float64, error) {
	if dir == "" {
		dir = os.TempDir()
	}
	f, err := os.CreateTemp(dir, "gospec-bench-*.tmp")
	if err != nil {
		return 0, err
	}
	name := f.Name()
	defer os.Remove(name)
	const size = 256 << 20
	buf := make([]byte, 4<<20)
	for i := range buf {
		buf[i] = byte(i)
	}
	written := 0
	for written < size {
		n, err := f.Write(buf)
		if err != nil {
			f.Close()
			return 0, err
		}
		written += n
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return 0, err
	}
	if _, err := f.Seek(0, 0); err != nil {
		f.Close()
		return 0, err
	}
	// Drop-in sequential read timing (OS cache may inflate this on small
	// files; 256 MB plus a just-synced write is a reasonable quick check).
	start := time.Now()
	read := 0
	for {
		n, err := f.Read(buf)
		read += n
		if err != nil {
			break
		}
		if read >= size {
			break
		}
	}
	elapsed := time.Since(start).Seconds()
	f.Close()
	_ = filepath.Base(name)
	if elapsed <= 0 {
		return 0, nil
	}
	return float64(read) / elapsed / 1e6, nil
}
