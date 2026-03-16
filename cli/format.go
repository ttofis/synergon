package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"
)

// printTable prints rows as an aligned table with a header.
func printTable(header []string, rows [][]string) {
	if len(rows) == 0 {
		fmt.Println("No results.")
		return
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(header, "\t"))
	for _, row := range rows {
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	w.Flush()
}

// printKV prints key-value pairs, aligned.
func printKV(pairs ...string) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for i := 0; i+1 < len(pairs); i += 2 {
		fmt.Fprintf(w, "%s:\t%s\n", pairs[i], pairs[i+1])
	}
	w.Flush()
}

// printOK prints a simple confirmation message.
func printOK(msg string) {
	fmt.Println(msg)
}

// fmtTime formats an RFC3339 timestamp for display, or returns "-" if empty.
func fmtTime(s string) string {
	if s == "" {
		return "-"
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Format("2006-01-02 15:04:05")
}

// fmtUnix formats a Unix timestamp (as float64 from JSON) for display.
func fmtUnix(v float64) string {
	if v == 0 {
		return "-"
	}
	return time.Unix(int64(v), 0).Format("2006-01-02 15:04:05")
}

// truncate shortens a string to max length, adding "..." if truncated.
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

// mustUnmarshal unmarshals JSON into the target, returning an error message on failure.
func mustUnmarshal(data []byte, v any) error {
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}
	return nil
}
