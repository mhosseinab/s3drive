//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func updateLogger() (*log.Logger, func()) {
	local := os.Getenv("LOCALAPPDATA")
	if local != "" {
		dir := filepath.Join(local, "OneClickS3Drive", "logs")
		if os.MkdirAll(dir, 0700) == nil {
			if f, err := os.OpenFile(filepath.Join(dir, "updates.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err == nil {
				return log.New(f, "", log.LstdFlags|log.LUTC), func() { f.Close() }
			}
		}
	}
	return log.New(os.Stderr, "", log.LstdFlags|log.LUTC), func() {}
}

func executableVersion(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := command(ctx, path, "--version")
	cmd.Env = cleanEnv(os.Environ())
	data, err := cmd.Output()
	if err != nil {
		return "", errors.New("executable version check failed")
	}
	v := strings.TrimSpace(string(data))
	if !isReleaseVersion(v) {
		return "", errors.New("invalid executable version")
	}
	return v, nil
}

// A failed check is advisory: keep mounting with the existing executable.
// Only a failed rollback needs user intervention.
func updateBeforeMount(exe string, c Config, args []string) (bool, error) {
	logger, closeLog := updateLogger()
	defer closeLog()
	exe, err := filepath.Abs(exe)
	if err != nil {
		logger.Print("update skipped: invalid executable path")
		return false, nil
	}
	unlock, busy, err := acquireMutex(`Local\S3Drive-Update-`+digest(strings.ToLower(exe)), 0)
	if err != nil {
		logger.Print("update skipped: cannot acquire update lock")
		return false, nil
	}
	if busy {
		return true, nil // The other launch is already handling the update.
	}
	defer unlock()
	if driveUsed(c.Drive) {
		return false, nil
	}
	info, err := os.Lstat(exe)
	if err != nil || !info.Mode().IsRegular() {
		logger.Print("update skipped: executable is not a regular file")
		return false, nil
	}
	status, closeStatus := progressWindow(c)
	defer closeStatus()
	status(stageUpdate)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	pkg, err := downloadUpdate(ctx, version, fetchUpdate)
	cancel()
	if err != nil {
		logger.Printf("update skipped: %v", err)
		return false, nil
	}
	if pkg == nil {
		logger.Printf("no newer stable release (current %s)", version)
		return false, nil
	}
	if driveUsed(c.Drive) {
		logger.Print("update deferred: drive already mounted")
		return false, nil
	}
	current, err := executableVersion(exe)
	if err != nil || !newerRelease(current, pkg.tag) {
		logger.Print("update skipped: executable changed or is already current")
		return false, nil
	}
	// Stage on the same filesystem as the original; no elevation, helper
	// download, config rewrite, or changes to the rclone cache are needed.
	f, err := os.CreateTemp(filepath.Dir(exe), ".s3drive-update-*.exe")
	if err != nil {
		logger.Printf("update skipped: cannot write executable directory: %v", err)
		return false, nil
	}
	staged := f.Name()
	defer os.Remove(staged)
	n, err := f.Write(pkg.bin)
	if err == nil && n != len(pkg.bin) {
		err = errors.New("short update write")
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		logger.Printf("update skipped: cannot stage executable: %v", err)
		return false, nil
	}
	if actual, err := executableVersion(staged); err != nil || actual != pkg.tag {
		logger.Print("update skipped: staged executable version does not match release")
		return false, nil
	}
	if driveUsed(c.Drive) {
		logger.Print("update deferred: drive already mounted")
		return false, nil
	}
	backup := exe + ".previous"
	if err := os.Remove(backup); err != nil && !os.IsNotExist(err) {
		logger.Printf("update skipped: previous executable still in use: %v", err)
		return false, nil
	}
	// Preserve the original invocation and skip a redundant update check on
	// the child. This override only affects that launch, not its JSON.
	nextArgs := append(append([]string(nil), args...), "--auto-update=false")
	err = swapExecutable(exe, staged, backup, func() error {
		cmd := command(context.Background(), exe, nextArgs...)
		if err := cmd.Start(); err != nil {
			return err
		}
		_ = cmd.Process.Release()
		return nil
	})
	if err != nil {
		logger.Printf("update failed: %v", err)
		var recovery *updateRecoveryError
		if errors.As(err, &recovery) {
			return false, fmt.Errorf("Update failed: %w", recovery)
		}
		return false, nil
	}
	logger.Printf("updated %s to %s; previous executable retained", version, pkg.tag)
	return true, nil
}
