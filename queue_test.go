package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadQueue(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mount.log")
	old := "2026/12/26 11:47:10 INFO  : S3 bucket demo: vfs cache: cleaned: objects 15 (was 15) in use 15, to upload 11, uploading 4, total size 9.381Gi (was 9.381Gi)\n"
	newLine := "2026/12/26 11:48:10 INFO  : S3 bucket demo: vfs cache: cleaned: objects 17 (was 17) in use 17, to upload 12, uploading 2, total size 13.096Gi (was 13.096Gi)\n"
	if err := os.WriteFile(p, []byte(old+newLine[:len(newLine)-1]), 0600); err != nil {
		t.Fatal(err)
	}
	offset := int64(len(old))
	q := readQueue(p, &offset, queueSnapshot{})
	if !q.At.IsZero() || offset != int64(len(old)) {
		t.Fatal("partial line consumed")
	}
	if err := os.WriteFile(p, []byte(old+newLine), 0600); err != nil {
		t.Fatal(err)
	}
	q = readQueue(p, &offset, q)
	if q.Queued != 12 || q.Uploading != 2 || q.At.IsZero() || offset != int64(len(old+newLine)) {
		t.Fatal("queue snapshot not parsed")
	}
}
