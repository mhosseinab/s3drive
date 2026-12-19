package main

import (
	"slices"
	"strings"
	"testing"
)

func TestRcloneEnvironmentAndArgs(t *testing.T) {
	o, err := parseOptions(append(minimalArgs(), "--endpoint=https://s3.example.test", "--read-only=false"), t.TempDir(), emptyEnv)
	if err != nil {
		t.Fatal(err)
	}
	env := envFor(o.Config, []string{"AWS_PROFILE=unsafe", "rclone_config=unsafe", "PATH=keep"}, "")
	for _, v := range []string{"PATH=keep", "RCLONE_CONFIG_S3DRIVE_PROVIDER=Other", "RCLONE_CONFIG_S3DRIVE_FORCE_PATH_STYLE=true", "RCLONE_CONFIG_S3DRIVE_ENDPOINT=https://s3.example.test"} {
		if !slices.Contains(env, v) {
			t.Fatal("missing", v)
		}
	}
	for _, v := range env {
		if strings.Contains(v, "unsafe") || strings.HasPrefix(v, "RCLONE_CONFIG_S3DRIVE_REGION=") {
			t.Fatal("unexpected environment")
		}
	}
	args := mountArgs(o.Config, "cache", "log")
	if slices.Contains(args, "--read-only") || strings.Contains(strings.Join(args, " "), "secret") {
		t.Fatal("bad mount flags")
	}
	ro := true
	o.Config.ReadOnly = &ro
	if !slices.Contains(mountArgs(o.Config, "cache", "log"), "--read-only") {
		t.Fatal("read-only not applied")
	}
}
