package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func emptyEnv(string) string { return "" }
func minimalArgs() []string {
	return []string{"--bucket=demo-bucket", "--access-key-id=key", "--secret-access-key=secret"}
}
func TestCLIOnlyDefaults(t *testing.T) {
	o, err := parseOptions(minimalArgs(), t.TempDir(), emptyEnv)
	if err != nil {
		t.Fatal(err)
	}
	c := o.Config
	if c.Drive != "S:" || !*c.ReadOnly || c.Region != "" || c.Endpoint != "" {
		t.Fatal("wrong defaults")
	}
}
func TestFileAndCLIOverrides(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "s3-drive.json")
	if err := os.WriteFile(p, []byte(`{"bucket":"old-bucket","endpoint":"https://s3.example.test/","region":"auto","access_key_id":"key","secret_access_key":"secret","read_only":true,"force_path_style":true,"drive":"s"}`), 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parseOptions([]string{"--bucket=new-bucket", "--region=", "--read-only=false", "--force-path-style=false", "--drive=T:"}, d, emptyEnv)
	if err != nil {
		t.Fatal(err)
	}
	c := o.Config
	if c.Bucket != "new-bucket" || c.Region != "" || *c.ReadOnly || *c.ForcePathStyle || c.Drive != "T:" || c.Endpoint != "https://s3.example.test" {
		t.Fatal("incorrect precedence or normalization")
	}
}
func TestEnvironmentFallback(t *testing.T) {
	env := map[string]string{"AWS_ACCESS_KEY_ID": "env-key", "AWS_SECRET_ACCESS_KEY": "env-secret", "AWS_SESSION_TOKEN": "token"}
	o, err := parseOptions([]string{"--bucket=demo-bucket", "--access-key-id=cli-key", "--endpoint=https://s3.example.test"}, t.TempDir(), func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	c := o.Config
	if c.AccessKeyID != "cli-key" || c.SecretAccessKey != "env-secret" || c.SessionToken != "token" || !*c.ForcePathStyle {
		t.Fatal("wrong credentials or addressing")
	}
}
func TestInvalidConfig(t *testing.T) {
	for _, s := range []string{`null`, `[]`, `{"unknown":true}`, `{} {}`, `{`} {
		t.Run(s, func(t *testing.T) {
			if _, err := decodeConfig([]byte(s)); err == nil {
				t.Fatal("accepted invalid JSON")
			}
		})
	}
	for _, arg := range []string{"--endpoint=https://user:pass@example.com", "--endpoint=ftp://example.com", "--endpoint=https://example.com/?q=1", "--drive=C:", "--bucket=bad/bucket", "--region=bad region", "--secret-access-key=", "--access-key-id=YOUR_KEY", "--secret-access-key=secret\nvalue"} {
		t.Run(arg, func(t *testing.T) {
			if _, err := parseOptions(append(minimalArgs(), arg), t.TempDir(), emptyEnv); err == nil {
				t.Fatal("accepted invalid config")
			}
		})
	}
}
func TestExplicitMissingConfigAndSecretRedaction(t *testing.T) {
	if _, err := parseOptions(append(minimalArgs(), "--config="+filepath.Join(t.TempDir(), "missing.json")), t.TempDir(), emptyEnv); err == nil {
		t.Fatal("missing file accepted")
	}
	if _, err := parseOptions([]string{"--unknown=secret-sentinel"}, t.TempDir(), emptyEnv); err == nil || strings.Contains(err.Error(), "secret-sentinel") {
		t.Fatal("invalid flag or secret leak")
	}
}
func TestHelpAndVersionDoNotNeedConfig(t *testing.T) {
	for _, arg := range []string{"--help", "-h", "--version"} {
		o, err := parseOptions([]string{arg}, t.TempDir(), emptyEnv)
		if err != nil || (!o.Help && !o.Version) {
			t.Fatal(arg, err)
		}
	}
}
func TestMountAndCacheIdentity(t *testing.T) {
	o, err := parseOptions(minimalArgs(), t.TempDir(), emptyEnv)
	if err != nil {
		t.Fatal(err)
	}
	a := o.Config
	b := a
	b.SecretAccessKey = "new-secret"
	if mountIdentity(a) == mountIdentity(b) || cacheIdentity(a) != cacheIdentity(b) {
		t.Fatal("credential rotation identity")
	}
	b = a
	b.Endpoint = "https://other.example.test"
	if cacheIdentity(a) == cacheIdentity(b) {
		t.Fatal("endpoint collision")
	}
	b = a
	ro := false
	b.ReadOnly = &ro
	if mountIdentity(a) == mountIdentity(b) {
		t.Fatal("read-only collision")
	}
}
