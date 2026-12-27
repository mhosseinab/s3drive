package main

import (
	"bufio"
	"io"
	"os"
	"regexp"
	"strconv"
	"time"
)

type queueSnapshot struct {
	Queued, Uploading int
	At                time.Time
}

var queuePattern = regexp.MustCompile(`^([0-9]{4}/[0-9]{2}/[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}) .*vfs cache: cleaned:.*to upload ([0-9]+), uploading ([0-9]+),`)

// Only consume new complete lines from this mount's append-only rclone log.
// Cap each read and skip oversized lines; never load the whole log into RAM.
func readQueue(path string, offset *int64, last queueSnapshot) queueSnapshot {
	f, err := os.Open(path)
	if err != nil {
		return last
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return last
	}
	if info.Size() < *offset {
		*offset = 0
		last = queueSnapshot{}
	}
	const limit = 256 << 10
	if info.Size()-*offset > limit {
		*offset = info.Size() - limit
		if _, err := f.Seek(*offset, io.SeekStart); err != nil {
			return last
		}
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadSlice('\n')
			*offset += int64(len(line))
			if err != bufio.ErrBufferFull {
				break
			}
		}
	}
	if _, err := f.Seek(*offset, io.SeekStart); err != nil {
		return last
	}
	r := bufio.NewReader(io.LimitReader(f, limit))
	for {
		line, err := r.ReadSlice('\n')
		if err == io.EOF {
			break // Keep the offset at the start of the incomplete line.
		}
		*offset += int64(len(line))
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			break
		}
		m := queuePattern.FindSubmatch(line)
		if m == nil {
			continue
		}
		at, err := time.ParseInLocation("2006/01/02 15:04:05", string(m[1]), time.Local)
		q, qe := strconv.Atoi(string(m[2]))
		u, ue := strconv.Atoi(string(m[3]))
		if err == nil && qe == nil && ue == nil {
			last = queueSnapshot{Queued: q, Uploading: u, At: at}
		}
	}
	return last
}
