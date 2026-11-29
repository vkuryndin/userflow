package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"http_addr":":8082","rate_limit":{"enabled":false},"audit":{"storage":"log"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8082" || cfg.RateLimit.Enabled || cfg.RateLimit.RPS != 1000 || cfg.RateLimit.Burst != 5000 || cfg.Audit.Workers != 4 || cfg.Audit.Storage != "log" {
		t.Fatal("unexpected configuration")
	}
}
func TestLoadMinIO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"minio":{"endpoint":"example.test:9000","access_key":"test","secret_key":"test-password","secure":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MinIO.Endpoint != "example.test:9000" || !cfg.MinIO.Secure || cfg.MinIO.Bucket != "user-audit" {
		t.Fatal("unexpected MinIO configuration")
	}
}
func TestLoadInvalid(t *testing.T) {
	for _, body := range []string{`null`, `[]`, `{`, `{"unknown":1}`, `{"audit":{"storage":"log"}} {}`, `{"audit":{"storage":"invalid"}}`, `{"audit":{"storage":"log","workers":0}}`, `{"audit":{"storage":"log","queue_size":-1}}`, `{"rate_limit":{"burst":0}}`, `{"audit":{"storage":"log"},"rate_limit":{"rps":0}}`, `{"audit":{"storage":"log"},"rate_limit":{"rps":-1}}`, `{"audit":{"storage":"log"},"rate_limit":{"rps":"1000"}}`, `{"rate_limit":{"enabled":"true"}}`, `{}`, `{"http_addr":""}`, `{"minio":{"endpoint":"http://localhost:9000","access_key":"a","secret_key":"b"}}`} {
		t.Run(body, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("expected missing file error")
	}
}

func TestLoadCustomRateLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"rate_limit":{"enabled":true,"rps":100000,"burst":2000},"audit":{"storage":"log"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.RateLimit.Enabled || cfg.RateLimit.RPS != 100000 || cfg.RateLimit.Burst != 2000 {
		t.Fatalf("unexpected rate limit: %+v", cfg.RateLimit)
	}
}
