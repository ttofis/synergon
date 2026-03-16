package docker

import "testing"

func TestTruncateLines(t *testing.T) {
	tests := []struct {
		name  string
		input string
		max   int
		want  string
	}{
		{"empty", "", 10, ""},
		{"under limit", "line1\nline2", 5, "line1\nline2"},
		{"at limit", "a\nb\nc", 3, "a\nb\nc"},
		{"over limit", "a\nb\nc\nd\ne", 3, "a\nb\nc"},
		{"single line", "hello", 1, "hello"},
		{"zero limit", "hello\nworld", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := truncateLines(tt.input, tt.max)
			if got != tt.want {
				t.Errorf("truncateLines(%q, %d) = %q, want %q", tt.input, tt.max, got, tt.want)
			}
		})
	}
}

func TestLimitedBuffer(t *testing.T) {
	var lb limitedBuffer
	lb.max = 10

	lb.Write([]byte("hello"))
	lb.Write([]byte(" world and more"))

	got := lb.buf.String()
	if got != "hello worl" {
		t.Errorf("expected 'hello worl', got %q", got)
	}
	if lb.buf.Len() != 10 {
		t.Errorf("expected len 10, got %d", lb.buf.Len())
	}

	// Further writes should be discarded
	n, err := lb.Write([]byte("extra"))
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if n != 5 {
		t.Errorf("expected n=5 (reported full write), got %d", n)
	}
	if lb.buf.Len() != 10 {
		t.Errorf("expected len still 10, got %d", lb.buf.Len())
	}
}

func TestParseCommand(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{"empty", "", nil},
		{"empty brackets", "[]", nil},
		{"json format", `["echo","hello world","foo"]`, []string{"echo", "hello world", "foo"}},
		{"json single", `["echo"]`, []string{"echo"}},
		{"json empty array", `[]`, nil},
		{"legacy format", "[echo hello world]", []string{"echo", "hello", "world"}},
		{"legacy single", "[echo]", []string{"echo"}},
		{"plain string", "echo", []string{"echo"}},
		{"null", "null", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseCommand(tt.input)
			if len(got) != len(tt.want) {
				t.Errorf("parseCommand(%q) = %v, want %v", tt.input, got, tt.want)
				return
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("parseCommand(%q)[%d] = %q, want %q", tt.input, i, got[i], tt.want[i])
				}
			}
		})
	}
}
