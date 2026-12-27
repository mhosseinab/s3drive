package main

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var cacheSizePattern = regexp.MustCompile(`^([1-9][0-9]*)([KMGT])$`)

// Restrict sizes to positive integral binary units understood by rclone.
func validCacheSize(s string) bool {
	_, ok := cacheSizeBytes(s)
	return ok
}

func cacheSizeBytes(s string) (uint64, bool) {
	m := cacheSizePattern.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseUint(m[1], 10, 64)
	if err != nil {
		return 0, false
	}
	shift := uint(10 * (strings.Index("KMGT", m[2]) + 1))
	if n > uint64(math.MaxInt64)>>shift {
		return 0, false
	}
	return n << shift, true
}

func validateCache(c *Config) error {
	c.CacheDir = strings.TrimSpace(c.CacheDir)
	if strings.ContainsAny(c.CacheDir, "\x00\r\n") {
		return fmt.Errorf("Invalid cache_dir path.")
	}
	for _, v := range []struct {
		name, fallback string
		value          *string
	}{
		{"cache_max_size", "10G", &c.CacheMaxSize},
		{"cache_min_free_space", "5G", &c.CacheMinFreeSpace},
	} {
		*v.value = strings.ToUpper(strings.TrimSpace(*v.value))
		if *v.value == "" {
			*v.value = v.fallback
		}
		if !validCacheSize(*v.value) {
			return fmt.Errorf("%s must be a positive whole number with K, M, G or T suffix (for example 10G).", v.name)
		}
	}
	for _, v := range []struct {
		name, fallback string
		value          *string
		allowZero      bool
	}{
		{"cache_max_age", "5m", &c.CacheMaxAge, false},
		{"cache_poll_interval", "5s", &c.CachePollInterval, false},
		{"write_back", "1s", &c.WriteBack, true},
	} {
		*v.value = strings.TrimSpace(*v.value)
		if *v.value == "" {
			*v.value = v.fallback
		}
		d, err := time.ParseDuration(*v.value)
		if err != nil || d < 0 || (!v.allowZero && d == 0) {
			return fmt.Errorf("%s must be a valid duration (for example 5s, 5m or 1h).", v.name)
		}
		*v.value = d.String()
	}
	return nil
}

func resolveCacheRoot(dir, configFile string) (string, error) {
	if dir == "" {
		return "", nil
	}
	if strings.ContainsAny(dir, "\x00\r\n") {
		return "", fmt.Errorf("Invalid cache_dir path.")
	}
	if !filepath.IsAbs(dir) {
		// Reject drive-relative Windows paths, which depend on the process state.
		if filepath.VolumeName(dir) != "" {
			return "", fmt.Errorf("cache_dir must be an absolute or ordinary relative path.")
		}
		dir = filepath.Join(filepath.Dir(configFile), dir)
	}
	return filepath.Abs(dir)
}

func cacheRoot(c Config, base string) string {
	if c.CacheDir != "" {
		return c.CacheDir
	}
	return filepath.Join(base, "cache")
}

func mountCachePath(c Config, base string) string {
	dir := filepath.Join(cacheRoot(c, base), cacheIdentity(c))
	if *c.ReadOnly {
		dir += "-ro"
	}
	return dir
}
