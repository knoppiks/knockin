package config

import (
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	tests := map[string]time.Duration{
		"14d":     14 * day,
		"0d":      0,
		"106751d": 106751 * day,
		"36h":     36 * time.Hour,
		"1h30m":   90 * time.Minute,
	}
	for value, want := range tests {
		if got, err := parseDuration(value); err != nil || got != want {
			t.Errorf("parseDuration(%q) = %v, %v, want %v", value, got, err, want)
		}
	}
	for _, value := range []string{"14", "d", "-1d", "1.5d", "1d12h", "106752d", "two weeks"} {
		if got, err := parseDuration(value); err == nil {
			t.Errorf("parseDuration(%q) = %v, want an error", value, got)
		}
	}
}
