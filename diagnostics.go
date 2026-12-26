package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// writeDiagnostics streams a snapshot of every regular .log file, without
// touching configuration, caches, keys, or the running mount.
func writeDiagnostics(dst io.Writer, logsDir, metadata string) error {
	z := zip.NewWriter(dst)
	var notes strings.Builder
	fmt.Fprintln(&notes, metadata)
	fmt.Fprintln(&notes, "Logs are snapshots of their lengths when opened. Entries may include private file names, server addresses or other sensitive information. Review before sharing.")
	var count int
	info, err := os.Lstat(logsDir)
	if err != nil {
		fmt.Fprintln(&notes, "Log directory unavailable:", err)
	} else if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintln(&notes, "Log directory is not a regular directory; skipped.")
	} else {
		entries, err := os.ReadDir(logsDir)
		if err != nil {
			fmt.Fprintln(&notes, "Cannot list logs:", err)
		}
		for _, entry := range entries {
			if !strings.HasSuffix(strings.ToLower(entry.Name()), ".log") {
				continue
			}
			if !entry.Type().IsRegular() {
				fmt.Fprintln(&notes, "Skipped non-regular log:", entry.Name())
				continue
			}
			if err := snapshotLog(z, logsDir, entry.Name()); err != nil {
				fmt.Fprintln(&notes, "Incomplete or unavailable log:", entry.Name(), err)
				continue
			}
			count++
		}
	}
	fmt.Fprintf(&notes, "Complete log snapshots: %d\n", count)
	w, err := z.Create("diagnostics.txt")
	if err == nil {
		_, err = io.WriteString(w, notes.String())
	}
	if closeErr := z.Close(); err == nil {
		err = closeErr
	}
	return err
}

func snapshotLog(z *zip.Writer, dir, name string) error {
	p := filepath.Join(dir, name)
	info, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file")
	}
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return fmt.Errorf("log changed while opening")
	}
	h := &zip.FileHeader{Name: "logs/" + name, Method: zip.Deflate}
	h.SetModTime(opened.ModTime())
	w, err := z.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.CopyN(w, f, opened.Size())
	return err
}

func redactKnownSecrets(s string, c Config) string {
	for _, secret := range []string{c.SecretAccessKey, c.SessionToken, c.Password, c.AccessKeyID} {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "[redacted]")
		}
	}
	return s
}

func diagnosticLogLevel(args []string, debug bool) []string {
	if debug {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--log-level" {
				args[i+1] = "DEBUG"
				break
			}
		}
	}
	return args
}
