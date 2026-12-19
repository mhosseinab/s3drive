//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const winfspURL = "https://github.com/winfsp/winfsp/releases/download/v2.1/winfsp-2.1.25156.msi"
const winfspSHA = "073a70e00f77423e34bed98b86e600def93393ba5822204fac57a29324db9f7a"

var user32 = syscall.NewLazyDLL("user32.dll")
var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var shell32 = syscall.NewLazyDLL("shell32.dll")
var messageBox = user32.NewProc("MessageBoxW")
var getDrives = kernel32.NewProc("GetLogicalDrives")
var createMutex = kernel32.NewProc("CreateMutexW")
var shellExecuteEx = shell32.NewProc("ShellExecuteExW")
var waitObject = kernel32.NewProc("WaitForSingleObject")
var exitCode = kernel32.NewProc("GetExitCodeProcess")
var releaseMutex = kernel32.NewProc("ReleaseMutex")
var closeHandle = kernel32.NewProc("CloseHandle")

func utf(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func command(ctx context.Context, exe string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, exe, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}
func systemExe(name string) string { return filepath.Join(os.Getenv("SystemRoot"), "System32", name) }
func winfspPresent() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, view := range []string{"/reg:32", "/reg:64"} {
		b, e := command(ctx, systemExe("reg.exe"), "query", `HKLM\SOFTWARE\WinFsp`, "/v", "InstallDir", view).Output()
		if e != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			i := strings.Index(line, "REG_SZ")
			if i < 0 {
				continue
			}
			p := strings.TrimSpace(line[i+len("REG_SZ"):])
			if exists(filepath.Join(p, "bin", "winfsp-x64.dll")) || exists(filepath.Join(p, "bin", "amd64", "winfsp-x64.dll")) {
				return true
			}
		}
	}
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if base != "" && exists(filepath.Join(base, "WinFsp", "bin", "winfsp-x64.dll")) {
			return true
		}
	}
	return false
}

// Elevate only the MSI, not the drive-mount process, so the drive is visible in Explorer.
type shellInfo struct {
	Size                              uint32
	Mask                              uint32
	Hwnd                              uintptr
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance                          uintptr
	IDList                            uintptr
	Class                             *uint16
	ClassKey                          uintptr
	HotKey                            uint32
	Icon                              uintptr
	Process                           uintptr
}

func installWinfsp() error {
	if winfspPresent() {
		return nil
	}
	b, e := get(winfspURL, 50<<20)
	if e != nil {
		return e
	}
	if e = checkSHA(b, winfspSHA); e != nil {
		return e
	}
	dir, e := os.MkdirTemp("", "s3drive-winfsp-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "winfsp.msi")
	if e = os.WriteFile(p, b, 0600); e != nil {
		return e
	}
	// The MSI's pinned digest is sourced from Microsoft's WinGet manifest.
	s := shellInfo{Mask: 0x40 | 0x400, Verb: utf("runas"), File: utf(systemExe("msiexec.exe")), Parameters: utf(`/i "` + p + `" /passive /norestart`), Show: 1}
	s.Size = uint32(unsafe.Sizeof(s))
	r, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(&s)))
	if r == 0 {
		return fmt.Errorf("WinFsp installation was cancelled or failed: %v", err)
	}
	if s.Process == 0 {
		return errors.New("Installer process unavailable")
	}
	defer closeHandle.Call(s.Process)
	w, _, _ := waitObject.Call(s.Process, 0xffffffff)
	if w != 0 {
		return errors.New("Cannot wait for WinFsp installer")
	}
	var code uint32
	ok, _, _ := exitCode.Call(s.Process, uintptr(unsafe.Pointer(&code)))
	if ok == 0 {
		return errors.New("Cannot read installer result")
	}
	if code == 3010 || code == 1641 {
		return errors.New("WinFsp was installed. Restart Windows, then open S3Drive.exe again.")
	}
	if code != 0 {
		return fmt.Errorf("WinFsp installer failed (code %d).", code)
	}
	if !winfspPresent() {
		return errors.New("WinFsp installation not detected. Restart Windows and try again.")
	}
	return nil
}
func driveUsed(d string) bool {
	m, _, _ := getDrives.Call()
	return m == 0 || m&(1<<uint(d[0]-'A')) != 0
}
func openDrive(d string) {
	_ = exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), d+`\`).Start()
}

// Mutex ownership is tied to the calling OS thread. Callers must lock that thread.
func acquireMutex(name string, timeout uintptr) (func(), bool, error) {
	h, _, err := createMutex.Call(0, 0, uintptr(unsafe.Pointer(utf(name))))
	if h == 0 {
		return nil, false, fmt.Errorf("Cannot create Windows lock: %v", err)
	}
	w, _, err := waitObject.Call(h, timeout)
	if w == 0 || w == 0x80 {
		return func() { releaseMutex.Call(h); closeHandle.Call(h) }, false, nil
	}
	closeHandle.Call(h)
	if w == 0x102 {
		return nil, true, nil
	}
	return nil, false, fmt.Errorf("Cannot acquire Windows lock: %v", err)
}
