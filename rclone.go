package main

import (
	"fmt"
	"strconv"
	"strings"
)

func cleanEnv(parent []string) []string {
	var env []string
	for _, v := range parent {
		key := strings.ToUpper(strings.SplitN(v, "=", 2)[0])
		if strings.HasPrefix(key, "RCLONE_") || strings.HasPrefix(key, "AWS_") || strings.HasPrefix(key, "S3DRIVE_") {
			continue
		}
		env = append(env, v)
	}
	return env
}

// password is rclone's obscured representation, not a plaintext password.
func envFor(c Config, parent []string, password string) []string {
	env := cleanEnv(parent)
	if c.Backend == "sftp" || c.Backend == "ftps" {
		return fileServerEnv(c, env, password)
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

func fileServerEnv(c Config, env []string, password string) []string {
	const prefix = "RCLONE_CONFIG_S3DRIVE_"
	set := func(k, v string) { env = append(env, prefix+k+"="+v) }
	set("HOST", c.Host)
	set("PORT", strconv.Itoa(c.Port))
	set("USER", c.Username)
	if password != "" {
		set("PASS", password)
	}
	if c.Backend == "sftp" {
		set("TYPE", "sftp")
		set("SHELL_TYPE", "none")
		set("DISABLE_HASHCHECK", "true")
		if c.KeyFile != "" {
			set("KEY_FILE", c.KeyFile)
		}
		if !c.AllowUnknownHostKey {
			set("KNOWN_HOSTS_FILE", c.KnownHostsFile)
		}
	} else {
		set("TYPE", "ftp")
		set("TLS", strconv.FormatBool(c.TLSMode == "implicit"))
		set("EXPLICIT_TLS", strconv.FormatBool(c.TLSMode == "explicit"))
		set("NO_CHECK_CERTIFICATE", strconv.FormatBool(c.AllowSelfSignedCert))
	}
	return env
}

func remotePath(c Config) string {
	if c.Backend == "sftp" || c.Backend == "ftps" {
		return "s3drive:" + c.Path
	}
	return "s3drive:" + c.Bucket
}

func volumeName(c Config) string {
	switch c.Backend {
	case "sftp":
		return "SFTP"
	case "ftps":
		return "FTPS"
	default:
		return "S3-" + c.Bucket
	}
}

// Apply the same TLS policy to both the access probe and the mount.
func connectionArgs(c Config, args []string) []string {
	if c.Backend != "sftp" {
		if c.AllowSelfSignedCert {
			args = append(args, "--no-check-certificate")
		}
		if c.CACert != "" {
			args = append(args, "--ca-cert", c.CACert)
		}
	}
	return args
}

func probeArgs(c Config, logPath string) []string {
	return connectionArgs(c, []string{"lsf", remotePath(c), "--max-depth", "1", "--config", "NUL", "--contimeout", "10s", "--timeout", "20s", "--retries", "1", "--low-level-retries", "1", "--log-file", logPath, "--log-level", "ERROR"})
}

func mountArgs(c Config, cache, logPath string) []string {
	args := []string{"mount", remotePath(c), c.Drive, "--config", "NUL", "--network-mode", "--volname", volumeName(c), "--vfs-cache-mode", "full", "--cache-dir", cache, "--vfs-cache-max-size", c.CacheMaxSize, "--vfs-cache-min-free-space", c.CacheMinFreeSpace, "--vfs-cache-max-age", c.CacheMaxAge, "--vfs-cache-poll-interval", c.CachePollInterval, "--vfs-write-back", c.WriteBack, "--dir-cache-time", "30s", "--log-file", logPath, "--log-level", "INFO"}
	args = append(args, transferArgs(c)...)
	if *c.ReadOnly {
		args = append(args, "--read-only")
	}
	return connectionArgs(c, args)
}
