package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseVersions(t *testing.T) {
	for _, tc := range []struct {
		current, candidate string
		want               bool
	}{
		{"v0.2.9", "v0.2.10", true},
		{"v1.0.0", "v0.9.9", false},
		{"v1.0.0", "v1.0.0", false},
		{"dev", "v1.0.0", false},
		{"v1.0.0", "v1.1.0-beta", false},
		{"v1.0.0", "v01.1.0", false},
		{"v1.0.0", "v1.1.0/../../other", false},
	} {
		if newerRelease(tc.current, tc.candidate) != tc.want {
			t.Fatal("wrong version comparison", tc)
		}
	}
}

func TestAutoUpdateConfig(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"bucket":"demo-bucket","access_key_id":"key","secret_access_key":"secret","auto_update":false}`)
	if err := os.WriteFile(filepath.Join(dir, "s3-drive.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parseOptions(nil, dir, emptyEnv)
	if err != nil || updateEnabled(o.Config) {
		t.Fatal("auto_update=false not respected", err)
	}
	p, err := parseOptions([]string{"--auto-update=true"}, dir, emptyEnv)
	if err != nil || !updateEnabled(p.Config) || mountIdentity(p.Config) != mountIdentity(o.Config) {
		t.Fatal("update CLI override or identity mismatch", err)
	}
	if !updateEnabled(Config{}) {
		t.Fatal("auto update should default to enabled")
	}
}

func TestUpdateChecksumAndAssetSelection(t *testing.T) {
	h := sha256.Sum256([]byte("binary"))
	sum := hex.EncodeToString(h[:])
	if got, err := checksumForExe([]byte(sum + "  S3Drive.exe\r\n")); err != nil || got != sum {
		t.Fatal("valid checksum not parsed", err)
	}
	for _, data := range []string{"bad  S3Drive.exe", sum + "  other.exe", sum + " S3Drive.exe\n" + sum + " S3Drive.exe"} {
		if _, err := checksumForExe([]byte(data)); err == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
	if err := verifyReleaseAsset([]byte("binary"), releaseAsset{Size: 6, Digest: "sha256:" + sum}); err != nil {
		t.Fatal(err)
	}
	if err := verifyReleaseAsset([]byte("binary"), releaseAsset{Size: 6, Digest: "sha256:" + strings.Repeat("0", 64)}); err == nil {
		t.Fatal("digest mismatch accepted")
	}
	if trustedUpdateHost("github.com.evil.example") || !trustedUpdateHost("release-assets.githubusercontent.com") {
		t.Fatal("incorrect redirect host policy")
	}
}

func TestDownloadUpdateRejection(t *testing.T) {
	bin := []byte("not an executable")
	sum := strings.Repeat("0", 64)
	manifest := []byte(sum + "  S3Drive.exe\n")
	r := githubRelease{Tag: "v0.3.0", Assets: []releaseAsset{
		{Name: "S3Drive.exe", State: "uploaded", Size: int64(len(bin))},
		{Name: "SHA256SUMS.txt", State: "uploaded", Size: int64(len(manifest))},
	}}
	fetch := func(_ context.Context, url string, _ int64) ([]byte, error) {
		switch url {
		case releaseAPI:
			return json.Marshal(r)
		case releaseDownload + r.Tag + "/S3Drive.exe":
			return bin, nil
		case releaseDownload + r.Tag + "/SHA256SUMS.txt":
			return manifest, nil
		default:
			t.Fatal("unexpected URL", url)
			return nil, errors.New("unexpected URL")
		}
	}
	if _, err := downloadUpdate(context.Background(), "v0.2.3", fetch); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatal("checksum mismatch not rejected", err)
	}
	h := sha256.Sum256(bin)
	manifest = []byte(hex.EncodeToString(h[:]) + "  S3Drive.exe\n")
	if _, err := downloadUpdate(context.Background(), "v0.2.3", fetch); err == nil || !strings.Contains(err.Error(), "Windows executable") {
		t.Fatal("invalid PE not rejected", err)
	}
	r.Prerelease = true
	if p, err := downloadUpdate(context.Background(), "v0.2.3", fetch); err != nil || p != nil {
		t.Fatal("prerelease should be skipped", err)
	}
	r.Prerelease = false
	if p, err := downloadUpdate(context.Background(), "v0.3.1", fetch); err != nil || p != nil {
		t.Fatal("downgrade should be skipped", err)
	}
}

func TestSwapExecutableRollback(t *testing.T) {
	dir := t.TempDir()
	exe, staged, backup := filepath.Join(dir, "app.exe"), filepath.Join(dir, "new.exe"), filepath.Join(dir, "app.exe.previous")
	if err := os.WriteFile(exe, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := swapExecutable(exe, staged, backup, func() error { return errors.New("start failed") }); err == nil {
		t.Fatal("expected start failure")
	}
	if got, err := os.ReadFile(exe); err != nil || string(got) != "old" {
		t.Fatal("original not restored", err)
	}
	if err := swapExecutable(exe, staged, backup, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(exe); err != nil || string(got) != "new" {
		t.Fatal("update not installed", err)
	}
	if got, err := os.ReadFile(backup); err != nil || string(got) != "old" {
		t.Fatal("backup missing", err)
	}
}
