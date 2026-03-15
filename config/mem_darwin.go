package config

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func detectMemoryMB() (int64, error) {
	out, err := exec.Command("sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return 0, fmt.Errorf("sysctl: %w", err)
	}
	bytes, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, err
	}
	return bytes / (1024 * 1024), nil
}
