package timeutil

import (
	"testing"
	"time"
)

func TestParseNextTime_FullTimestamp(t *testing.T) {
	now := time.Date(2026, 3, 16, 10, 0, 0, 0, time.UTC)
	got, err := ParseNextTime("2026-04-01-14-30", now)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 4, 1, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseNextTime_HourMinFuture(t *testing.T) {
	now := time.Date(2026, 3, 16, 10, 0, 0, 0, time.UTC)
	got, err := ParseNextTime("14-30", now)
	if err != nil {
		t.Fatal(err)
	}
	// 14:30 today is in the future
	want := time.Date(2026, 3, 16, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseNextTime_HourMinPastRollsToTomorrow(t *testing.T) {
	now := time.Date(2026, 3, 16, 15, 0, 0, 0, time.UTC)
	got, err := ParseNextTime("14-30", now)
	if err != nil {
		t.Fatal(err)
	}
	// 14:30 already passed, should be tomorrow
	want := time.Date(2026, 3, 17, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseNextTime_DayHourMin(t *testing.T) {
	now := time.Date(2026, 3, 16, 10, 0, 0, 0, time.UTC)
	got, err := ParseNextTime("20-14-30", now)
	if err != nil {
		t.Fatal(err)
	}
	// 20th of this month, future
	want := time.Date(2026, 3, 20, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseNextTime_DayHourMinPastRollsToNextMonth(t *testing.T) {
	now := time.Date(2026, 3, 25, 10, 0, 0, 0, time.UTC)
	got, err := ParseNextTime("20-14-30", now)
	if err != nil {
		t.Fatal(err)
	}
	// 20th already passed, should be next month
	want := time.Date(2026, 4, 20, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseNextTime_MonthDayHourMin(t *testing.T) {
	now := time.Date(2026, 3, 16, 10, 0, 0, 0, time.UTC)
	got, err := ParseNextTime("06-15-14-30", now)
	if err != nil {
		t.Fatal(err)
	}
	// June 15 is in the future this year
	want := time.Date(2026, 6, 15, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseNextTime_MonthDayPastRollsToNextYear(t *testing.T) {
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	got, err := ParseNextTime("06-15-14-30", now)
	if err != nil {
		t.Fatal(err)
	}
	// June 15 already passed, should be next year
	want := time.Date(2027, 6, 15, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseNextTime_MinFuture(t *testing.T) {
	now := time.Date(2026, 3, 16, 10, 0, 0, 0, time.UTC)
	got, err := ParseNextTime("45", now)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 3, 16, 10, 45, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseNextTime_MinPastRollsToNextHour(t *testing.T) {
	now := time.Date(2026, 3, 16, 10, 30, 0, 0, time.UTC)
	got, err := ParseNextTime("15", now)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 3, 16, 11, 15, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseNextTime_Invalid(t *testing.T) {
	now := time.Now()
	_, err := ParseNextTime("abc", now)
	if err == nil {
		t.Fatal("expected error for invalid input")
	}
}

func TestParseDuration_Seconds(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"30", 30},
		{"30s", 30},
		{"30sec", 30},
		{"30 seconds", 30},
	}
	for _, tt := range tests {
		got, err := ParseDuration(tt.input)
		if err != nil {
			t.Errorf("ParseDuration(%q): %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseDuration(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestParseDuration_Minutes(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"5m", 300},
		{"5min", 300},
		{"5 minutes", 300},
	}
	for _, tt := range tests {
		got, err := ParseDuration(tt.input)
		if err != nil {
			t.Errorf("ParseDuration(%q): %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseDuration(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestParseDuration_Hours(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"2h", 7200},
		{"2hr", 7200},
		{"2 hours", 7200},
	}
	for _, tt := range tests {
		got, err := ParseDuration(tt.input)
		if err != nil {
			t.Errorf("ParseDuration(%q): %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseDuration(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestParseDuration_Combined(t *testing.T) {
	got, err := ParseDuration("1h30m")
	if err != nil {
		t.Fatal(err)
	}
	if got != 5400 {
		t.Errorf("got %d, want 5400", got)
	}
}

func TestParseDuration_Invalid(t *testing.T) {
	_, err := ParseDuration("abc")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseTimeOrDuration_Timestamp(t *testing.T) {
	now := time.Date(2026, 3, 16, 10, 0, 0, 0, time.UTC)
	got, err := ParseTimeOrDuration("14-30", now)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 3, 16, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseTimeOrDuration_Duration(t *testing.T) {
	now := time.Date(2026, 3, 16, 10, 0, 0, 0, time.UTC)
	got, err := ParseTimeOrDuration("5m", now)
	if err != nil {
		t.Fatal(err)
	}
	want := now.Add(5 * time.Minute)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
