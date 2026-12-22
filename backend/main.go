package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Avirat2211/url-shortener/config"
	"github.com/Avirat2211/url-shortener/handler"
	"github.com/Avirat2211/url-shortener/shortener"
	"github.com/Avirat2211/url-shortener/store"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/joho/godotenv"
)

const maxBodyBytes = 16 << 10

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	// A .env file is optional; real deployments set the environment directly.
	_ = godotenv.Load()
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	db, err := store.OpenPostgres(startCtx, cfg.Postgres)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := store.Migrate(db); err != nil {
		return err
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         cfg.Redis.Addr,
		Password:     cfg.Redis.Password,
		DB:           cfg.Redis.DB,
		DialTimeout:  cfg.Redis.DialTimeout,
		ReadTimeout:  cfg.Redis.IOTimeout,
		WriteTimeout: cfg.Redis.IOTimeout,
	})
	defer rdb.Close()
	// Redis is optional, so an unreachable cache is a warning, not a failure.
	if err := rdb.Ping(startCtx).Err(); err != nil {
		log.Warn("redis unreachable at startup; serving without cache until it recovers", "err", err)
	}

	enc := shortener.NewEncoder(cfg.ShortCodeSecret)
	pg := store.NewPostgres(db, enc)
	st := store.NewCached(pg, rdb, cfg.CacheTTL, cfg.NegativeCacheTTL, log)
	h := handler.New(handler.Options{
		Store:           st,
		Accounts:        pg,
		BaseURL:         cfg.BaseURL,
		Log:             log,
		SessionTTL:      cfg.SessionTTL,
		AuthRateLimit:   cfg.AuthRateLimit,
		CreateRateLimit: cfg.CreateRateLimit,
		Ready:           map[string]handler.Check{"postgres": db.PingContext},
		Info:            map[string]handler.Check{"redis": func(ctx context.Context) error { return rdb.Ping(ctx).Err() }},
	})

	gin.SetMode(cfg.GinMode)
	r := gin.New()
	// Gin trusts X-Forwarded-For from anyone by default, which would let clients
	// pick their own address and dodge the rate limits.
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}
	r.Use(gin.Recovery(), accessLog(log), limits(cfg.RequestTimeout))
	r.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.AllowedOrigins,
		AllowMethods:     []string{"GET", "POST", "DELETE"},
		AllowHeaders:     []string{"Origin", "Content-Type"},
		AllowCredentials: true, // the session cookie
	}))
	h.Register(r)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr, "base_url", cfg.BaseURL)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutCtx); err != nil {
			return err
		}
	}
	return nil
}

// limits caps request body size and bounds total time spent per request.
func limits(timeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func accessLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		status := c.Writer.Status()
		level := slog.LevelDebug
		if status >= 500 {
			level = slog.LevelError
		}
		log.Log(c.Request.Context(), level, "request",
			"method", c.Request.Method, "path", c.FullPath(), "status", status,
			"duration_ms", time.Since(start).Milliseconds())
	}
}
