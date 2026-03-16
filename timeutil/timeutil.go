package timeutil

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ParseNextTime parses a timestamp with implied "next-ness".
// Supported formats (components from right fill in as the next sensible value):
//
//	YYYY-MM-DD-HH-MM  → exact
//	MM-DD-HH-MM       → next occurrence in current/next year
//	DD-HH-MM          → next occurrence in current/next month
//	HH-MM             → next occurrence today or tomorrow
//
// All times are interpreted in UTC.
func ParseNextTime(s string, now time.Time) (time.Time, error) {
	now = now.UTC()
	parts := strings.Split(s, "-")

	switch len(parts) {
	case 5:
		// YYYY-MM-DD-HH-MM
		return parseExact(parts)
	case 4:
		// MM-DD-HH-MM
		return parseMonthDayHourMin(parts, now)
	case 3:
		// DD-HH-MM
		return parseDayHourMin(parts, now)
	case 2:
		// HH-MM
		return parseHourMin(parts, now)
	case 1:
		// MM
		return parseMin(parts, now)
	default:
		return time.Time{}, fmt.Errorf("invalid time format %q — use YYYY-MM-DD-HH-MM, MM-DD-HH-MM, DD-HH-MM, HH-MM, or MM", s)
	}
}

func parseExact(parts []string) (time.Time, error) {
	y, err := strconv.Atoi(parts[0])
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid year: %s", parts[0])
	}
	mo, err := strconv.Atoi(parts[1])
	if err != nil || mo < 1 || mo > 12 {
		return time.Time{}, fmt.Errorf("invalid month: %s", parts[1])
	}
	d, err := strconv.Atoi(parts[2])
	if err != nil || d < 1 || d > 31 {
		return time.Time{}, fmt.Errorf("invalid day: %s", parts[2])
	}
	h, err := strconv.Atoi(parts[3])
	if err != nil || h < 0 || h > 23 {
		return time.Time{}, fmt.Errorf("invalid hour: %s", parts[3])
	}
	m, err := strconv.Atoi(parts[4])
	if err != nil || m < 0 || m > 59 {
		return time.Time{}, fmt.Errorf("invalid minute: %s", parts[4])
	}
	return time.Date(y, time.Month(mo), d, h, m, 0, 0, time.UTC), nil
}

func parseMonthDayHourMin(parts []string, now time.Time) (time.Time, error) {
	mo, err := strconv.Atoi(parts[0])
	if err != nil || mo < 1 || mo > 12 {
		return time.Time{}, fmt.Errorf("invalid month: %s", parts[0])
	}
	d, err := strconv.Atoi(parts[1])
	if err != nil || d < 1 || d > 31 {
		return time.Time{}, fmt.Errorf("invalid day: %s", parts[1])
	}
	h, err := strconv.Atoi(parts[2])
	if err != nil || h < 0 || h > 23 {
		return time.Time{}, fmt.Errorf("invalid hour: %s", parts[2])
	}
	m, err := strconv.Atoi(parts[3])
	if err != nil || m < 0 || m > 59 {
		return time.Time{}, fmt.Errorf("invalid minute: %s", parts[3])
	}

	t := time.Date(now.Year(), time.Month(mo), d, h, m, 0, 0, time.UTC)
	if !t.After(now) {
		t = time.Date(now.Year()+1, time.Month(mo), d, h, m, 0, 0, time.UTC)
	}
	return t, nil
}

func parseDayHourMin(parts []string, now time.Time) (time.Time, error) {
	d, err := strconv.Atoi(parts[0])
	if err != nil || d < 1 || d > 31 {
		return time.Time{}, fmt.Errorf("invalid day: %s", parts[0])
	}
	h, err := strconv.Atoi(parts[1])
	if err != nil || h < 0 || h > 23 {
		return time.Time{}, fmt.Errorf("invalid hour: %s", parts[1])
	}
	m, err := strconv.Atoi(parts[2])
	if err != nil || m < 0 || m > 59 {
		return time.Time{}, fmt.Errorf("invalid minute: %s", parts[2])
	}

	t := time.Date(now.Year(), now.Month(), d, h, m, 0, 0, time.UTC)
	if !t.After(now) {
		t = t.AddDate(0, 1, 0)
	}
	return t, nil
}

func parseMin(parts []string, now time.Time) (time.Time, error) {
	m, err := strconv.Atoi(parts[0])
	if err != nil || m < 0 || m > 59 {
		return time.Time{}, fmt.Errorf("invalid minute: %s", parts[0])
	}

	t := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), m, 0, 0, time.UTC)
	if !t.After(now) {
		t = t.Add(1 * time.Hour)
	}
	return t, nil
}

func parseHourMin(parts []string, now time.Time) (time.Time, error) {
	h, err := strconv.Atoi(parts[0])
	if err != nil || h < 0 || h > 23 {
		return time.Time{}, fmt.Errorf("invalid hour: %s", parts[0])
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 0 || m > 59 {
		return time.Time{}, fmt.Errorf("invalid minute: %s", parts[1])
	}

	t := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, time.UTC)
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t, nil
}

// durationPattern matches strings like "5m", "30s", "2h", "1h30m", "5 minutes", "2 hours", etc.
var durationPattern = regexp.MustCompile(`(?i)(\d+)\s*(s(?:ec(?:ond)?s?)?|m(?:in(?:ute)?s?)?|h(?:(?:ou)?rs?)?)`)

// ParseDuration parses a human-friendly duration string and returns the number of seconds.
// Supported formats:
//
//	"30s", "30 seconds", "30sec"
//	"5m", "5 minutes", "5min"
//	"2h", "2 hours", "2hr"
//	"1h30m", "1 hour 30 minutes"
//	Plain integer is treated as seconds.
func ParseDuration(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}

	// Plain integer → seconds
	if n, err := strconv.Atoi(s); err == nil {
		return n, nil
	}

	matches := durationPattern.FindAllStringSubmatch(s, -1)
	if len(matches) == 0 {
		return 0, fmt.Errorf("invalid duration %q — use e.g. \"5m\", \"2h\", \"30s\", \"1h30m\"", s)
	}

	total := 0
	for _, m := range matches {
		n, _ := strconv.Atoi(m[1])
		unit := strings.ToLower(m[2])
		switch {
		case strings.HasPrefix(unit, "h"):
			total += n * 3600
		case strings.HasPrefix(unit, "m"):
			total += n * 60
		case strings.HasPrefix(unit, "s"):
			total += n
		default:
			total += n
		}
	}

	if total <= 0 {
		return 0, fmt.Errorf("duration must be positive")
	}
	return total, nil
}

// ParseTimeOrDuration tries ParseNextTime first, then ParseDuration.
// If the input is a duration, returns now + duration.
func ParseTimeOrDuration(s string, now time.Time) (time.Time, error) {
	// Try as a timestamp first
	if t, err := ParseNextTime(s, now); err == nil {
		return t, nil
	}

	// Try as a duration
	secs, err := ParseDuration(s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time or duration %q — use YYYY-MM-DD-HH-MM, HH-MM, or a duration like \"5m\", \"2h\"", s)
	}
	return now.UTC().Add(time.Duration(secs) * time.Second), nil
}
