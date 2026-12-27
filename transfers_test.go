package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestTransferConfig(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"bucket":"demo-bucket","access_key_id":"key","secret_access_key":"secret","transfers":3,"retries":8,"low_level_retries":15,"retries_sleep":"7s","timeout":"4m","connect_timeout":"25s","s3_upload_concurrency":1,"s3_chunk_size":"8M"}`)
	if err := os.WriteFile(filepath.Join(dir, "s3-drive.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parseOptions([]string{"--transfers=2"}, dir, emptyEnv)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{
		"--transfers": "2", "--retries": "8", "--low-level-retries": "15",
		"--retries-sleep": "7s", "--timeout": "4m0s", "--contimeout": "25s",
		"--s3-upload-concurrency": "1", "--s3-chunk-size": "8M",
	} {
		args := mountArgs(o.Config, "cache", "log")
		i := slices.Index(args, k)
		if i < 0 || i+1 == len(args) || args[i+1] != want {
			t.Fatal("wrong mount argument", k)
		}
	}
	probe := probeArgs(o.Config, "log")
	if slices.Contains(probe, "--s3-chunk-size") || probe[slices.Index(probe, "--retries")+1] != "1" {
		t.Fatal("startup probe no longer bounded")
	}
	c := o.Config
	c.Backend = "sftp"
	if slices.Contains(transferArgs(c), "--s3-chunk-size") || slices.Contains(transferArgs(c), "--s3-upload-concurrency") {
		t.Fatal("S3 options applied to non-S3 backend")
	}
}

func TestTransferDefaultsAndValidation(t *testing.T) {
	o, err := parseOptions(minimalArgs(), t.TempDir(), emptyEnv)
	if err != nil {
		t.Fatal(err)
	}
	c := o.Config
	if c.Transfers != 2 || c.Retries != 10 || c.LowLevelRetries != 20 || c.S3UploadConcurrency != 2 || c.S3ChunkSize != "16M" || c.Timeout != "5m0s" || c.ConnectTimeout != "30s" || c.RetriesSleep != "10s" {
		t.Fatal("wrong transfer defaults")
	}
	for _, arg := range []string{"--transfers=-1", "--retries=101", "--low-level-retries=-1", "--timeout=0s", "--connect-timeout=bad", "--retries-sleep=-1s", "--s3-chunk-size=4M", "--s3-chunk-size=6G", "--s3-upload-concurrency=65"} {
		if _, err := parseOptions(append(minimalArgs(), arg), t.TempDir(), emptyEnv); err == nil {
			t.Fatal("invalid setting accepted", arg)
		}
	}
}
