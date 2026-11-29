// Verifies the objects written by the running Docker container, not by a test fixture.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/vkuryndin/userflow/config"
	"github.com/vkuryndin/userflow/utils"
)

func check(ctx context.Context, client *minio.Client, bucket string, id int) (bool, error) {
	seen := map[string]bool{}
	for obj := range client.ListObjects(ctx, bucket, minio.ListObjectsOptions{Recursive: true}) {
		if obj.Err != nil {
			return false, obj.Err
		}
		if !strings.HasPrefix(obj.Key, "audit/") {
			return false, fmt.Errorf("unexpected object key %q", obj.Key)
		}
		reader, err := client.GetObject(ctx, bucket, obj.Key, minio.GetObjectOptions{})
		if err != nil {
			return false, err
		}
		var event utils.Event
		err = json.NewDecoder(reader).Decode(&event)
		_ = reader.Close()
		if err != nil {
			return false, fmt.Errorf("decode %s: %w", obj.Key, err)
		}
		if event.UserID != id || event.Timestamp.IsZero() {
			return false, fmt.Errorf("unexpected event in %s: %+v", obj.Key, event)
		}
		switch event.Action {
		case "CREATE", "UPDATE", "DELETE":
		default:
			return false, fmt.Errorf("unexpected audit action %q", event.Action)
		}
		if seen[event.Action] {
			return false, fmt.Errorf("duplicate audit action %q", event.Action)
		}
		seen[event.Action] = true
	}
	return len(seen) == 3, nil
}

func run() error {
	if len(os.Args) != 3 {
		return fmt.Errorf("usage: audit.go CONFIG USER_ID")
	}
	cfg, err := config.Load(os.Args[1])
	if err != nil {
		return err
	}
	id, err := strconv.Atoi(os.Args[2])
	if err != nil || id <= 0 {
		return fmt.Errorf("invalid user ID %q", os.Args[2])
	}
	client, err := minio.New(cfg.MinIO.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.MinIO.AccessKey, cfg.MinIO.SecretKey, ""),
		Secure: cfg.MinIO.Secure,
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		ok, err := check(ctx, client, cfg.MinIO.Bucket, id)
		if err != nil {
			return err
		}
		if ok {
			fmt.Printf("PASS: MinIO contains CREATE, UPDATE and DELETE JSON events for user %d\n", id)
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for all three audit objects: %w", ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}
