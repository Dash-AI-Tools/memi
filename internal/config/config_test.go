package config

import (
	"log/slog"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8080" || c.BaseURL != "http://localhost:8080" || !c.AllowSignup || !c.TrustProxy ||
		c.MaxUploadBytes != 10<<20 || c.DefaultTimezone != "UTC" || c.DefaultCurrency != "USD" || c.LogLevel != slog.LevelInfo {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.SecureCookies() {
		t.Fatal("http base url must not be secure")
	}
}

func TestInvalid(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"missing db", map[string]string{}, "DATABASE_URL"},
		{"bad bool", map[string]string{"MEMI_ALLOW_SIGNUP": "maybe"}, "MEMI_ALLOW_SIGNUP"},
		{"bad upload", map[string]string{"MEMI_MAX_UPLOAD_MB": "zero"}, "MEMI_MAX_UPLOAD_MB"},
		{"bad tz", map[string]string{"MEMI_DEFAULT_TIMEZONE": "Mars/Base"}, "MEMI_DEFAULT_TIMEZONE"},
		{"bad currency", map[string]string{"MEMI_DEFAULT_CURRENCY": "dollars"}, "MEMI_DEFAULT_CURRENCY"},
		{"bad level", map[string]string{"MEMI_LOG_LEVEL": "loud"}, "MEMI_LOG_LEVEL"},
		{"bad url", map[string]string{"MEMI_BASE_URL": "ftp//x"}, "MEMI_BASE_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := map[string]string{"DATABASE_URL": "postgres://x"}
			if tt.name == "missing db" {
				m = map[string]string{}
			}
			for k, v := range tt.env {
				m[k] = v
			}
			_, err := Load(env(m))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want error naming %s, got %v", tt.want, err)
			}
		})
	}
}

func TestOverrides(t *testing.T) {
	c, err := Load(env(map[string]string{
		"DATABASE_URL": "postgres://x", "MEMI_BASE_URL": "https://memi.example.com/", "MEMI_ALLOW_SIGNUP": "false",
		"MEMI_DEFAULT_CURRENCY": "eur", "MEMI_DEFAULT_TIMEZONE": "Europe/Madrid", "MEMI_MAX_UPLOAD_MB": "2", "MEMI_LOG_LEVEL": "debug",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.SecureCookies() || c.BaseURL != "https://memi.example.com" || c.AllowSignup || c.DefaultCurrency != "EUR" ||
		c.MaxUploadBytes != 2<<20 || c.LogLevel != slog.LevelDebug {
		t.Fatalf("%+v", c)
	}
}

func TestS3(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x"}
	with := func(kv ...string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	c, err := Load(env(base))
	if err != nil || c.S3.Enabled() {
		t.Fatalf("unset: %+v %v", c.S3, err)
	}
	c, err = Load(env(with("MEMI_S3_ENDPOINT", "http://seaweedfs:8333/", "MEMI_S3_BUCKET", "memi",
		"MEMI_S3_ACCESS_KEY", "ak", "MEMI_S3_SECRET_KEY", "sk")))
	if err != nil || !c.S3.Enabled() || c.S3.Endpoint != "http://seaweedfs:8333" || c.S3.Region != "us-east-1" {
		t.Fatalf("all set: %+v %v", c.S3, err)
	}
	_, err = Load(env(with("MEMI_S3_ENDPOINT", "http://seaweedfs:8333", "MEMI_S3_ACCESS_KEY", "ak")))
	if err == nil || !strings.Contains(err.Error(), "MEMI_S3_BUCKET") || !strings.Contains(err.Error(), "MEMI_S3_SECRET_KEY") ||
		strings.Contains(err.Error(), "MEMI_S3_ENDPOINT:") {
		t.Fatalf("partial: %v", err)
	}
	for _, ep := range []string{"seaweedfs:8333", "ftp://x", "http://x/bucket"} {
		_, err = Load(env(with("MEMI_S3_ENDPOINT", ep, "MEMI_S3_BUCKET", "memi", "MEMI_S3_ACCESS_KEY", "ak", "MEMI_S3_SECRET_KEY", "sk")))
		if err == nil || !strings.Contains(err.Error(), "MEMI_S3_ENDPOINT") {
			t.Errorf("endpoint %q: %v", ep, err)
		}
	}
}
