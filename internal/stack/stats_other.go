//go:build !windows

package stack

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func processStats(pid int) (float64, uint64) {
	b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	v := strings.Fields(string(b))
	if len(v) < 24 {
		return 0, 0
	}
	u, _ := strconv.ParseFloat(v[13], 64)
	s, _ := strconv.ParseFloat(v[14], 64)
	r, _ := strconv.ParseUint(v[23], 10, 64)
	return (u + s) / 100, r * uint64(os.Getpagesize())
}
func portOwner(port int) string                 { return "" }
func Startup(home, mode string) (string, error) { return "", fmt.Errorf("Chỉ có trên Windows") }
