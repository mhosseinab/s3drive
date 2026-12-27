package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func validateTransfers(c *Config) error {
	for _, v := range []struct {
		name          string
		value         *int
		fallback, max int
	}{
		{"transfers", &c.Transfers, 2, 64},
		{"retries", &c.Retries, 10, 100},
		{"low_level_retries", &c.LowLevelRetries, 20, 100},
		{"s3_upload_concurrency", &c.S3UploadConcurrency, 2, 64},
	} {
		if *v.value == 0 {
			*v.value = v.fallback
		}
		if *v.value < 1 || *v.value > v.max {
			return fmt.Errorf("%s must be between 1 and %d (0 selects the default).", v.name, v.max)
		}
	}
	for _, v := range []struct {
		name, fallback string
		value          *string
		allowZero      bool
	}{
		{"retries_sleep", "10s", &c.RetriesSleep, true},
		{"timeout", "5m", &c.Timeout, false},
		{"connect_timeout", "30s", &c.ConnectTimeout, false},
	} {
		*v.value = strings.TrimSpace(*v.value)
		if *v.value == "" {
			*v.value = v.fallback
		}
		d, err := time.ParseDuration(*v.value)
		if err != nil || d < 0 || (!v.allowZero && d == 0) {
			return fmt.Errorf("%s must be a valid duration (for example 30s or 5m).", v.name)
		}
		*v.value = d.String()
	}
	c.S3ChunkSize = strings.ToUpper(strings.TrimSpace(c.S3ChunkSize))
	if c.S3ChunkSize == "" {
		c.S3ChunkSize = "16M"
	}
	if size, ok := cacheSizeBytes(c.S3ChunkSize); !ok || size < 5<<20 || size > 5<<30 {
		return fmt.Errorf("s3_chunk_size must be between 5M and 5G.")
	}
	return nil
}

// These flags tune the long-lived mount. The startup access probe stays bounded.
func transferArgs(c Config) []string {
	args := []string{
		"--transfers", strconv.Itoa(c.Transfers),
		"--retries", strconv.Itoa(c.Retries),
		"--low-level-retries", strconv.Itoa(c.LowLevelRetries),
		"--retries-sleep", c.RetriesSleep,
		"--timeout", c.Timeout,
		"--contimeout", c.ConnectTimeout,
	}
	if c.Backend == "s3" {
		args = append(args, "--s3-upload-concurrency", strconv.Itoa(c.S3UploadConcurrency), "--s3-chunk-size", c.S3ChunkSize)
	}
	return args
}
