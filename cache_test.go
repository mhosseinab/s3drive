package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCacheDefaults(t *testing.T) {
	o, err := parseOptions(minimalArgs(), t.TempDir(), emptyEnv)
	if err != nil {
		t.Fatal(err)
	}
	c := o.Config
	if c.CacheDir != "" || c.CacheMaxSize != "10G" || c.CacheMinFreeSpace != "5G" || c.CacheMaxAge != "5m0s" || c.CachePollInterval != "5s" || c.WriteBack != "1s" {
		t.Fatal("incorrect cache defaults")
	}
	base := t.TempDir()
	if mountCachePath(c, base) != filepath.Join(base, "cache", cacheIdentity(c)+"-ro") {
		t.Fatal("default cache layout changed")
	}
}

func TestCacheConfigAndOverrides(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"bucket":"demo-bucket","access_key_id":"key","secret_access_key":"secret","cache_dir":"scratch","cache_max_size":"20G","cache_min_free_space":"8G","cache_max_age":"15m","cache_poll_interval":"3s","write_back":"2s","read_only":false}`)
	if err := os.WriteFile(filepath.Join(dir, "s3-drive.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parseOptions([]string{"--cache-max-size=25G"}, dir, emptyEnv)
	if err != nil {
		t.Fatal(err)
	}
	c := o.Config
	if c.CacheDir != filepath.Join(dir, "scratch") {
		t.Fatal("relative cache root not resolved")
	}
	cache := mountCachePath(c, t.TempDir())
	args := mountArgs(c, cache, "log")
	for k, want := range map[string]string{
		"--cache-dir": cache, "--vfs-cache-max-size": "25G", "--vfs-cache-min-free-space": "8G",
		"--vfs-cache-max-age": "15m0s", "--vfs-cache-poll-interval": "3s", "--vfs-write-back": "2s",
	} {
		i := slices.Index(args, k)
		if i < 0 || i+1 == len(args) || args[i+1] != want {
			t.Fatal("wrong rclone flag", k)
		}
	}
	old := c
	old.CacheDir, old.CacheMaxAge, old.WriteBack = "", "24h", "5s"
	if cacheIdentity(old) != cacheIdentity(c) {
		t.Fatal("cache identity changed with policy")
	}
	if mountCachePath(c, dir) != filepath.Join(dir, "scratch", cacheIdentity(c)) {
		t.Fatal("custom cache not isolated by remote")
	}
	diag, err := parseOptions([]string{"--diagnostics"}, dir, emptyEnv)
	if err != nil || diag.DiagnosticsCacheDir != c.CacheDir {
		t.Fatal("diagnostics cache root not resolved", err)
	}
}

func TestCacheInvalidValues(t *testing.T) {
	for _, a := range []string{
		"--cache-max-size=0G", "--cache-max-size=999999999999T",
		"--cache-min-free-space=off", "--cache-max-age=0s",
		"--cache-poll-interval=-1s", "--cache-poll-interval=0s", "--write-back=invalid",
		"--cache-dir=bad\npath",
	} {
		if _, err := parseOptions(append(minimalArgs(), a), t.TempDir(), emptyEnv); err == nil {
			t.Fatal("accepted invalid option", a)
		}
	}
	if _, err := parseOptions(append(minimalArgs(), "--write-back=0s"), t.TempDir(), emptyEnv); err != nil {
		t.Fatal("zero write-back should be accepted", err)
	}
}
