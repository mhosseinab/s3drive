//go:build windows

package main

import (
	"fmt"
	"log"
	"time"
	"unsafe"
)

// Observe disk pressure without interrupting the mount or touching cached data.
func monitorMount(c Config, cache, logPath string, offset int64, logger *log.Logger, done <-chan error) error {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	reserve, _ := cacheSizeBytes(c.CacheMinFreeSpace)
	var last queueSnapshot
	var warned bool
	var lastReport time.Time
	warningDone := make(chan struct{}, 1)
	warningActive := false
	for {
		last = readQueue(logPath, &offset, last)
		free, _, ok := diskSpace(cache)
		if time.Since(lastReport) >= time.Minute || (ok && free < reserve && !warned) {
			if ok {
				logger.Printf("cache free_bytes=%d target_bytes=%d", free, reserve)
			}
			if !last.At.IsZero() {
				logger.Printf("last observed queue: queued=%d uploading=%d at=%s", last.Queued, last.Uploading, last.At.Format(time.RFC3339))
			}
			lastReport = time.Now()
		}
		if ok && free < reserve && !warned && !warningActive {
			warned, warningActive = true, true
			logger.Print("LOW CACHE SPACE: stop copying new files; keep mount running for pending uploads")
			msg := fmt.Sprintf("Drive %s: local cache disk has only %.1f GiB free. Stop copying new files, free local disk space, and leave the drive connected so pending uploads can finish. Do not delete the S3Drive cache.", c.Drive, float64(free)/(1<<30))
			go func() {
				messageBox.Call(0, uintptr(unsafe.Pointer(utf(msg))), uintptr(unsafe.Pointer(utf("S3Drive - Low disk space"))), 0x30|0x10000)
				warningDone <- struct{}{}
			}()
		}
		if ok && free >= reserve && free-reserve >= 1<<30 {
			warned = false
		}
		select {
		case err := <-done:
			return err
		case <-warningDone:
			warningActive = false
		case <-ticker.C:
		}
	}
}
