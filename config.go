package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"regexp"
	"strings"
)

var bucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
var regionPattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// The credentials file is deliberately read from the executable directory.
type Config struct {
	Bucket          string `json:"bucket"`
	Region          string `json:"region,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	ForcePathStyle  *bool  `json:"force_path_style,omitempty"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	SessionToken    string `json:"session_token,omitempty"`
	Drive           string `json:"drive"`
	ReadOnly        *bool  `json:"read_only"`

	Backend             string `json:"backend,omitempty"`
	Host                string `json:"host,omitempty"`
	Port                int    `json:"port,omitempty"`
	Username            string `json:"username,omitempty"`
	Password            string `json:"password,omitempty"`
	Path                string `json:"path,omitempty"`
	KeyFile             string `json:"key_file,omitempty"`
	KnownHostsFile      string `json:"known_hosts_file,omitempty"`
	AllowUnknownHostKey bool   `json:"allow_unknown_host_key,omitempty"`
	TLSMode             string `json:"tls_mode,omitempty"`
	AllowSelfSignedCert bool   `json:"allow_self_signed_cert,omitempty"`
	CACert              string `json:"ca_cert,omitempty"`

	CacheDir          string `json:"cache_dir,omitempty"`
	CacheMaxSize      string `json:"cache_max_size,omitempty"`
	CacheMinFreeSpace string `json:"cache_min_free_space,omitempty"`
	CacheMaxAge       string `json:"cache_max_age,omitempty"`
	CachePollInterval string `json:"cache_poll_interval,omitempty"`
	WriteBack         string `json:"write_back,omitempty"`

	Transfers           int    `json:"transfers,omitempty"`
	Retries             int    `json:"retries,omitempty"`
	LowLevelRetries     int    `json:"low_level_retries,omitempty"`
	S3UploadConcurrency int    `json:"s3_upload_concurrency,omitempty"`
	RetriesSleep        string `json:"retries_sleep,omitempty"`
	Timeout             string `json:"timeout,omitempty"`
	ConnectTimeout      string `json:"connect_timeout,omitempty"`
	S3ChunkSize         string `json:"s3_chunk_size,omitempty"`

	AutoUpdate *bool `json:"auto_update,omitempty"`
}

func decodeConfig(data []byte) (Config, error) {
	c := Config{}
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	if len(data) == 0 || data[0] != '{' {
		return c, errors.New("Configuration must be a JSON object.")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if e := d.Decode(&c); e != nil {
		return c, errors.New("Invalid s3-drive.json. Check the example and JSON syntax.")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return c, errors.New("Unexpected content after JSON object.")
	}
	return c, nil
}

func validateConfig(c Config) (Config, error) {
	ro := true
	c.Backend = strings.ToLower(strings.TrimSpace(c.Backend))
	if c.Backend == "" {
		c.Backend = "s3"
	}
	c.Drive = strings.ToUpper(strings.TrimSpace(c.Drive))
	if c.Drive == "" {
		c.Drive = "S:"
	}
	if len(c.Drive) == 1 {
		c.Drive += ":"
	}
	if len(c.Drive) != 2 || c.Drive[0] < 'D' || c.Drive[0] > 'Z' || c.Drive[1] != ':' {
		return c, errors.New("Drive must be a letter from D: to Z:.")
	}
	if c.ReadOnly == nil {
		c.ReadOnly = &ro
	}
	if err := validateCache(&c); err != nil {
		return c, err
	}
	if err := validateTransfers(&c); err != nil {
		return c, err
	}
	if c.AllowSelfSignedCert && c.CACert != "" {
		return c, errors.New("Choose either ca_cert or allow_self_signed_cert, not both.")
	}
	if strings.ContainsAny(c.CACert, "\x00\r\n") {
		return c, errors.New("Invalid CA certificate file path.")
	}
	switch c.Backend {
	case "s3":
		if c.AllowUnknownHostKey || c.KnownHostsFile != "" || c.KeyFile != "" || c.TLSMode != "" {
			return c, errors.New("SSH and FTPS options cannot be used with S3.")
		}
		return validateS3(c)
	case "sftp", "ftps":
		return validateFileServer(c)
	default:
		return c, errors.New("Backend must be s3, sftp or ftps.")
	}
}

func validateS3(c Config) (Config, error) {
	c.Bucket = strings.TrimSpace(c.Bucket)
	c.Region = strings.TrimSpace(c.Region)
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	if !bucketPattern.MatchString(c.Bucket) || strings.Contains(c.Bucket, "..") {
		return c, errors.New("Enter a valid S3 bucket name.")
	}
	if c.Region != "" && !regionPattern.MatchString(c.Region) {
		return c, errors.New("Region is optional. If provided, use a valid S3 region (for example eu-central-1 or auto).")
	}
	if c.Endpoint != "" {
		u, err := url.Parse(c.Endpoint)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(c.Endpoint, "#") || strings.ContainsAny(c.Endpoint, "\x00\r\n\t ") {
			return c, errors.New("Endpoint must be an HTTP or HTTPS S3 API URL, with no embedded credentials, query or fragment (for example https://s3.example.com).")
		}
		c.Endpoint = strings.TrimRight(c.Endpoint, "/")
	}
	if c.AccessKeyID == "" || c.SecretAccessKey == "" || strings.Contains(c.AccessKeyID, "REPLACE_") || strings.Contains(c.SecretAccessKey, "REPLACE_") || strings.HasPrefix(c.AccessKeyID, "YOUR_") || strings.HasPrefix(c.SecretAccessKey, "YOUR_") {
		return c, errors.New("Provide an access key and secret key.")
	}
	for _, s := range []string{c.AccessKeyID, c.SecretAccessKey, c.SessionToken} {
		if strings.ContainsAny(s, "\x00\r\n") {
			return c, errors.New("Credentials must be single-line values.")
		}
	}
	if c.AllowSelfSignedCert && !strings.HasPrefix(c.Endpoint, "https://") {
		return c, errors.New("allow_self_signed_cert requires a custom HTTPS endpoint.")
	}
	if c.ForcePathStyle == nil && c.Endpoint != "" {
		pathStyle := true
		c.ForcePathStyle = &pathStyle
	}
	return c, nil
}

func validateFileServer(c Config) (Config, error) {
	c.Host = strings.TrimSpace(c.Host)
	if strings.HasPrefix(c.Host, "[") && strings.HasSuffix(c.Host, "]") {
		c.Host = c.Host[1 : len(c.Host)-1]
	}
	if c.Host == "" || strings.ContainsAny(c.Host, "\x00\r\n\t /\\@?#[]") || (strings.Contains(c.Host, ":") && net.ParseIP(c.Host) == nil) {
		return c, errors.New("Provide a hostname or IP address, without a URL or port.")
	}
	if strings.TrimSpace(c.Username) == "" || strings.ContainsAny(c.Username, "\x00\r\n") {
		return c, errors.New("Provide a username.")
	}
	for _, v := range []string{c.Password, c.Path, c.KeyFile, c.KnownHostsFile} {
		if strings.ContainsAny(v, "\x00\r\n") {
			return c, errors.New("File server configuration values must be single-line.")
		}
	}
	switch c.Backend {
	case "sftp":
		if c.AllowSelfSignedCert || c.CACert != "" || c.TLSMode != "" {
			return c, errors.New("SFTP uses SSH host keys, not TLS certificates.")
		}
		if c.Password == "" && c.KeyFile == "" {
			return c, errors.New("Provide an SFTP password or private key file.")
		}
		if c.AllowUnknownHostKey && c.KnownHostsFile != "" {
			return c, errors.New("Choose either known_hosts_file or allow_unknown_host_key, not both.")
		}
		if !c.AllowUnknownHostKey && c.KnownHostsFile == "" {
			c.KnownHostsFile = "known_hosts"
		}
		if strings.EqualFold(c.KnownHostsFile, "none") {
			return c, errors.New("Use allow_unknown_host_key explicitly to disable SSH host key verification.")
		}
		if c.Port == 0 {
			c.Port = 22
		}
	case "ftps":
		if c.KeyFile != "" || c.KnownHostsFile != "" || c.AllowUnknownHostKey {
			return c, errors.New("SSH options cannot be used with FTPS.")
		}
		if c.Password == "" {
			return c, errors.New("Provide an FTPS password.")
		}
		c.TLSMode = strings.ToLower(strings.TrimSpace(c.TLSMode))
		switch c.TLSMode {
		case "", "explicit":
			c.TLSMode = "explicit"
			if c.Port == 0 {
				c.Port = 21
			}
		case "implicit":
			if c.Port == 0 {
				c.Port = 990
			}
		default:
			return c, errors.New("FTPS tls_mode must be explicit or implicit.")
		}
	}
	if c.Port < 1 || c.Port > 65535 {
		return c, errors.New("Port must be between 1 and 65535.")
	}
	return c, nil
}
