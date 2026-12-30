package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	day         = 24 * time.Hour
	longestDays = math.MaxInt64 / int64(day)
)

// parseDuration reads a number of days, such as 14d, or a Go duration, such as 36h.
func parseDuration(value string) (time.Duration, error) {
	if number, ok := strings.CutSuffix(value, "d"); ok {
		days, err := strconv.ParseInt(number, 10, 64)
		if err != nil || days < 0 || days > longestDays {
			return 0, fmt.Errorf("invalid number of days %q", value)
		}
		return time.Duration(days) * day, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q: write for example 14d or 36h", value)
	}
	return duration, nil
}
