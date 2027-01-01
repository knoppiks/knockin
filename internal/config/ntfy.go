package config

import (
	"errors"
	"net/url"
	"strings"

	"github.com/knoppiks/knockin/internal/ntfy"
)

// loadNtfy returns nil if notifications are off.
func loadNtfy(getenv func(string) string) (*ntfy.Config, error) {
	topic, token := getenv("KNOCKIN_NTFY_URL"), getenv("KNOCKIN_NTFY_TOKEN")
	if topic == "" {
		if token != "" {
			return nil, errors.New("KNOCKIN_NTFY_TOKEN needs KNOCKIN_NTFY_URL")
		}
		return nil, nil
	}
	parsed, err := url.Parse(topic)
	// The message does not contain the value, because a topic can be like a password.
	if err != nil || parsed.Scheme != "https" && parsed.Scheme != "http" || parsed.Hostname() == "" ||
		strings.Trim(parsed.Path, "/") == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("KNOCKIN_NTFY_URL is not the URL of a topic such as https://ntfy.example.org/knockin")
	}
	return &ntfy.Config{URL: topic, Token: token}, nil
}
