package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Dash-AI-Tools/memi/internal/config"
)

func TestHealthcheck(t *testing.T) {
	status := http.StatusOK
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	defer ts.Close()
	_, port, _ := net.SplitHostPort(ts.Listener.Addr().String())

	if err := healthcheck(":" + port); err != nil {
		t.Fatalf("healthy server: %v", err)
	}
	if err := healthcheck("0.0.0.0:" + port); err != nil {
		t.Fatalf("host part is ignored: %v", err)
	}
	status = http.StatusServiceUnavailable
	if err := healthcheck(":" + port); err == nil {
		t.Fatal("503 must fail")
	}
	ts.Close()
	if err := healthcheck(":" + port); err == nil {
		t.Fatal("connection refused must fail")
	}
	if err := healthcheck("garbage"); err == nil {
		t.Fatal("bad address must fail")
	}
}

func TestNewObjectStore(t *testing.T) {
	ctx := context.Background()
	st, err := newObjectStore(ctx, config.S3Config{})
	if err != nil || st != nil {
		t.Fatalf("disabled: %v %v", st, err)
	}
	// An unreachable gateway must not stop startup.
	st, err = newObjectStore(ctx, config.S3Config{Endpoint: "http://127.0.0.1:1", Bucket: "memi", AccessKey: "a", SecretKey: "b", Region: "us-east-1"})
	if err != nil || st == nil {
		t.Fatalf("unreachable: %v %v", st, err)
	}
}
