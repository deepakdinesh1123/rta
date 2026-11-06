package s3

import (
	"context"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/deepakdinesh1123/rta/backend/internal/config"
)

// Client wraps AWS S3 client operations.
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

// Bucket returns the configured S3 bucket name.
func (c *Client) Bucket() string {
	return c.bucket
}

// RawClient returns the underlying AWS SDK s3.Client.
func (c *Client) RawClient() *s3.Client {
	return c.s3Client
}

// GetObject retrieves an object or byte-range from S3.
func (c *Client) GetObject(ctx context.Context, key string, rangeHeader string) (*s3.GetObjectOutput, error) {
	input := &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}
	if rangeHeader != "" {
		input.Range = aws.String(rangeHeader)
	}
	return c.s3Client.GetObject(ctx, input)
}

// HeadObject retrieves metadata for an object in S3.
func (c *Client) HeadObject(ctx context.Context, key string) (*s3.HeadObjectOutput, error) {
	return c.s3Client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
}

// ListObjectsV2 lists objects under a given prefix.
func (c *Client) ListObjectsV2(ctx context.Context, prefix string, maxKeys int32) (*s3.ListObjectsV2Output, error) {
	input := &s3.ListObjectsV2Input{
		Bucket: aws.String(c.bucket),
		Prefix: aws.String(prefix),
	}
	if maxKeys > 0 {
		input.MaxKeys = aws.Int32(maxKeys)
	}
	return c.s3Client.ListObjectsV2(ctx, input)
}

// PutObject uploads an object to S3.
func (c *Client) PutObject(ctx context.Context, key string, body io.Reader, contentLength int64, contentType string) (*s3.PutObjectOutput, error) {
	input := &s3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(key),
		Body:          body,
		ContentLength: aws.Int64(contentLength),
		ContentType:   aws.String(contentType),
	}
	return c.s3Client.PutObject(ctx, input)
}

// CheckReadiness verifies S3 connectivity by issuing a minimal ListObjectsV2 check.
func (c *Client) CheckReadiness(ctx context.Context) error {
	_, err := c.s3Client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket:  aws.String(c.bucket),
		MaxKeys: aws.Int32(1),
	})
	return err
}

