//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func run(c Config) error {
	var e error
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return errors.New("Windows LOCALAPPDATA is missing.")
	}
	base := filepath.Join(local, "OneClickS3Drive")
	if e = os.MkdirAll(base, 0700); e != nil {
		return e
	}
	// The cache identity is stable across secret and token refresh; endpoint and bucket remain isolated.
	id := cacheIdentity(c)
	name := `Local\S3Drive-` + mountIdentity(c)
	same, busy, e := acquireMutex(name, 0)
	if e != nil {
		return e
	}
	if busy {
		if driveUsed(c.Drive) {
			openDrive(c.Drive)
			return nil
		}
		return errors.New("S3 Drive is already connecting. Try again shortly.")
	}
	defer same()
	driveLock, busy, e := acquireMutex(`Local\S3Drive-Letter-`+c.Drive[:1], 0)
	if e != nil {
		return e
	}
	if !busy {
		defer driveLock()
	}
	if busy || driveUsed(c.Drive) {
		return fmt.Errorf("Drive %s is already in use. Choose another drive letter.", c.Drive)
	}
	status, closeStatus := progressWindow(c)
	defer closeStatus()
	status(stageSoftware)
	// Separate installation lock prevents races between different buckets.
	unlock, _, e := acquireMutex(`Local\OneClickS3Drive-Install`, 0xffffffff)
	if e != nil {
		return e
	}
	rclone, e := installRclone(base)
	if e == nil {
		status(stageDriver)
		e = installWinfsp()
	}
	unlock()
	if e != nil {
		return fmt.Errorf("Dependency installation failed:\n%w", e)
	}
	var password string
	if c.Backend != "s3" && c.Password != "" {
		// Pass plaintext via stdin, never in the child process arguments.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		obscure := command(ctx, rclone, "obscure", "-", "--config", "NUL")
		obscure.Env = cleanEnv(os.Environ())
		obscure.Stdin = strings.NewReader(c.Password + "\n")
		out, err := obscure.Output()
		cancel()
		if err != nil || len(strings.TrimSpace(string(out))) == 0 {
			return errors.New("Cannot prepare file server password.")
		}
		password = strings.TrimSpace(string(out))
	}
	env := envFor(c, os.Environ(), password)
	cache := filepath.Join(base, "cache", id)
	if *c.ReadOnly {
		cache += "-ro"
	}
	logs := filepath.Join(base, "logs")
	if e = os.MkdirAll(logs, 0700); e != nil {
		return e
	}
	logPath := filepath.Join(logs, id+".log")
	status(stageAccess)
	// Validate list access to the configured remote, not the whole account.
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	probe := command(ctx, rclone, probeArgs(c, logPath)...)
	probe.Env = env
	probe.Stdout = io.Discard
	probe.Stderr = io.Discard
	e = probe.Run()
	cancel()
	if e != nil {
		return fmt.Errorf("Cannot access %s storage. Check credentials, server address, remote path or bucket, trust settings, permissions and network.\n\nLog: %s", strings.ToUpper(c.Backend), logPath)
	}
	if driveUsed(c.Drive) {
		return fmt.Errorf("Drive %s became occupied. Choose another letter.", c.Drive)
	}
	args := mountArgs(c, cache, logPath)
	status(stageMount)
	p := command(context.Background(), rclone, args...)
	p.Env = env
	if e = p.Start(); e != nil {
		return e
	}
	done := make(chan error, 1)
	go func() { done <- p.Wait() }()
	deadline := time.NewTimer(45 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case e := <-done:
			return fmt.Errorf("Mount stopped before it was ready (%v).\nLog: %s", e, logPath)
		case <-deadline.C:
			_ = p.Process.Kill()
			<-done
			return fmt.Errorf("Drive did not appear in time.\nLog: %s", logPath)
		case <-ticker.C:
			if driveUsed(c.Drive) {
				closeStatus()
				openDrive(c.Drive)
				ticker.Stop()
				deadline.Stop()
				e = <-done
				if e != nil {
					return fmt.Errorf("Remote drive disconnected unexpectedly.\nLog: %s", logPath)
				}
				return nil
			}
		}
	}
}
