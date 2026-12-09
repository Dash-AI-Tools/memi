// Command memi runs the Memi collective-memory server.
//
//	memi [serve]     apply migrations, then serve HTTP (default)
//	memi migrate     apply migrations and exit
//	memi healthcheck GET /healthz on the local server; exit 0 if healthy
//	memi version     print the version
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // IANA timezone database for scratch/distroless images

	"github.com/Dash-AI-Tools/memi/internal/config"
	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/db"
	"github.com/Dash-AI-Tools/memi/internal/httpapi"
	"github.com/Dash-AI-Tools/memi/internal/mcpserver"
	"github.com/Dash-AI-Tools/memi/internal/objectstore"
	"github.com/Dash-AI-Tools/memi/internal/server"
	"github.com/Dash-AI-Tools/memi/internal/web"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "migrate":
		err = migrate()
	case "healthcheck":
		err = healthcheck(os.Getenv("MEMI_ADDR"))
	case "version", "--version", "-v":
		fmt.Println("memi", version)
	case "help", "--help", "-h":
		fmt.Fprintln(os.Stderr, "usage: memi [serve|migrate|healthcheck|version]")
	default:
		fmt.Fprintf(os.Stderr, "memi: unknown command %q\nusage: memi [serve|migrate|healthcheck|version]\n", cmd)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "memi:", err)
		os.Exit(1)
	}
}

func loadConfig() (config.Config, error) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return cfg, fmt.Errorf("invalid configuration:\n%w", err)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel})))
	return cfg, nil
}

func migrate() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	slog.Info("migrations applied")
	return nil
}

func serve() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	objects, err := newObjectStore(ctx, cfg.S3)
	if err != nil {
		return err
	}
	svc := core.NewService(pool, core.Config{
		DefaultTimezone: cfg.DefaultTimezone,
		DefaultCurrency: cfg.DefaultCurrency,
		MaxUploadBytes:  cfg.MaxUploadBytes,
		BaseURL:         cfg.BaseURL,
		AllowSignup:     cfg.AllowSignup,
		Objects:         objects,
	})
	if objects != nil {
		go svc.RunObjectPurger(ctx, time.Minute)
	} else if n, err := svc.CountObjectAttachments(ctx); err == nil && n > 0 {
		slog.Warn("object storage is not configured but some attachments are stored there; they cannot be downloaded or cleaned up until MEMI_S3_* is set again",
			"attachments", n)
	}
	// Adapters (MCP, REST API) are wired in here as they are implemented.
	srv := server.New(cfg, svc, server.Handlers{
		MCP: mcpserver.New(svc, version),
		API: httpapi.New(svc),
		Web: web.New(cfg, svc),
	})
	slog.Info("memi starting", "version", version)
	return srv.ListenAndServe(ctx)
}

// newObjectStore connects image attachment storage when MEMI_S3_* is set and
// returns nil (PostgreSQL only) otherwise. An unreachable gateway is logged
// but does not stop startup: only image uploads and downloads need it.
func newObjectStore(ctx context.Context, s3 config.S3Config) (core.ObjectStore, error) {
	if !s3.Enabled() {
		slog.Info("attachment storage: PostgreSQL")
		return nil, nil
	}
	store, err := objectstore.New(objectstore.Config{Endpoint: s3.Endpoint, Bucket: s3.Bucket,
		AccessKey: s3.AccessKey, SecretKey: s3.SecretKey, Region: s3.Region})
	if err != nil {
		return nil, err
	}
	slog.Info("attachment storage: images in S3 bucket, other files in PostgreSQL", "endpoint", s3.Endpoint, "bucket", s3.Bucket)
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := store.Check(checkCtx); err != nil {
		slog.Warn("S3 bucket is not reachable; image uploads and downloads will fail until it is", "endpoint", s3.Endpoint, "bucket", s3.Bucket, "err", err)
	}
	return store, nil
}

// healthcheck probes the local server's /healthz; used by the container
// HEALTHCHECK, so it must not need DATABASE_URL.
func healthcheck(addr string) error {
	if strings.TrimSpace(addr) == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("MEMI_ADDR %q: %w", addr, err)
	}
	if port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz returned %s", resp.Status)
	}
	return nil
}
