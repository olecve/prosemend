//go:build !windows

package llama

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// processMemory asks ps for pid's resident set size, which it gives in KB.
func processMemory(pid int) (uint64, error) {
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, fmt.Errorf("ps: %w", err)
	}
	kb, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("ps: unexpected output %q", out)
	}
	return kb << 10, nil
}
