package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	seaweedImage  = "chrislusf/seaweedfs:latest"
	defaultBucket = "rta-telemetry"
)

type seaweedFSContainer struct {
	URL       string
	ctr       testcontainers.Container
	closeOnce sync.Once
}

// startSeaweedFS starts an ephemeral SeaweedFS S3 container via testcontainers-go,
// creates the default "rta-telemetry" bucket, and registers automatic cleanup with t.Cleanup.
func startSeaweedFS(t testing.TB) *seaweedFSContainer {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	ctr, err := testcontainers.Run(
		ctx,
		seaweedImage,
		testcontainers.WithCmd("server", "-s3", "-dir=/data", "-s3.port=8333"),
		testcontainers.WithExposedPorts("8333/tcp"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("8333/tcp").WithStartupTimeout(30*time.Second)),
	)
	if err != nil {
		t.Fatalf("failed to start seaweedfs testcontainer: %v", err)
	}

	s := &seaweedFSContainer{ctr: ctr}
	t.Cleanup(s.Close)

	endpoint, err := ctr.Endpoint(ctx, "http")
	if err != nil {
		t.Fatalf("failed to resolve seaweedfs endpoint: %v", err)
	}
	s.URL = endpoint

	if err := ensureBucketReady(ctx, endpoint, defaultBucket); err != nil {
		t.Fatalf("failed to initialize seaweedfs bucket %q: %v", defaultBucket, err)
	}

	return s
}

// Close terminates the SeaweedFS container. Safe to call multiple times (e.g. to simulate an S3 outage).
func (s *seaweedFSContainer) Close() {
	s.closeOnce.Do(func() {
		if s.ctr != nil {
			_ = testcontainers.TerminateContainer(s.ctr)
		}
	})
}

func ensureBucketReady(ctx context.Context, endpoint, bucket string) error {
	client := &http.Client{Timeout: 3 * time.Second}
	url := fmt.Sprintf("%s/%s", endpoint, bucket)

	var lastErr error
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusConflict {
				return nil
			}
			lastErr = fmt.Errorf("unexpected status %d creating bucket", resp.StatusCode)
		} else {
			lastErr = err
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for seaweedfs S3 bucket %q: %w", bucket, lastErr)
}
