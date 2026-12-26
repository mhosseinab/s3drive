//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func diskSpace(path string) (free, total uint64, ok bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, false
	}
	var totalFree uint64
	r, _, _ := kernel32.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&totalFree)))
	return free, total, r != 0
}

type windowsVersion struct {
	Size, Major, Minor, Build, Platform uint32
	ServicePack                         [128]uint16
}

func diagnosticsMetadata(base string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "S3Drive support diagnostics\nCollected (UTC): %s\nLauncher version: %s\nGo runtime: %s\nPlatform: %s/%s\n", time.Now().UTC().Format(time.RFC3339), version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	v := windowsVersion{}
	v.Size = uint32(unsafe.Sizeof(v))
	proc := syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion")
	if proc.Find() == nil {
		if status, _, _ := proc.Call(uintptr(unsafe.Pointer(&v))); status == 0 {
			fmt.Fprintf(&b, "Windows version: %d.%d.%d\n", v.Major, v.Minor, v.Build)
		}
	}
	fmt.Fprintf(&b, "Expected rclone: %s\nCached rclone present: %t\nWinFsp detected: %t\n", rcloneVersion, exists(filepath.Join(base, "bin", rcloneVersion+"-"+rcloneSHA[:12], "rclone.exe")), winfspPresent())
	if free, total, ok := diskSpace(base); ok {
		fmt.Fprintf(&b, "Cache volume free bytes: %d\nCache volume total bytes: %d\n", free, total)
	} else {
		fmt.Fprintln(&b, "Cache volume space unavailable.")
	}
	fmt.Fprintln(&b, "Configuration, credentials files, environment, keys and cached content are not collected. Existing rclone logs are included as recorded, not guaranteed secret-free.")
	return b.String()
}

func exportDiagnostics(output string) (string, error) {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return "", fmt.Errorf("Windows LOCALAPPDATA is missing")
	}
	base := filepath.Join(local, "OneClickS3Drive")
	var f *os.File
	var err error
	if output == "" {
		f, err = os.CreateTemp("", "S3Drive-diagnostics-"+time.Now().Format("20060102-150405")+"-*.zip")
	} else {
		output, err = filepath.Abs(output)
		if err != nil {
			return "", err
		}
		f, err = os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	}
	if err != nil {
		return "", err
	}
	path := f.Name()
	err = writeDiagnostics(f, filepath.Join(base, "logs"), diagnosticsMetadata(base))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func revealDiagnostics(path string) {
	_ = exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), "/select,", path).Start()
}
