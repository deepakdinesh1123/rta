package parquetexporter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"go.uber.org/zap"
)

// S3Uploader handles streaming uploads of immutable Parquet files to S3-compatible storage.
type S3Uploader struct {
	client *s3.Client
	bucket string
	prefix string
	logger *zap.Logger
}

// NewS3Uploader initializes an S3Uploader client using standard AWS SDK v2.
func NewS3Uploader(cfg StorageConfig, logger *zap.Logger) (*S3Uploader, error) {
	if !cfg.Enabled {
		return nil, nil
	}

	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}

	credProvider := credentials.NewStaticCredentialsProvider("any", "any", "")
	if ak := os.Getenv("AWS_ACCESS_KEY_ID"); ak != "" {
		credProvider = credentials.NewStaticCredentialsProvider(
			ak,
			os.Getenv("AWS_SECRET_ACCESS_KEY"),
			os.Getenv("AWS_SESSION_TOKEN"),
		)
	}

	opts := s3.Options{
		Region:       region,
		Credentials:  credProvider,
		UsePathStyle: cfg.ForcePathStyle,
	}
	if cfg.Endpoint != "" {
		opts.BaseEndpoint = aws.String(cfg.Endpoint)
	}

	client := s3.New(opts)

	return &S3Uploader{
		client: client,
		bucket: cfg.Bucket,
		prefix: cfg.Prefix,
		logger: logger,
	}, nil
}

// EnsureBucket ensures the destination bucket exists before uploading.
func (u *S3Uploader) EnsureBucket(ctx context.Context) error {
	if u == nil {
		return nil
	}
	_, err := u.client.CreateBucket(ctx, &s3.CreateBucketInput{
		Bucket: aws.String(u.bucket),
	})
	if err != nil {
		u.logger.Debug("CreateBucket notice (bucket may already exist)", zap.Error(err))
	}
	return nil
}

// UploadFile streams a completed Parquet file to S3-compatible object storage.
func (u *S3Uploader) UploadFile(ctx context.Context, localPath string, signal string) (string, error) {
	if u == nil {
		return "", nil
	}

	file, err := os.Open(localPath)
	if err != nil {
		return "", fmt.Errorf("failed to open local file %s for s3 upload: %w", localPath, err)
	}
	defer func() { _ = file.Close() }()

	filename := filepath.Base(localPath)
	var key string
	if u.prefix != "" {
		key = fmt.Sprintf("%s/%s/%s", strings.Trim(u.prefix, "/"), signal, filename)
	} else {
		key = fmt.Sprintf("%s/%s", signal, filename)
	}

	_, err = u.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(u.bucket),
		Key:         aws.String(key),
		Body:        file,
		ContentType: aws.String("application/vnd.apache.parquet"),
	})
	if err != nil {
		return "", fmt.Errorf("failed to upload s3://%s/%s: %w", u.bucket, key, err)
	}

	s3URI := fmt.Sprintf("s3://%s/%s", u.bucket, key)
	u.logger.Info("Uploaded Parquet file to S3",
		zap.String("local_path", localPath),
		zap.String("s3_uri", s3URI),
	)
	return s3URI, nil
}

