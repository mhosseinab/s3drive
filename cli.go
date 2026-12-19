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
)

var version = "dev"

type options struct {
	Config               Config
	Help, Version, Check bool
}

// Explicit CLI flags override JSON. An absent default file is allowed for CLI-only use.
// A user-selected file is always required to exist.
func parseOptions(args []string, exeDir string, getenv func(string) string) (options, error) {
	var o options
	var input Config
	var file string
	var readOnly, pathStyle bool
	fs := flag.NewFlagSet("S3Drive", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // Never echo raw flags: they can contain credentials.
	fs.StringVar(&file, "config", filepath.Join(exeDir, "s3-drive.json"), "JSON configuration path")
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
		{"bucket", &c.Bucket, input.Bucket}, {"region", &c.Region, input.Region}, {"endpoint", &c.Endpoint, input.Endpoint}, {"access-key-id", &c.AccessKeyID, input.AccessKeyID}, {"secret-access-key", &c.SecretAccessKey, input.SecretAccessKey}, {"session-token", &c.SessionToken, input.SessionToken}, {"drive", &c.Drive, input.Drive},
	} {
		if seen[f.name] {
			*f.dst = f.src
		}
	}
	if seen["read-only"] {
		c.ReadOnly = &readOnly
	}
	if seen["force-path-style"] {
		c.ForcePathStyle = &pathStyle
	}
	o.Config, err = validateConfig(c)
	return o, err
}

func digest(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}
func mountIdentity(c Config) string { return digest(c) }
func cacheIdentity(c Config) string {
	// Preserve the v2 cache location for existing users. Changing path style or mode does not change S3 object identity.
	identity := c.Bucket + "\x00" + c.Region + "\x00" + c.Drive + "\x00" + c.AccessKeyID
	if c.Endpoint != "" {
		identity += "\x00" + c.Endpoint
	}
	h := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(h[:16])
}

const usage = `S3Drive [--config FILE] [--bucket NAME] [--endpoint URL]
  [--region REGION] [--drive S:] [--read-only=false]
  [--force-path-style=false] [--access-key-id ID]
  [--secret-access-key KEY] [--session-token TOKEN]
  [--check-config] [--help] [--version]

Default: s3-drive.json next to the executable; S:; read-only.
CLI flags override JSON. AWS credential environment variables are fallbacks.
Prefer a private JSON file or environment over command-line secrets.`
