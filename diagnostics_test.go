package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDiagnosticsWithoutConfiguration(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "s3-drive.json"), []byte("invalid json"), 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parseOptions([]string{"--diagnostics", "--diagnostics-output=report.zip"}, dir, emptyEnv)
	if err != nil || !o.Diagnostics || o.DiagnosticsOutput != "report.zip" {
		t.Fatal("diagnostics should work without valid config", err)
	}
	if _, err := parseOptions([]string{"--diagnostics-output=report.zip"}, dir, emptyEnv); err == nil {
		t.Fatal("output without diagnostics accepted")
	}
}

func TestDiagnosticsArchive(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"mount.log": strings.Repeat("record\n", 20000), "launcher.log": "startup failure", "s3-drive.json": "secret", "private.key": "secret"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "nested.log"), 0700); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := writeDiagnostics(&buf, dir, "test metadata"); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	contents := map[string]string{}
	for _, entry := range z.File {
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		contents[entry.Name] = string(data)
	}
	if len(contents) != 3 || contents["logs/mount.log"] != strings.Repeat("record\n", 20000) || contents["logs/launcher.log"] != "startup failure" || !strings.Contains(contents["diagnostics.txt"], "Complete log snapshots: 2") {
		t.Fatal("unexpected archive contents")
	}
}

func TestDiagnosticsMissingLogs(t *testing.T) {
	var buf bytes.Buffer
	if err := writeDiagnostics(&buf, filepath.Join(t.TempDir(), "missing"), "metadata"); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(z.File) != 1 || z.File[0].Name != "diagnostics.txt" {
		t.Fatal("missing logs must still produce a report", err)
	}
}

func TestDiagnosticLogging(t *testing.T) {
	c := Config{AccessKeyID: "access-sentinel", SecretAccessKey: "secret-sentinel", Password: "password-sentinel", SessionToken: "token-sentinel"}
	s := redactKnownSecrets("access-sentinel secret-sentinel password-sentinel token-sentinel", c)
	if strings.Contains(s, "sentinel") {
		t.Fatal("secret retained in launcher log")
	}
	a := diagnosticLogLevel([]string{"--log-level", "INFO"}, true)
	if !slices.Equal(a, []string{"--log-level", "DEBUG"}) {
		t.Fatal("debug log level not applied")
	}
	a = diagnosticLogLevel([]string{"--log-level", "INFO"}, false)
	if a[1] != "INFO" {
		t.Fatal("default logging changed")
	}
}
