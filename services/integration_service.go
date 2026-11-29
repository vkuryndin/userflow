package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/vkuryndin/userflow/utils"
)

type MinIOConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	Secure    bool
}

type MinIOAudit struct {
	client *minio.Client
	bucket string
}

// NewMinIOAudit verifies connectivity and creates the audit bucket if needed.
func NewMinIOAudit(ctx context.Context, cfg MinIOConfig) (*MinIOAudit, error) {
	if cfg.Endpoint == "" || cfg.AccessKey == "" || cfg.SecretKey == "" || cfg.Bucket == "" {
		return nil, fmt.Errorf("MinIO endpoint, credentials and bucket are required")
	}
	client, err := minio.New(cfg.Endpoint, &minio.Options{Creds: credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""), Secure: cfg.Secure})
	if err != nil {
		return nil, fmt.Errorf("initialize MinIO: %w", err)
	}
	exists, err := client.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("check audit bucket: %w", err)
	}
	if !exists {
		if err := client.MakeBucket(ctx, cfg.Bucket, minio.MakeBucketOptions{}); err != nil {
			// Another process may have created the bucket concurrently.
			exists, checkErr := client.BucketExists(ctx, cfg.Bucket)
			if checkErr != nil || !exists {
				return nil, fmt.Errorf("create audit bucket: %w", err)
			}
		}
	}
	return &MinIOAudit{client: client, bucket: cfg.Bucket}, nil
}

func (s *MinIOAudit) Store(ctx context.Context, event utils.Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return err
	}
	key := fmt.Sprintf("audit/%s/%s-%s.json", event.Timestamp.UTC().Format("2006/01/02"), event.Action, hex.EncodeToString(token[:]))
	_, err = s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(payload), int64(len(payload)), minio.PutObjectOptions{ContentType: "application/json"})
	return err
}
