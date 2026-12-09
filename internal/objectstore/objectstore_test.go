package objectstore

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"testing"
)

// testStore connects to the bucket named by MEMI_TEST_S3_* or skips.
// Locally: weed server -s3 with an identity, then create the bucket.
func testStore(t *testing.T) *Store {
	t.Helper()
	ep := os.Getenv("MEMI_TEST_S3_ENDPOINT")
	if ep == "" {
		t.Skip("MEMI_TEST_S3_ENDPOINT not set; point it at a SeaweedFS S3 gateway to run object storage tests")
	}
	get := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return def
	}
	s, err := New(Config{Endpoint: ep, Bucket: get("MEMI_TEST_S3_BUCKET", "memi"),
		AccessKey: get("MEMI_TEST_S3_ACCESS_KEY", "memitest"), SecretKey: get("MEMI_TEST_S3_SECRET_KEY", "memitestsecret"),
		Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Check(context.Background()); err != nil {
		t.Fatalf("check: %v", err)
	}
	return s
}

func TestRoundTrip(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	key := "test/" + t.Name() + "/photo.png"
	data := []byte("\x89PNG\r\n\x1a\nfake image bytes")
	if err := s.Put(ctx, key, "image/png", data); err != nil {
		t.Fatalf("put: %v", err)
	}
	rc, err := s.Get(ctx, key)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || string(got) != string(data) {
		t.Fatalf("read back %q, %v", got, err)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("second delete must succeed: %v", err)
	}
	if _, err := s.Get(ctx, key); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("get after delete = %v, want fs.ErrNotExist", err)
	}
}

func TestWrongCredentials(t *testing.T) {
	testStore(t)
	s, err := New(Config{Endpoint: os.Getenv("MEMI_TEST_S3_ENDPOINT"), Bucket: "memi", AccessKey: "nobody", SecretKey: "wrong", Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(context.Background(), "test/denied", "image/png", []byte("x")); err == nil {
		t.Fatal("put with wrong credentials succeeded")
	}
}

func TestUnreachable(t *testing.T) {
	s, err := New(Config{Endpoint: "http://127.0.0.1:1", Bucket: "memi", AccessKey: "a", SecretKey: "b", Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Put(ctx, "k", "image/png", []byte("x")); err == nil {
		t.Error("put to an unreachable gateway succeeded")
	}
	if _, err := s.Get(ctx, "k"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("get from an unreachable gateway = %v, want a non-NotExist error", err)
	}
	if err := s.Delete(ctx, "k"); err == nil {
		t.Error("delete on an unreachable gateway succeeded")
	}
}
