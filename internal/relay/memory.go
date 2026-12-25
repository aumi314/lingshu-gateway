package relay

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
)

type memoryLimits struct {
	history, entry, bodies int
}

func limitsForMemory(n int64) memoryLimits {
	switch {
	case n <= 256<<20:
		return memoryLimits{24 << 20, 8 << 20, 32 << 20}
	case n <= 640<<20:
		return memoryLimits{96 << 20, 24 << 20, 128 << 20}
	default:
		return memoryLimits{128 << 20, 32 << 20, 192 << 20}
	}
}

var instanceLimits = limitsForMemory(instanceMemory())

func instanceMemory() int64 {
	// 负值只查询运行时的 GOMEMLIMIT。systemd 的限制通常在服务自己的子目录。
	limit := debug.SetMemoryLimit(-1)
	groups, _ := os.ReadFile("/proc/self/cgroup")
	return cgroupMemory("/sys/fs/cgroup", string(groups), limit)
}

func cgroupMemory(root, groups string, limit int64) int64 {
	read := func(dir string, names ...string) {
		for _, name := range names {
			raw, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			if n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64); err == nil && n > 0 {
				limit = min(limit, n)
			}
		}
	}
	read(root, "memory.max", "memory.high")
	read(filepath.Join(root, "memory"), "memory.limit_in_bytes")
	for line := range strings.Lines(groups) {
		fields := strings.SplitN(strings.TrimSpace(line), ":", 3)
		if len(fields) != 3 {
			continue
		}
		for dir := filepath.Clean("/" + fields[2]); dir != "/"; dir = filepath.Dir(dir) {
			switch {
			case fields[1] == "":
				read(filepath.Join(root, dir), "memory.max", "memory.high")
			case strings.Contains(","+fields[1]+",", ",memory,"):
				read(filepath.Join(root, "memory", dir), "memory.limit_in_bytes")
			}
		}
	}
	// v1 无限制时常返回接近 MaxInt64 的页对齐值。
	if limit >= 1<<60 {
		return 256 << 20
	}
	return limit
}
