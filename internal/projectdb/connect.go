// Package projectdb opens a site-configured PostgreSQL connection with verified transport.
package projectdb

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
)

func secure(host string, cfg *tls.Config) bool {
	return strings.HasPrefix(host, "/") || net.ParseIP(host).IsLoopback() || host == "localhost" || (cfg != nil && !cfg.InsecureSkipVerify)
}

func Connect(ctx context.Context, file string) (*pgx.Conn, error) {
	data, err := os.ReadFile(file)
	if err != nil || strings.TrimSpace(string(data)) == "" {
		return nil, errors.New("missing project database connection")
	}
	cfg, err := pgx.ParseConfig(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, errors.New("invalid project database configuration")
	}
	if !secure(cfg.Host, cfg.TLSConfig) {
		return nil, errors.New("project database requires verified TLS")
	}
	for _, fb := range cfg.Fallbacks {
		if !secure(fb.Host, fb.TLSConfig) {
			return nil, errors.New("insecure project database fallback")
		}
	}
	c, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("project database unavailable")
	}
	return c, nil
}
