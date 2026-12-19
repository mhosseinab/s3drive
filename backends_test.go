package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func serverArgs(backend string) []string {
	return []string{"--backend=" + backend, "--host=files.example.test", "--username=demo", "--password=fake"}
}

func TestFileServerBackends(t *testing.T) {
	for _, tc := range []struct {
		backend, mode string
		port          int
		want          []string
	}{
		{"sftp", "", 22, []string{"TYPE=sftp", "SHELL_TYPE=none"}},
		{"ftps", "explicit", 21, []string{"TYPE=ftp", "TLS=false", "EXPLICIT_TLS=true", "NO_CHECK_CERTIFICATE=false"}},
		{"ftps", "implicit", 990, []string{"TYPE=ftp", "TLS=true", "EXPLICIT_TLS=false", "NO_CHECK_CERTIFICATE=false"}},
	} {
		t.Run(tc.backend+tc.mode, func(t *testing.T) {
			dir := t.TempDir()
			args := append(serverArgs(tc.backend), "--tls-mode="+tc.mode, "--path=/files", "--read-only=false")
			o, err := parseOptions(args, dir, emptyEnv)
			if err != nil {
				t.Fatal(err)
			}
			c := o.Config
			if c.Port != tc.port || c.TLSMode != tc.mode || *c.ReadOnly || remotePath(c) != "s3drive:/files" {
				t.Fatal("incorrect backend defaults")
			}
			if tc.backend == "sftp" && c.KnownHostsFile != filepath.Join(dir, "known_hosts") {
				t.Fatal("missing default host key verification")
			}
			env := envFor(c, []string{"PATH=keep", "RCLONE_FTP_TLS=unsafe", "S3DRIVE_PASSWORD=unsafe"}, "obscured")
			for _, v := range append(tc.want, "PASS=obscured", "HOST=files.example.test", "USER=demo") {
				if !slices.Contains(env, "RCLONE_CONFIG_S3DRIVE_"+v) {
					t.Fatal("missing backend option", v)
				}
			}
			for _, v := range env {
				if strings.Contains(v, "unsafe") || strings.Contains(v, "fake") {
					t.Fatal("unexpected environment")
				}
			}
			for _, a := range [][]string{probeArgs(c, "log"), mountArgs(c, "cache", "log")} {
				if slices.Contains(a, "--no-check-certificate") || strings.Contains(strings.Join(a, " "), "fake") {
					t.Fatal("unexpected insecure or secret argument")
				}
			}
			changed := c
			changed.Password = "rotated"
			if cacheIdentity(changed) != cacheIdentity(c) || mountIdentity(changed) == mountIdentity(c) {
				t.Fatal("incorrect credential rotation identity")
			}
			changed.Path = "/other"
			if cacheIdentity(changed) == cacheIdentity(c) {
				t.Fatal("cache collision")
			}
		})
	}
}

func TestTrustOptions(t *testing.T) {
	for _, args := range [][]string{
		append(minimalArgs(), "--endpoint=https://s3.example.test", "--allow-self-signed-cert=true"),
		append(serverArgs("ftps"), "--allow-self-signed-cert=true"),
	} {
		o, err := parseOptions(args, t.TempDir(), emptyEnv)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range [][]string{probeArgs(o.Config, "log"), mountArgs(o.Config, "cache", "log")} {
			if !slices.Contains(a, "--no-check-certificate") {
				t.Fatal("missing TLS override")
			}
		}
		if o.Config.Backend == "ftps" && !slices.Contains(envFor(o.Config, nil, "obscured"), "RCLONE_CONFIG_S3DRIVE_NO_CHECK_CERTIFICATE=true") {
			t.Fatal("missing FTPS TLS override")
		}
	}
	dir := t.TempDir()
	o, err := parseOptions(append(serverArgs("ftps"), "--ca-cert=server.pem"), dir, emptyEnv)
	if err != nil || !slices.Contains(probeArgs(o.Config, "log"), filepath.Join(dir, "server.pem")) {
		t.Fatal("CA file not propagated", err)
	}
	o, err = parseOptions(append(serverArgs("sftp"), "--allow-unknown-host-key=true"), dir, emptyEnv)
	if err != nil || o.Config.KnownHostsFile != "" {
		t.Fatal("invalid explicit SSH opt-out", err)
	}
	for _, v := range envFor(o.Config, nil, "obscured") {
		if strings.HasPrefix(v, "RCLONE_CONFIG_S3DRIVE_KNOWN_HOSTS_FILE=") {
			t.Fatal("unexpected SSH verification override")
		}
	}
}

func TestInvalidBackendOptions(t *testing.T) {
	for _, args := range [][]string{
		serverArgs("ftp"),
		append(serverArgs("ftps"), "--tls-mode=none"),
		append(serverArgs("ftps"), "--port=65536"),
		append(serverArgs("sftp"), "--allow-self-signed-cert=true"),
		append(serverArgs("sftp"), "--known-hosts-file=none"),
		append(serverArgs("ftps"), "--allow-unknown-host-key=true"),
		append(serverArgs("ftps"), "--allow-self-signed-cert=true", "--ca-cert=server.pem"),
		append(minimalArgs(), "--allow-self-signed-cert=true"),
	} {
		if _, err := parseOptions(args, t.TempDir(), emptyEnv); err == nil {
			t.Fatal("accepted invalid backend options")
		}
	}
}

func TestSFTPKeyOnly(t *testing.T) {
	dir := t.TempDir()
	o, err := parseOptions([]string{"--backend=sftp", "--host=files.example.test", "--username=demo", "--key-file=id_ed25519"}, dir, emptyEnv)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(envFor(o.Config, nil, ""), "RCLONE_CONFIG_S3DRIVE_KEY_FILE="+filepath.Join(dir, "id_ed25519")) {
		t.Fatal("private key not propagated")
	}
}
