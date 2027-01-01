// Package config reads the settings of knockin from environment variables.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/knoppiks/knockin/internal/admission"
	"github.com/knoppiks/knockin/internal/ntfy"
	"github.com/knoppiks/knockin/internal/ranges"
)

const (
	defaultListen = ":3000"
	defaultDB     = "/data/knockin.db"
	defaultTTL    = 14 * day
	shortestTTL   = time.Minute
)

// Config holds the settings of knockin.
type Config struct {
	Listen         string
	TrustedProxies ranges.Ranges
	Static         ranges.Ranges
	LogLevel       slog.Level
	DB             string
	Admissions     admission.Policy
	SignIn         *SignIn      // Nil: the sign-in is off.
	Ntfy           *ntfy.Config // Nil: notifications are off.
}

// Load reads the settings through getenv. The error names each invalid setting.
func Load(getenv func(string) string) (Config, error) {
	trustedProxies, trustedErr := loadTrustedProxies(getenv)
	static, staticErr := ranges.Parse(getenv("KNOCKIN_STATIC"))
	if staticErr != nil {
		staticErr = fmt.Errorf("KNOCKIN_STATIC: %w", staticErr)
	}
	logLevel, levelErr := loadLogLevel(getenv)
	policy, policyErr := loadPolicy(getenv)
	signIn, signInErr := loadSignIn(getenv)
	notifications, ntfyErr := loadNtfy(getenv)
	if err := errors.Join(trustedErr, staticErr, levelErr, policyErr, signInErr, ntfyErr); err != nil {
		return Config{}, err
	}
	return Config{
		Listen:         cmp.Or(getenv("KNOCKIN_LISTEN"), defaultListen),
		TrustedProxies: trustedProxies,
		Static:         static,
		LogLevel:       logLevel,
		DB:             cmp.Or(getenv("KNOCKIN_DB"), defaultDB),
		Admissions:     policy,
		SignIn:         signIn,
		Ntfy:           notifications,
	}, nil
}

// Warnings describes valid settings that can give access to more clients than intended.
func (c Config) Warnings() []string {
	var warnings []string
	if c.TrustedProxies.ContainsAll() {
		warnings = append(warnings, "KNOCKIN_TRUSTED_PROXIES contains all addresses: any client can claim any address")
	}
	if c.Static.Overlaps(c.TrustedProxies) {
		warnings = append(warnings, "KNOCKIN_STATIC overlaps KNOCKIN_TRUSTED_PROXIES: "+
			"if the proxy does not see the real client address, everyone gets access")
	}
	return warnings
}

func loadPolicy(getenv func(string) string) (admission.Policy, error) {
	policy := admission.Policy{TTL: defaultTTL, Renew: true}
	var ttlErr, renewErr, maxErr error
	if value := getenv("KNOCKIN_TTL"); value != "" {
		policy.TTL, ttlErr = parseTTL("KNOCKIN_TTL", value)
	}
	if value := getenv("KNOCKIN_RENEW"); value != "" {
		if policy.Renew, renewErr = strconv.ParseBool(value); renewErr != nil {
			renewErr = fmt.Errorf("KNOCKIN_RENEW: invalid value %q: write true or false", value)
		}
	}
	if value := getenv("KNOCKIN_MAX_TTL"); value != "" {
		policy.MaxTTL, maxErr = parseTTL("KNOCKIN_MAX_TTL", value)
		if ttlErr == nil && maxErr == nil && policy.MaxTTL < policy.TTL {
			maxErr = errors.New("KNOCKIN_MAX_TTL is shorter than KNOCKIN_TTL")
		}
	}
	return policy, errors.Join(ttlErr, renewErr, maxErr)
}

func parseTTL(name, value string) (time.Duration, error) {
	ttl, err := parseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	if ttl < shortestTTL {
		return 0, fmt.Errorf("%s: %q is shorter than one minute", name, value)
	}
	return ttl, nil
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
