package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const releaseAPI = "https://api.github.com/repos/mhosseinab/s3drive/releases/latest"
const releaseDownload = "https://github.com/mhosseinab/s3drive/releases/download/"

var releaseVersionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func releaseVersion(s string) ([3]uint64, bool) {
	var v [3]uint64
	m := releaseVersionPattern.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	for i := range v {
		n, err := strconv.ParseUint(m[i+1], 10, 64)
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func isReleaseVersion(s string) bool {
	_, ok := releaseVersion(s)
	return ok
}

func newerRelease(current, candidate string) bool {
	a, ok := releaseVersion(current)
	b, valid := releaseVersion(candidate)
	if !ok || !valid || !strings.HasPrefix(candidate, "v") {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return b[i] > a[i]
		}
	}
	return false
}

func updateEnabled(c Config) bool {
	return c.AutoUpdate == nil || *c.AutoUpdate
}

type releaseAsset struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

type githubRelease struct {
	Tag        string         `json:"tag_name"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
}

type updatePackage struct {
	tag string
	bin []byte
}

type updateFetch func(context.Context, string, int64) ([]byte, error)

func trustedUpdateHost(host string) bool {
	switch strings.ToLower(host) {
	case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
		return true
	}
	return false
}

var updateHTTP = &http.Client{
	Timeout: 20 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 || req.URL.Scheme != "https" || req.URL.User != nil || !trustedUpdateHost(req.URL.Hostname()) || (req.URL.Port() != "" && req.URL.Port() != "443") {
			return errors.New("untrusted update redirect")
		}
		return nil
	},
}

func fetchUpdate(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("invalid update URL")
	}
	req.Header.Set("User-Agent", "S3Drive/"+version)
	if address == releaseAPI {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	resp, err := updateHTTP.Do(req)
	if err != nil {
		// Avoid printing signed redirect URLs or proxy details in support logs.
		return nil, errors.New("GitHub update connection failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub update HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return nil, errors.New("update exceeds size limit")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("incomplete or oversized update download")
	}
	return data, nil
}

func checksumForExe(data []byte) (string, error) {
	var digest string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != "S3Drive.exe" {
			continue
		}
		b, err := hex.DecodeString(fields[0])
		if err != nil || len(b) != sha256.Size || digest != "" {
			return "", errors.New("invalid or duplicate S3Drive.exe checksum")
		}
		digest = strings.ToLower(fields[0])
	}
	if digest == "" {
		return "", errors.New("S3Drive.exe checksum missing")
	}
	return digest, nil
}

func findReleaseAsset(r githubRelease, name string) (releaseAsset, error) {
	var found releaseAsset
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		if found.Name != "" || a.State != "uploaded" || a.Size <= 0 {
			return releaseAsset{}, errors.New("invalid or duplicate release asset")
		}
		found = a
	}
	if found.Name == "" {
		return found, fmt.Errorf("release asset %s missing", name)
	}
	return found, nil
}

func verifyReleaseAsset(data []byte, asset releaseAsset) error {
	if int64(len(data)) != asset.Size {
		return errors.New("release asset size mismatch")
	}
	if asset.Digest != "" {
		h := sha256.Sum256(data)
		if !strings.EqualFold(asset.Digest, "sha256:"+hex.EncodeToString(h[:])) {
			return errors.New("GitHub asset digest mismatch")
		}
	}
	return nil
}

// Only the fixed repository, a newer stable tag, and the two expected assets
// are accepted. URLs returned by release metadata are deliberately not used.
func downloadUpdate(ctx context.Context, current string, fetch updateFetch) (*updatePackage, error) {
	if !isReleaseVersion(current) {
		return nil, nil
	}
	raw, err := fetch(ctx, releaseAPI, 1<<20)
	if err != nil {
		return nil, err
	}
	var r githubRelease
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, errors.New("invalid GitHub release metadata")
	}
	if r.Draft || r.Prerelease || !newerRelease(current, r.Tag) {
		return nil, nil
	}
	exe, err := findReleaseAsset(r, "S3Drive.exe")
	if err != nil {
		return nil, err
	}
	manifest, err := findReleaseAsset(r, "SHA256SUMS.txt")
	if err != nil {
		return nil, err
	}
	const maxExe = 64 << 20
	const maxManifest = 64 << 10
	if exe.Size > maxExe || manifest.Size > maxManifest {
		return nil, errors.New("release assets exceed size limits")
	}
	base := releaseDownload + r.Tag + "/"
	sums, err := fetch(ctx, base+manifest.Name, maxManifest)
	if err != nil {
		return nil, err
	}
	if err := verifyReleaseAsset(sums, manifest); err != nil {
		return nil, err
	}
	expected, err := checksumForExe(sums)
	if err != nil {
		return nil, err
	}
	bin, err := fetch(ctx, base+exe.Name, maxExe)
	if err != nil {
		return nil, err
	}
	if err := verifyReleaseAsset(bin, exe); err != nil {
		return nil, err
	}
	h := sha256.Sum256(bin)
	if hex.EncodeToString(h[:]) != expected {
		return nil, errors.New("S3Drive update checksum mismatch")
	}
	p, err := pe.NewFile(bytes.NewReader(bin))
	if err != nil {
		return nil, errors.New("update is not a Windows executable")
	}
	defer p.Close()
	if p.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || p.Characteristics&pe.IMAGE_FILE_DLL != 0 || p.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 {
		return nil, errors.New("update is not a Windows x64 application")
	}
	return &updatePackage{tag: r.Tag, bin: bin}, nil
}

type updateRecoveryError struct {
	backup string
}

func (e *updateRecoveryError) Error() string {
	return "Automatic update could not restore the executable. Your configuration and cache are unchanged. Restore the previous EXE from: " + e.backup
}

// Move the original aside before installing the verified sibling file. A
// Windows process can normally rename its running image, but cannot overwrite
// it directly. Preserve the backup if rollback itself fails.
func swapExecutable(exe, staged, backup string, start func() error) error {
	if err := os.Rename(exe, backup); err != nil {
		return fmt.Errorf("cannot move previous executable: %w", err)
	}
	if err := os.Rename(staged, exe); err != nil {
		if restore := os.Rename(backup, exe); restore != nil {
			return &updateRecoveryError{backup: backup}
		}
		return fmt.Errorf("cannot install update: %w", err)
	}
	if err := start(); err != nil {
		if move := os.Rename(exe, staged); move != nil {
			return &updateRecoveryError{backup: backup}
		}
		if restore := os.Rename(backup, exe); restore != nil {
			return &updateRecoveryError{backup: backup}
		}
		return fmt.Errorf("cannot start update: %w", err)
	}
	return nil
}
