package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var version = "dev"

type options struct {
	Config               Config
	Help, Version, Check bool
	Diagnostics, Debug   bool
	DiagnosticsOutput    string
	DiagnosticsCacheDir  string
}

// Explicit CLI flags override JSON. An absent default file is allowed for CLI-only use.
// A user-selected file is always required to exist.
func parseOptions(args []string, exeDir string, getenv func(string) string) (options, error) {
	var o options
	var input Config
	var file string
	var readOnly, pathStyle, allowUnknownHostKey, allowSelfSignedCert, autoUpdate bool
	fs := flag.NewFlagSet("S3Drive", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // Never echo raw flags: they can contain credentials.
	fs.StringVar(&file, "config", filepath.Join(exeDir, "s3-drive.json"), "JSON configuration path")
	fs.StringVar(&input.Backend, "backend", "", "s3, sftp or ftps")
	fs.StringVar(&input.Host, "host", "", "file server hostname or IP address")
	fs.IntVar(&input.Port, "port", 0, "file server port")
	fs.StringVar(&input.Username, "username", "", "file server username")
	fs.StringVar(&input.Password, "password", "", "file server password (prefer JSON or environment)")
	fs.StringVar(&input.Path, "path", "", "remote directory")
	fs.StringVar(&input.KeyFile, "key-file", "", "SFTP private key file")
	fs.StringVar(&input.KnownHostsFile, "known-hosts-file", "", "trusted SSH host keys")
	fs.StringVar(&input.TLSMode, "tls-mode", "", "FTPS explicit or implicit TLS")
	fs.StringVar(&input.CACert, "ca-cert", "", "trusted PEM CA certificate file")
	fs.BoolVar(&allowUnknownHostKey, "allow-unknown-host-key", false, "disable SSH host key verification (unsafe)")
	fs.BoolVar(&allowSelfSignedCert, "allow-self-signed-cert", false, "disable TLS certificate verification (unsafe)")
	fs.StringVar(&input.Bucket, "bucket", "", "S3 bucket")
	fs.StringVar(&input.Region, "region", "", "optional signing region")
	fs.StringVar(&input.Endpoint, "endpoint", "", "custom S3 API URL")
	fs.StringVar(&input.AccessKeyID, "access-key-id", "", "access key (prefer JSON or environment)")
	fs.StringVar(&input.SecretAccessKey, "secret-access-key", "", "secret key (prefer JSON or environment)")
	fs.StringVar(&input.SessionToken, "session-token", "", "temporary session token")
	fs.StringVar(&input.Drive, "drive", "", "drive letter")
	fs.BoolVar(&readOnly, "read-only", true, "read-only mount")
	fs.BoolVar(&pathStyle, "force-path-style", true, "path-style S3 addressing")
	fs.BoolVar(&o.Help, "help", false, "show usage")
	fs.BoolVar(&o.Version, "version", false, "show version")
	fs.BoolVar(&o.Check, "check-config", false, "validate configuration without connecting")
	fs.BoolVar(&o.Diagnostics, "diagnostics", false, "export support logs to a ZIP without mounting")
	fs.StringVar(&o.DiagnosticsOutput, "diagnostics-output", "", "optional destination ZIP path")
	fs.BoolVar(&o.Debug, "debug", false, "enable verbose rclone logging for this mount")
	fs.BoolVar(&autoUpdate, "auto-update", true, "check GitHub for updates before mounting")
	fs.StringVar(&input.CacheDir, "cache-dir", "", "local cache root (optional)")
	fs.StringVar(&input.CacheMaxSize, "cache-max-size", "", "VFS cache size target")
	fs.StringVar(&input.CacheMinFreeSpace, "cache-min-free-space", "", "minimum local free space target")
	fs.StringVar(&input.CacheMaxAge, "cache-max-age", "", "maximum idle cache age")
	fs.StringVar(&input.CachePollInterval, "cache-poll-interval", "", "cache cleanup interval")
	fs.StringVar(&input.WriteBack, "write-back", "", "write-back delay")
	fs.IntVar(&input.Transfers, "transfers", 0, "transfers (0 selects default)")
	fs.IntVar(&input.Retries, "retries", 0, "retries (0 selects default)")
	fs.IntVar(&input.LowLevelRetries, "low-level-retries", 0, "low level retries (0 selects default)")
	fs.IntVar(&input.S3UploadConcurrency, "s3-upload-concurrency", 0, "s3 upload concurrency (0 selects default)")
	fs.StringVar(&input.RetriesSleep, "retries-sleep", "", "retries sleep")
	fs.StringVar(&input.Timeout, "timeout", "", "timeout")
	fs.StringVar(&input.ConnectTimeout, "connect-timeout", "", "connect timeout")
	fs.StringVar(&input.S3ChunkSize, "s3-chunk-size", "", "s3 chunk size")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			o.Help = true
			return o, nil
		}
		return o, errors.New("Invalid command-line arguments. Use --help for usage.")
	}
	if fs.NArg() != 0 {
		return o, errors.New("Unexpected positional arguments. Use --help for usage.")
	}
	if o.Help || o.Version {
		return o, nil
	}
	if o.Diagnostics {
		// Best effort only: exporting logs must work with missing or invalid config.
		dir := input.CacheDir
		cacheDirSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "cache-dir" {
				cacheDirSet = true
			}
		})
		if !cacheDirSet {
			if data, err := os.ReadFile(file); err == nil {
				if cfg, err := decodeConfig(data); err == nil {
					dir = cfg.CacheDir
				}
			}
		}
		o.DiagnosticsCacheDir, _ = resolveCacheRoot(strings.TrimSpace(dir), file)
		return o, nil
	}
	if o.DiagnosticsOutput != "" {
		return o, errors.New("--diagnostics-output requires --diagnostics.")
	}
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	c := Config{}
	data, err := os.ReadFile(file)
	if err == nil {
		c, err = decodeConfig(data)
		if err != nil {
			return o, err
		}
	} else if !os.IsNotExist(err) || seen["config"] {
		return o, fmt.Errorf("Cannot read configuration file: %s", file)
	}
	// Environment is fallback only, then CLI flags win (including explicit false/empty).
	if c.Password == "" {
		c.Password = getenv("S3DRIVE_PASSWORD")
	}
	if c.AccessKeyID == "" {
		c.AccessKeyID = getenv("AWS_ACCESS_KEY_ID")
	}
	if c.SecretAccessKey == "" {
		c.SecretAccessKey = getenv("AWS_SECRET_ACCESS_KEY")
	}
	if c.SessionToken == "" {
		c.SessionToken = getenv("AWS_SESSION_TOKEN")
	}
	for _, f := range []struct {
		name string
		dst  *string
		src  string
	}{
		{"backend", &c.Backend, input.Backend}, {"host", &c.Host, input.Host}, {"username", &c.Username, input.Username}, {"password", &c.Password, input.Password}, {"path", &c.Path, input.Path}, {"key-file", &c.KeyFile, input.KeyFile}, {"known-hosts-file", &c.KnownHostsFile, input.KnownHostsFile}, {"tls-mode", &c.TLSMode, input.TLSMode}, {"ca-cert", &c.CACert, input.CACert},
		{"cache-dir", &c.CacheDir, input.CacheDir},
		{"cache-max-size", &c.CacheMaxSize, input.CacheMaxSize},
		{"cache-min-free-space", &c.CacheMinFreeSpace, input.CacheMinFreeSpace},
		{"cache-max-age", &c.CacheMaxAge, input.CacheMaxAge},
		{"cache-poll-interval", &c.CachePollInterval, input.CachePollInterval},
		{"write-back", &c.WriteBack, input.WriteBack},
		{"retries-sleep", &c.RetriesSleep, input.RetriesSleep},
		{"timeout", &c.Timeout, input.Timeout},
		{"connect-timeout", &c.ConnectTimeout, input.ConnectTimeout},
		{"s3-chunk-size", &c.S3ChunkSize, input.S3ChunkSize},
		{"bucket", &c.Bucket, input.Bucket}, {"region", &c.Region, input.Region}, {"endpoint", &c.Endpoint, input.Endpoint}, {"access-key-id", &c.AccessKeyID, input.AccessKeyID}, {"secret-access-key", &c.SecretAccessKey, input.SecretAccessKey}, {"session-token", &c.SessionToken, input.SessionToken}, {"drive", &c.Drive, input.Drive},
	} {
		if seen[f.name] {
			*f.dst = f.src
		}
	}
	if seen["transfers"] {
		c.Transfers = input.Transfers
	}
	if seen["retries"] {
		c.Retries = input.Retries
	}
	if seen["low-level-retries"] {
		c.LowLevelRetries = input.LowLevelRetries
	}
	if seen["s3-upload-concurrency"] {
		c.S3UploadConcurrency = input.S3UploadConcurrency
	}
	if seen["auto-update"] {
		c.AutoUpdate = &autoUpdate
	}
	if seen["read-only"] {
		c.ReadOnly = &readOnly
	}
	if seen["force-path-style"] {
		c.ForcePathStyle = &pathStyle
	}
	if seen["port"] {
		c.Port = input.Port
	}
	if seen["allow-unknown-host-key"] {
		c.AllowUnknownHostKey = allowUnknownHostKey
	}
	if seen["allow-self-signed-cert"] {
		c.AllowSelfSignedCert = allowSelfSignedCert
	}
	c, err = validateConfig(c)
	if err != nil {
		return o, err
	}
	// Local trust and key paths are relative to the selected configuration file.
	for _, p := range []*string{&c.KeyFile, &c.KnownHostsFile, &c.CACert} {
		if *p != "" {
			if !filepath.IsAbs(*p) {
				*p = filepath.Join(filepath.Dir(file), *p)
			}
			*p, err = filepath.Abs(*p)
			if err != nil {
				return o, errors.New("Cannot resolve local key or certificate file path.")
			}
		}
	}
	c.CacheDir, err = resolveCacheRoot(c.CacheDir, file)
	if err != nil {
		return o, err
	}
	o.Config = c
	return o, nil
}

func digest(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}
func mountIdentity(c Config) string {
	c.AutoUpdate = nil // Update policy does not change the mounted storage identity.
	return digest(c)
}
func cacheIdentity(c Config) string {
	if c.Backend == "sftp" || c.Backend == "ftps" {
		return digest([]any{c.Backend, c.Host, c.Port, c.Username, c.Path, c.Drive, c.TLSMode})
	}
	// Preserve the v2 cache location for existing users. Changing path style or mode does not change S3 object identity.
	identity := c.Bucket + "\x00" + c.Region + "\x00" + c.Drive + "\x00" + c.AccessKeyID
	if c.Endpoint != "" {
		identity += "\x00" + c.Endpoint
	}
	h := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(h[:16])
}

const usage = `S3Drive [--config FILE] [--backend s3|sftp|ftps]
  S3: [--bucket NAME] [--endpoint URL] [--region REGION]
  SFTP/FTPS: [--host HOST] [--port PORT] [--username USER]
             [--password PASSWORD] [--path DIRECTORY]
  SFTP: [--key-file FILE] [--known-hosts-file FILE]
        [--allow-unknown-host-key=true]
  FTPS: [--tls-mode explicit|implicit]
  S3/FTPS: [--ca-cert FILE] [--allow-self-signed-cert=true]
  [--region REGION] [--drive S:] [--read-only=false]
  [--force-path-style=false] [--access-key-id ID]
  [--secret-access-key KEY] [--session-token TOKEN]
  [--cache-dir DIR] [--cache-max-size 10G] [--cache-min-free-space 5G]
  [--cache-max-age 5m] [--cache-poll-interval 5s] [--write-back 1s]
  [--transfers 2] [--retries 10] [--low-level-retries 20]
  [--retries-sleep 10s] [--timeout 5m] [--connect-timeout 30s]
  S3: [--s3-upload-concurrency 2] [--s3-chunk-size 16M]
  [--auto-update=false] [--check-config] [--help] [--version] [--debug]
  --diagnostics [--diagnostics-output FILE] [--config FILE] [--cache-dir DIR]

Default: s3-drive.json next to the executable; S:; read-only.
CLI flags override JSON. AWS credential environment variables and
S3DRIVE_PASSWORD are fallbacks. TLS and SSH verification default to enabled.
Prefer a private JSON file or environment over command-line secrets.`
