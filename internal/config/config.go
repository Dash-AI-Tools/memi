// Package config parses Memi's environment-variable configuration.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Config holds every runtime setting of the service.
type Config struct {
	DatabaseURL     string
	BaseURL         string
	Addr            string
	AllowSignup     bool
	MaxUploadBytes  int64
	DefaultTimezone string
	DefaultCurrency string
	LogLevel        slog.Level
	TrustProxy      bool
	S3              S3Config
}

// S3Config locates the S3-compatible bucket (a SeaweedFS S3 gateway) that
// stores image attachments. The zero value means object storage is disabled.
type S3Config struct {
	Endpoint  string // http(s) URL of the S3 gateway
	Bucket    string
	AccessKey string
	SecretKey string
	Region    string
}

// Enabled reports whether object storage is configured.
func (s S3Config) Enabled() bool { return s.Endpoint != "" }

// SecureCookies reports whether the public URL is https.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.BaseURL, "https://") }

// Load builds a Config from a lookup function (usually os.Getenv). Invalid
// values produce an error naming the offending variable.
func Load(getenv func(string) string) (Config, error) {
	get := func(k, def string) string {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
		return def
	}
	var errs []error
	bad := func(name, msg string) { errs = append(errs, fmt.Errorf("%s: %s", name, msg)) }

	c := Config{
		DatabaseURL:     get("DATABASE_URL", ""),
		BaseURL:         strings.TrimRight(get("MEMI_BASE_URL", "http://localhost:8080"), "/"),
		Addr:            get("MEMI_ADDR", ":8080"),
		DefaultTimezone: get("MEMI_DEFAULT_TIMEZONE", "UTC"),
		DefaultCurrency: strings.ToUpper(get("MEMI_DEFAULT_CURRENCY", "USD")),
	}
	if c.DatabaseURL == "" {
		bad("DATABASE_URL", "is required (a PostgreSQL connection string)")
	}
	if u, err := url.Parse(c.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		bad("MEMI_BASE_URL", fmt.Sprintf("must be an http(s) URL, got %q", c.BaseURL))
	}
	parseBool := func(name string, def bool) bool {
		v := get(name, strconv.FormatBool(def))
		b, err := strconv.ParseBool(v)
		if err != nil {
			bad(name, fmt.Sprintf("must be true or false, got %q", v))
			return def
		}
		return b
	}
	c.AllowSignup = parseBool("MEMI_ALLOW_SIGNUP", true)
	c.TrustProxy = parseBool("MEMI_TRUST_PROXY", true)

	mb, err := strconv.ParseInt(get("MEMI_MAX_UPLOAD_MB", "10"), 10, 64)
	if err != nil || mb < 1 || mb > 1024 {
		bad("MEMI_MAX_UPLOAD_MB", "must be an integer between 1 and 1024")
		mb = 10
	}
	c.MaxUploadBytes = mb << 20

	if _, err := time.LoadLocation(c.DefaultTimezone); err != nil {
		bad("MEMI_DEFAULT_TIMEZONE", fmt.Sprintf("%q is not a valid IANA timezone", c.DefaultTimezone))
	}
	if len(c.DefaultCurrency) != 3 || strings.Trim(c.DefaultCurrency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		bad("MEMI_DEFAULT_CURRENCY", fmt.Sprintf("%q is not a 3-letter ISO 4217 code", c.DefaultCurrency))
	}
	c.S3 = loadS3(get, bad)
	if err := c.LogLevel.UnmarshalText([]byte(get("MEMI_LOG_LEVEL", "info"))); err != nil {
		bad("MEMI_LOG_LEVEL", "must be one of debug, info, warn, error")
	}
	return c, errors.Join(errs...)
}

// loadS3 reads the MEMI_S3_* variables: either all required ones are set or
// none, so a typo cannot silently send images back to PostgreSQL.
func loadS3(get func(k, def string) string, bad func(name, msg string)) S3Config {
	s := S3Config{
		Endpoint:  strings.TrimRight(get("MEMI_S3_ENDPOINT", ""), "/"),
		Bucket:    get("MEMI_S3_BUCKET", ""),
		AccessKey: get("MEMI_S3_ACCESS_KEY", ""),
		SecretKey: get("MEMI_S3_SECRET_KEY", ""),
		Region:    get("MEMI_S3_REGION", "us-east-1"),
	}
	required := []struct{ name, value string }{
		{"MEMI_S3_ENDPOINT", s.Endpoint}, {"MEMI_S3_BUCKET", s.Bucket},
		{"MEMI_S3_ACCESS_KEY", s.AccessKey}, {"MEMI_S3_SECRET_KEY", s.SecretKey},
	}
	set := 0
	for _, r := range required {
		if r.value != "" {
			set++
		}
	}
	if set == 0 {
		return S3Config{}
	}
	if set < len(required) {
		for _, r := range required {
			if r.value == "" {
				bad(r.name, "is required when any MEMI_S3_* variable is set (all of MEMI_S3_ENDPOINT, MEMI_S3_BUCKET, MEMI_S3_ACCESS_KEY and MEMI_S3_SECRET_KEY, or none)")
			}
		}
		return S3Config{}
	}
	if u, err := url.Parse(s.Endpoint); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
		bad("MEMI_S3_ENDPOINT", fmt.Sprintf("must be the http(s) URL of the S3 gateway such as http://seaweedfs:8333, got %q", s.Endpoint))
		return S3Config{}
	}
	return s
}
