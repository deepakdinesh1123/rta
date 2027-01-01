package s3

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/deepakdinesh1123/rta/backend/internal/config"
)

// Client wraps AWS S3 client operations for backend readiness checks.
type Client struct {
	s3Client *s3.Client
	bucket   string
}

// NewClient initializes a new S3 client wrapper.
func NewClient(cfg *config.Config) *Client {
	credProvider := credentials.NewStaticCredentialsProvider(
		cfg.S3.AccessKeyID,
		cfg.S3.SecretAccessKey,
		"",
	)

	opts := s3.Options{
		Region:       cfg.S3.Region,
		Credentials:  credProvider,
		UsePathStyle: cfg.S3.ForcePathStyle,
	}
	if cfg.S3.Endpoint != "" {
		opts.BaseEndpoint = aws.String(cfg.S3.Endpoint)
	}

	return &Client{
		s3Client: s3.New(opts),
		bucket:   cfg.S3.Bucket,
	}
}

// CheckReadiness verifies S3 connectivity by issuing a minimal ListObjectsV2 check.
func (c *Client) CheckReadiness(ctx context.Context) error {
	_, err := c.s3Client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket:  aws.String(c.bucket),
		MaxKeys: aws.Int32(1),
	})
	return err
}

