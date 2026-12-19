package main

import (
	"fmt"
	"strings"
)

func envFor(c Config, parent []string) []string {
	var env []string
	for _, v := range parent {
		key := strings.ToUpper(strings.SplitN(v, "=", 2)[0])
		if strings.HasPrefix(key, "RCLONE_") || strings.HasPrefix(key, "AWS_") {
			continue
		}
		env = append(env, v)
	}
	provider := "AWS"
	if c.Endpoint != "" {
		provider = "Other"
	}
	env = append(env, "RCLONE_CONFIG_S3DRIVE_TYPE=s3", "RCLONE_CONFIG_S3DRIVE_PROVIDER="+provider, "RCLONE_CONFIG_S3DRIVE_ENV_AUTH=false", "RCLONE_CONFIG_S3DRIVE_ACCESS_KEY_ID="+c.AccessKeyID, "RCLONE_CONFIG_S3DRIVE_SECRET_ACCESS_KEY="+c.SecretAccessKey, "RCLONE_CONFIG_S3DRIVE_SESSION_TOKEN="+c.SessionToken, "RCLONE_CONFIG_S3DRIVE_NO_CHECK_BUCKET=true")
	if c.Region != "" {
		env = append(env, "RCLONE_CONFIG_S3DRIVE_REGION="+c.Region)
	}
	if c.Endpoint != "" {
		env = append(env, "RCLONE_CONFIG_S3DRIVE_ENDPOINT="+c.Endpoint)
	}
	if c.ForcePathStyle != nil {
		env = append(env, fmt.Sprintf("RCLONE_CONFIG_S3DRIVE_FORCE_PATH_STYLE=%t", *c.ForcePathStyle))
	} else if c.Endpoint != "" {
		env = append(env, "RCLONE_CONFIG_S3DRIVE_FORCE_PATH_STYLE=true")
	}
	return env
}

func mountArgs(c Config, cache, logPath string) []string {
	args := []string{"mount", "s3drive:" + c.Bucket, c.Drive, "--config", "NUL", "--network-mode", "--volname", "S3-" + c.Bucket, "--vfs-cache-mode", "full", "--cache-dir", cache, "--vfs-cache-max-size", "10G", "--vfs-cache-min-free-space", "1G", "--vfs-cache-max-age", "24h", "--dir-cache-time", "30s", "--log-file", logPath, "--log-level", "INFO"}
	if *c.ReadOnly {
		args = append(args, "--read-only")
	}
	return args
}
