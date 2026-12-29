// Package config reads the settings of knockin from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/knoppiks/knockin/internal/ranges"
)

const defaultListen = ":3000"

// Config holds the settings of knockin.
type Config struct {
	Listen         string
	TrustedProxies ranges.Ranges
	Static         ranges.Ranges
	LogLevel       slog.Level
}

// Load reads the settings through getenv. The error names each invalid setting.
func Load(getenv func(string) string) (Config, error) {
	trustedProxies, trustedErr := loadTrustedProxies(getenv)
	static, staticErr := ranges.Parse(getenv("KNOCKIN_STATIC"))
	if staticErr != nil {
		staticErr = fmt.Errorf("KNOCKIN_STATIC: %w", staticErr)
	}
	logLevel, levelErr := loadLogLevel(getenv)
	if err := errors.Join(trustedErr, staticErr, levelErr); err != nil {
		return Config{}, err
	}
	listen := getenv("KNOCKIN_LISTEN")
	if listen == "" {
		listen = defaultListen
	}
	return Config{Listen: listen, TrustedProxies: trustedProxies, Static: static, LogLevel: logLevel}, nil
}

func loadLogLevel(getenv func(string) string) (slog.Level, error) {
	level := slog.LevelInfo
	value := getenv("KNOCKIN_LOG_LEVEL")
	if value == "" {
		return level, nil
	}
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return level, fmt.Errorf("KNOCKIN_LOG_LEVEL: %w", err)
	}
	return level, nil
}

func loadTrustedProxies(getenv func(string) string) (ranges.Ranges, error) {
	trustedProxies, err := ranges.ParseWithAddresses(getenv("KNOCKIN_TRUSTED_PROXIES"))
	if err != nil {
		return nil, fmt.Errorf("KNOCKIN_TRUSTED_PROXIES: %w", err)
	}
	if len(trustedProxies) == 0 {
		return nil, errors.New("KNOCKIN_TRUSTED_PROXIES is required: set it to the address of your reverse proxy")
	}
	return trustedProxies, nil
}
