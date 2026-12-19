package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const rcloneVersion = "v1.76.1"
const rcloneSHA = "dd427474e0cdb8bf1461c742340c893f153ec7bede92e5c1c80659248ec1dfa8"

func exists(path string) bool { f, e := os.Stat(path); return e == nil && f.Mode().IsRegular() }

var httpClient = &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) > 8 || req.URL.Scheme != "https" {
		return errors.New("unsafe redirect")
	}
	return nil
}}

func get(url string, limit int64) ([]byte, error) {
	r, e := httpClient.Get(url)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("Download returned HTTP %d", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if e == nil && int64(len(b)) > limit {
		return nil, errors.New("Download exceeds size limit")
	}
	return b, e
}
func checkSHA(b []byte, expected string) error {
	h := sha256.Sum256(b)
	if !strings.EqualFold(hex.EncodeToString(h[:]), expected) {
		return errors.New("Dependency checksum mismatch. Installation stopped.")
	}
	return nil
}
func installRclone(base string) (string, error) {
	dir := filepath.Join(base, "bin", rcloneVersion+"-"+rcloneSHA[:12])
	path := filepath.Join(dir, "rclone.exe")
	if exists(path) {
		return path, nil
	}
	name := "rclone-" + rcloneVersion + "-windows-amd64.zip"
	url := "https://github.com/rclone/rclone/releases/download/" + rcloneVersion + "/"
	b, e := get(url+name, 150<<20)
	if e != nil {
		return "", e
	}
	if e = checkSHA(b, rcloneSHA); e != nil {
		return "", e
	}
	return extractRclone(b, strings.TrimSuffix(name, ".zip")+"/rclone.exe", path)
}

// Only the expected executable is extracted. Archive-controlled paths are never used as destinations.
func extractRclone(b []byte, member, path string) (string, error) {
	dir := filepath.Dir(path)
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	for _, f := range z.File {
		if f.Name != member {
			continue
		}
		if f.UncompressedSize64 > 200<<20 {
			return "", errors.New("Unexpected executable size")
		}
		r, e := f.Open()
		if e != nil {
			return "", e
		}
		tmp, e := os.CreateTemp(dir, "rclone-*.tmp")
		if e != nil {
			r.Close()
			return "", e
		}
		n := tmp.Name()
		defer os.Remove(n)
		nBytes, e := io.Copy(tmp, io.LimitReader(r, 201<<20))
		if e == nil && (nBytes > 200<<20 || uint64(nBytes) != f.UncompressedSize64) {
			e = errors.New("Invalid executable size")
		}
		r.Close()
		ce := tmp.Close()
		if e != nil {
			return "", e
		}
		if ce != nil {
			return "", ce
		}
		if e = os.Rename(n, path); e != nil {
			return "", e
		}
		return path, nil
	}
	return "", errors.New("rclone.exe missing from official archive")
}
