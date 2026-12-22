// Package config loads and validates all runtime configuration from the
// environment. Every setting the service reads is defined here.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port           string
	BaseURL        string // public prefix for short links, e.g. https://sho.rt
	AllowedOrigins []string
	GinMode        string
	RequestTimeout time.Duration
	// TrustedProxies are the addresses or CIDRs whose X-Forwarded-For is
	// believed. Empty means clients connect directly.
	TrustedProxies []string

	SessionTTL time.Duration
	// Requests per minute per client; 0 disables the limit.
	AuthRateLimit, CreateRateLimit int

	Postgres Postgres
	Redis    Redis

	// ShortCodeSecret keys the ID permutation behind short codes. Changing it
	// after data exists makes new codes collide with old ones, so treat it as
	// permanent for a given database.
	ShortCodeSecret string

	CacheTTL         time.Duration
	NegativeCacheTTL time.Duration
}

type Postgres struct {
	Host, Port, User, Password, DB, SSLMode string
	MaxOpenConns, MaxIdleConns              int
	ConnMaxLifetime                         time.Duration
}

// DSN returns a URL-form connection string with credentials escaped.
func (p Postgres) DSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(p.User, p.Password),
		Host:     p.Host + ":" + p.Port,
		Path:     "/" + p.DB,
		RawQuery: "sslmode=" + url.QueryEscape(p.SSLMode),
	}
	return u.String()
}

type Redis struct {
	Addr, Password string
	DB             int
	DialTimeout    time.Duration
	IOTimeout      time.Duration
}

func Load() (*Config, error) {
	var errs []error
	req := func(key string) string {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
		}
		return v
	}

	port := get("PORT", "9808")
	c := &Config{
		Port:           port,
		BaseURL:        strings.TrimRight(get("BASE_URL", "http://localhost:"+port), "/"),
		AllowedOrigins: splitList(get("ALLOWED_ORIGINS", "http://localhost:5173")),
		GinMode:        get("GIN_MODE", "release"),
		TrustedProxies: splitList(get("TRUSTED_PROXIES", "")),
		Postgres: Postgres{
			Host:     req("POSTGRES_HOST"),
			Port:     get("POSTGRES_PORT", "5432"),
			User:     req("POSTGRES_USER"),
			Password: req("POSTGRES_PASSWORD"),
			DB:       req("POSTGRES_DB"),
			SSLMode:  get("POSTGRES_SSLMODE", "disable"),
		},
		Redis: Redis{
			Addr:     req("REDIS_ADDR"),
			Password: os.Getenv("REDIS_PASSWORD"),
		},
		ShortCodeSecret: req("SHORTCODE_SECRET"),
	}

	var err error
	parse := func(dst *int, key string, def int) {
		if *dst, err = intEnv(key, def); err != nil {
			errs = append(errs, err)
		}
	}
	parseDur := func(dst *time.Duration, key string, def time.Duration) {
		if *dst, err = durEnv(key, def); err != nil {
			errs = append(errs, err)
		}
	}
	parse(&c.Redis.DB, "REDIS_DB", 0)
	parse(&c.Postgres.MaxOpenConns, "POSTGRES_MAX_OPEN_CONNS", 25)
	parse(&c.Postgres.MaxIdleConns, "POSTGRES_MAX_IDLE_CONNS", 25)
	parseDur(&c.Postgres.ConnMaxLifetime, "POSTGRES_CONN_MAX_LIFETIME", 30*time.Minute)
	parseDur(&c.Redis.DialTimeout, "REDIS_DIAL_TIMEOUT", 500*time.Millisecond)
	parseDur(&c.Redis.IOTimeout, "REDIS_IO_TIMEOUT", 300*time.Millisecond)
	parseDur(&c.RequestTimeout, "REQUEST_TIMEOUT", 3*time.Second)
	parseDur(&c.SessionTTL, "SESSION_TTL", 30*24*time.Hour)
	parse(&c.AuthRateLimit, "RATE_LIMIT_AUTH", 10)
	parse(&c.CreateRateLimit, "RATE_LIMIT_CREATE", 30)
	parseDur(&c.CacheTTL, "CACHE_TTL", 6*time.Hour)
	parseDur(&c.NegativeCacheTTL, "NEGATIVE_CACHE_TTL", time.Minute)

	if u, perr := url.Parse(c.BaseURL); perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, fmt.Errorf("BASE_URL must be an absolute http(s) URL, got %q", c.BaseURL))
	}
	if slices.Contains(c.AllowedOrigins, "*") {
		errs = append(errs, errors.New(`ALLOWED_ORIGINS must list exact origins: browsers refuse "*" for requests with cookies`))
	}
	if c.SessionTTL < time.Minute {
		errs = append(errs, errors.New("SESSION_TTL must be at least 1m"))
	}
	if len(c.ShortCodeSecret) > 0 && len(c.ShortCodeSecret) < 16 {
		errs = append(errs, errors.New("SHORTCODE_SECRET must be at least 16 characters"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return c, nil
}

func get(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func intEnv(key string, def int) (int, error) {
	v := get(key, "")
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid integer %q", key, v)
	}
	return n, nil
}

func durEnv(key string, def time.Duration) (time.Duration, error) {
	v := get(key, "")
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid duration %q (use e.g. 500ms, 6h)", key, v)
	}
	return d, nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
