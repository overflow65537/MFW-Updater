package updater

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func parentAlive(pid int, created float64) (bool, error) {
	if pid <= 0 {
		return false, nil
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Field 2 is parenthesized and may contain spaces and ')' characters.
	fields := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+1:]))
	if len(fields) < 20 {
		return false, errors.New("无法解析进程状态")
	}
	if fields[0] == "Z" {
		return false, nil
	}
	if created == 0 {
		return true, nil
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return false, err
	}
	system, err := os.ReadFile("/proc/stat")
	if err != nil {
		return false, err
	}
	for line := range strings.SplitSeq(string(system), "\n") {
		if value, ok := strings.CutPrefix(line, "btime "); ok {
			boot, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			// Linux exposes USER_HZ=100 for amd64 and arm64.
			return sameProcess(created, boot+float64(ticks)/100), err
		}
	}
	return false, errors.New("无法获取系统启动时间")
}
