package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type Config struct {
	HTTPAddr  string    `json:"http_addr"`
	RateLimit RateLimit `json:"rate_limit"`
	Audit     Audit     `json:"audit"`
	MinIO     MinIO     `json:"minio"`
}
type RateLimit struct {
	Enabled bool `json:"enabled"`
	RPS     int  `json:"rps"`
	Burst   int  `json:"burst"`
}
type Audit struct {
	Storage   string `json:"storage"`
	Workers   int    `json:"workers"`
	QueueSize int    `json:"queue_size"`
}
type MinIO struct {
	Endpoint  string `json:"endpoint"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	Bucket    string `json:"bucket"`
	Secure    bool   `json:"secure"`
}

func Defaults() Config {
	return Config{HTTPAddr: ":8080", RateLimit: RateLimit{Enabled: true, RPS: 1000, Burst: 5000}, Audit: Audit{Storage: "minio", Workers: 4, QueueSize: 256}, MinIO: MinIO{Endpoint: "127.0.0.1:9000", Bucket: "user-audit"}}
}

func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config %s: %w", path, err)
	}
	defer f.Close()
	cfg := Defaults()
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	// Decode through a pointer to reject a top-level JSON null.
	p := &cfg
	if err := decoder.Decode(&p); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if p == nil {
		return Config{}, fmt.Errorf("config must be an object")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return Config{}, fmt.Errorf("config must contain exactly one JSON object")
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.HTTPAddr) == "" {
		return fmt.Errorf("http_addr is required")
	}
	if c.RateLimit.RPS <= 0 {
		return fmt.Errorf("rate_limit.rps must be positive")
	}
	if c.RateLimit.Burst <= 0 {
		return fmt.Errorf("rate_limit.burst must be positive")
	}
	if c.Audit.Workers <= 0 || c.Audit.QueueSize <= 0 {
		return fmt.Errorf("audit.workers and audit.queue_size must be positive")
	}
	switch c.Audit.Storage {
	case "log":
		return nil
	case "minio":
		if strings.TrimSpace(c.MinIO.Endpoint) == "" || strings.TrimSpace(c.MinIO.AccessKey) == "" || strings.TrimSpace(c.MinIO.SecretKey) == "" || strings.TrimSpace(c.MinIO.Bucket) == "" {
			return fmt.Errorf("minio endpoint, access_key, secret_key and bucket are required")
		}
		if strings.Contains(c.MinIO.Endpoint, "://") {
			return fmt.Errorf("minio.endpoint must not include a URL scheme")
		}
	default:
		return fmt.Errorf("audit.storage must be minio or log")
	}
	return nil
}
