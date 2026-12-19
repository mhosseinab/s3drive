package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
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
	c.Bucket = strings.TrimSpace(c.Bucket)
	c.Region = strings.TrimSpace(c.Region)
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	c.Drive = strings.ToUpper(strings.TrimSpace(c.Drive))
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
	if c.ForcePathStyle == nil && c.Endpoint != "" {
		pathStyle := true
		c.ForcePathStyle = &pathStyle
	}
	return c, nil
}
