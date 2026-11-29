package services

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/vkuryndin/userflow/config"
	"github.com/vkuryndin/userflow/utils"
)

func TestMinIOInvalidConfig(t *testing.T) {
	if _, err := NewMinIOAudit(context.Background(), MinIOConfig{}); err == nil {
		t.Fatal("expected configuration error")
	}
}

var minioConfigPath = flag.String("minio-config", "", "configuration file for real MinIO integration test")

// Run against a real MinIO instance by providing -minio-config.
func TestMinIOAuditIntegration(t *testing.T) {
	if *minioConfigPath == "" {
		t.Skip("-minio-config not provided")
	}
	cfg, err := config.Load(*minioConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Audit.Storage != "minio" {
		t.Fatal("audit.storage must be minio for integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bucket := "user-audit-test-" + time.Now().UTC().Format("20060102150405.000000000")
	bucket = strings.ReplaceAll(bucket, ".", "-")
	audit, err := NewMinIOAudit(ctx, MinIOConfig{Endpoint: cfg.MinIO.Endpoint, AccessKey: cfg.MinIO.AccessKey, SecretKey: cfg.MinIO.SecretKey, Bucket: bucket, Secure: cfg.MinIO.Secure})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		clean, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for obj := range audit.client.ListObjects(clean, bucket, minio.ListObjectsOptions{Recursive: true}) {
			if obj.Err != nil {
				t.Error(obj.Err)
				break
			}
			if err := audit.client.RemoveObject(clean, bucket, obj.Key, minio.RemoveObjectOptions{}); err != nil {
				t.Error(err)
			}
		}
		if err := audit.client.RemoveBucket(clean, bucket); err != nil {
			t.Error(err)
		}
	})
	event := utils.Event{Action: "CREATE", UserID: 42, Timestamp: time.Now().UTC()}
	for i := 0; i < 2; i++ {
		if err := audit.Store(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for obj := range audit.client.ListObjects(ctx, bucket, minio.ListObjectsOptions{Recursive: true}) {
		if obj.Err != nil {
			t.Fatal(obj.Err)
		}
		if !strings.HasPrefix(obj.Key, "audit/") {
			t.Fatalf("unexpected key %s", obj.Key)
		}
		r, err := audit.client.GetObject(ctx, bucket, obj.Key, minio.GetObjectOptions{})
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		var got utils.Event
		if err := json.Unmarshal(b, &got); err != nil || got.Action != event.Action || got.UserID != event.UserID || !got.Timestamp.Equal(event.Timestamp) {
			t.Fatalf("invalid stored event %+v %v", got, err)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("stored %d objects", count)
	}
}
