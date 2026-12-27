//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"
)

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	os.Exit(entry())
}
func entry() int {
	exe, err := os.Executable()
	if err != nil {
		alert(err.Error())
		return 1
	}
	o, err := parseOptions(os.Args[1:], filepath.Dir(exe), os.Getenv)
	if err != nil {
		report(err.Error(), true)
		return 1
	}
	switch {
	case o.Help:
		report(usage, false)
	case o.Version:
		report(version, false)
	case o.Diagnostics:
		path, err := exportDiagnostics(o.DiagnosticsOutput, o.DiagnosticsCacheDir)
		if err != nil {
			report("Cannot export diagnostics: "+err.Error(), true)
			return 1
		}
		if o.DiagnosticsOutput == "" {
			revealDiagnostics(path)
		}
		report("Diagnostics saved to:\n"+path+"\n\nLogs may contain private file names and server details. Share privately.", false)
	case o.Check:
		report("Configuration is valid.", false)
	default:
		if updateEnabled(o.Config) && !driveUsed(o.Config.Drive) && isReleaseVersion(version) {
			handled, err := updateBeforeMount(exe, o.Config, os.Args[1:])
			if err != nil {
				report(err.Error(), true)
				return 1
			}
			if handled {
				return 0
			}
		}
		if err := run(o.Config, o.Debug); err != nil {
			report(err.Error(), true)
			return 1
		}
	}
	return 0
}

// CLI output is written to a redirected stream or attached parent console if available.
// GUI launches fall back to a message box.
func report(s string, failure bool) {
	if len(os.Args) > 1 {
		out := os.Stdout
		if failure {
			out = os.Stderr
		}
		if info, err := out.Stat(); err == nil && info.Mode()&os.ModeCharDevice == 0 {
			if _, err = fmt.Fprintln(out, s); err == nil {
				return
			}
		}
		attached, _, _ := kernel32.NewProc("AttachConsole").Call(0xffffffff)
		if attached != 0 {
			if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
				fmt.Fprintln(f, s)
				f.Close()
				return
			}
		}
	}
	if failure {
		alert(s)
		return
	}
	messageBox.Call(0, uintptr(unsafe.Pointer(utf(s))), uintptr(unsafe.Pointer(utf("S3 Drive"))), 0x40)
}
