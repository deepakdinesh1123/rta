package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	rtaS3 "github.com/deepakdinesh1123/rta/backend/internal/s3"
	"go.uber.org/zap"
)

// StorageProxyService handles authenticated streaming byte-range requests from private S3.
type StorageProxyService struct {
	s3Client *rtaS3.Client
	cache    *FooterCache
	logger   *zap.Logger
}

// NewStorageProxyService initializes a new StorageProxyService.
func NewStorageProxyService(s3Client *rtaS3.Client, cache *FooterCache, logger *zap.Logger) *StorageProxyService {
	return &StorageProxyService{
		s3Client: s3Client,
		cache:    cache,
		logger:   logger,
	}
}

// ServeObject streams an object or byte-range from S3 to the client.
func (s *StorageProxyService) ServeObject(w http.ResponseWriter, r *http.Request, path string) {
	// Clean path
	path = strings.TrimPrefix(path, "/")
	if path == "" || strings.Contains(path, "..") {
		http.Error(w, `{"error":"invalid storage path"}`, http.StatusBadRequest)
		return
	}

	rangeHeader := r.Header.Get("Range")

	// 1. Check in-memory Parquet footer cache
	if rangeHeader != "" && s.cache != nil {
		if cachedData, ok := s.cache.Get(path, rangeHeader); ok {
			w.Header().Set("Content-Type", "application/vnd.apache.parquet")
			w.Header().Set("Accept-Ranges", "bytes")
			w.Header().Set("Content-Length", strconv.Itoa(len(cachedData)))
			w.Header().Set("X-Cache", "HIT")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(cachedData)
			return
		}
	}

	// 2. Fetch object or range from S3
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	obj, err := s.s3Client.GetObject(ctx, path, rangeHeader)
	if err != nil {
		s.handleS3Error(w, err, path)
		return
	}
	defer func() { _ = obj.Body.Close() }()

	// 3. Set standard Parquet and Range response headers
	w.Header().Set("Content-Type", "application/vnd.apache.parquet")
	w.Header().Set("Accept-Ranges", "bytes")
	if obj.ETag != nil {
		w.Header().Set("ETag", *obj.ETag)
	}
	if obj.LastModified != nil {
		w.Header().Set("Last-Modified", obj.LastModified.UTC().Format(http.TimeFormat))
	}

	var totalSize int64
	if obj.ContentRange != nil {
		w.Header().Set("Content-Range", *obj.ContentRange)
		// Parse total size from "bytes start-end/total"
		if slashIdx := strings.LastIndex(*obj.ContentRange, "/"); slashIdx != -1 {
			totalSize, _ = strconv.ParseInt((*obj.ContentRange)[slashIdx+1:], 10, 64)
		}
	}

	contentLength := int64(0)
	if obj.ContentLength != nil {
		contentLength = *obj.ContentLength
		w.Header().Set("Content-Length", strconv.FormatInt(contentLength, 10))
	}

	// Determine status code
	statusCode := http.StatusOK
	if obj.ContentRange != nil {
		statusCode = http.StatusPartialContent
	}
	w.Header().Set("X-Cache", "MISS")

	// 4. Cache if this is a footer read
	isFooter := rangeHeader != "" && contentLength > 0 && contentLength <= 65536 &&
		(totalSize == 0 || IsLikelyFooterRequest(rangeHeader, totalSize))

	if isFooter && s.cache != nil {
		var buf bytes.Buffer
		w.WriteHeader(statusCode)
		tee := io.TeeReader(obj.Body, w)
		_, _ = buf.ReadFrom(tee)
		s.cache.Set(path, rangeHeader, buf.Bytes())
		return
	}

	// 5. Standard streaming copy to client
	w.WriteHeader(statusCode)
	_, _ = io.Copy(w, obj.Body)
}

func (s *StorageProxyService) handleS3Error(w http.ResponseWriter, err error, path string) {
	var noKey *types.NoSuchKey
	var notFound *types.NotFound
	if errors.As(err, &noKey) || errors.As(err, &notFound) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"object not found","path":"` + path + `"}`))
		return
	}

	var invalidRange *types.InvalidObjectState
	if errors.As(err, &invalidRange) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		_, _ = w.Write([]byte(`{"error":"invalid range requested"}`))
		return
	}

	s.logger.Error("S3 storage proxy error", zap.String("path", path), zap.Error(err))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	_, _ = w.Write([]byte(`{"error":"storage read failure: ` + err.Error() + `"}`))
}

