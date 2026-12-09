// Package objectstore stores attachment bytes in an S3-compatible bucket,
// such as a SeaweedFS S3 gateway. It only moves bytes; internal/core decides
// what is stored here and who may read it.
package objectstore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Config locates the bucket.
type Config struct {
	Endpoint  string // http(s) URL of the S3 gateway, for example http://seaweedfs:8333
	Bucket    string
	AccessKey string
	SecretKey string
	Region    string
}

// Store is a bucket reached through the S3 API with path-style addressing.
type Store struct {
	client *minio.Client
	bucket string
}

// putTimeout bounds one upload so an unreachable gateway fails the request
// instead of hanging it.
const putTimeout = 60 * time.Second

// New builds a Store. It does not contact the gateway; call Check for that.
func New(cfg Config) (*Store, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("objectstore: endpoint must be an http(s) URL, got %q", cfg.Endpoint)
	}
	secure := u.Scheme == "https"
	tr, err := minio.DefaultTransport(secure)
	if err != nil {
		return nil, err
	}
	// Fail fast when the gateway is down rather than waiting for the OS
	// connect timeout on every retry.
	tr.DialContext = (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	tr.ResponseHeaderTimeout = 30 * time.Second
	client, err := minio.New(u.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:       secure,
		Region:       cfg.Region,
		BucketLookup: minio.BucketLookupPath,
		Transport:    tr,
		MaxRetries:   2,
	})
	if err != nil {
		return nil, fmt.Errorf("objectstore: %w", err)
	}
	return &Store{client: client, bucket: cfg.Bucket}, nil
}

// Check verifies that the bucket exists and the credentials can see it.
func (s *Store) Check(ctx context.Context) error {
	ok, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("bucket %q does not exist; create it on the S3 gateway", s.bucket)
	}
	return nil
}

// Put writes data under key.
func (s *Store) Put(ctx context.Context, key, contentType string, data []byte) error {
	ctx, cancel := context.WithTimeout(ctx, putTimeout)
	defer cancel()
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType, DisableMultipart: true})
	return err
}

// Get opens the object stored under key. A missing object is fs.ErrNotExist.
// The first request is made before Get returns, so outages surface here
// rather than halfway through a response.
func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, notExist(err)
	}
	if _, err := obj.Stat(); err != nil {
		_ = obj.Close()
		return nil, notExist(err)
	}
	return obj, nil
}

// Delete removes the object under key. A missing object is not an error.
func (s *Store) Delete(ctx context.Context, key string) error {
	err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
	if err != nil && isNotFound(err) {
		return nil
	}
	return err
}

func isNotFound(err error) bool {
	r := minio.ToErrorResponse(err)
	return r.Code == "NoSuchKey" || r.StatusCode == http.StatusNotFound && r.Code != "NoSuchBucket"
}

func notExist(err error) error {
	if isNotFound(err) {
		return fmt.Errorf("%w: %v", fs.ErrNotExist, err)
	}
	return err
}
