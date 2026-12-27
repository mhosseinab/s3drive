//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Exercise renaming a running Windows image without touching a real install.
func TestRunningExecutableSwap(t *testing.T) {
	if os.Getenv("S3DRIVE_TEST_SWAP_CHILD") == "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		if err := swapExecutable(exe, exe+".new", exe+".previous", func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "swap-test.exe")
	if err := os.WriteFile(exe, bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe+".new", []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestRunningExecutableSwap$")
	cmd.Env = append(os.Environ(), "S3DRIVE_TEST_SWAP_CHILD=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Windows running-image replacement failed: %v: %s", err, out)
	}
	if got, err := os.ReadFile(exe); err != nil || string(got) != "replacement" {
		t.Fatal("replacement missing", err)
	}
	if got, err := os.Stat(exe + ".previous"); err != nil || got.Size() != int64(len(bin)) {
		t.Fatal("previous executable missing", err)
	}
}
