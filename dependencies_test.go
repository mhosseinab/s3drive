package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestChecksum(t *testing.T) {
	b := []byte("sample")
	sum := fmt.Sprintf("%x", sha256.Sum256(b))
	if err := checkSHA(b, sum); err != nil {
		t.Fatal(err)
	}
	if checkSHA([]byte("wrong"), sum) == nil {
		t.Fatal("accepted corrupt data")
	}
}
func TestExtractOnlyExpectedMember(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{"../../escape.exe", "version/rclone.exe"} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte("test binary")); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "bin", "rclone.exe")
	if _, err := extractRclone(buf.Bytes(), "version/rclone.exe", path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "test binary" {
		t.Fatal("extraction failed")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.exe")); !os.IsNotExist(err) {
		t.Fatal("unexpected file")
	}
	if _, err := extractRclone(buf.Bytes(), "absent.exe", filepath.Join(dir, "other.exe")); err == nil {
		t.Fatal("accepted absent member")
	}
}
