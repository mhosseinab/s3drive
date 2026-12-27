//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

func isFixedLocalPath(path string) bool {
	volume := filepath.VolumeName(path)
	if !filepath.IsAbs(path) || len(volume) != 2 || volume[1] != ':' {
		return false
	}
	root := utf(volume + `\`)
	t, _, _ := kernel32.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(root)))
	return t == 3 // DRIVE_FIXED; no network or removable drives.
}

func prepareLocalCache(path, mountDrive string) error {
	if !isFixedLocalPath(path) || strings.EqualFold(filepath.VolumeName(path), mountDrive) {
		return fmt.Errorf("Cache must be on a local fixed disk, not the mounted drive.")
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return fmt.Errorf("Cannot create cache directory: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("Cannot resolve cache directory: %w", err)
	}
	if !isFixedLocalPath(resolved) || strings.EqualFold(filepath.VolumeName(resolved), mountDrive) {
		return fmt.Errorf("Cache directory resolves to a non-local or mounted drive.")
	}
	return nil
}
