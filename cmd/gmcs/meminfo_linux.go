//go:build linux

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"os"
	"strconv"
	"strings"
)

// availableMemoryBytes 读取 Linux /proc/meminfo 的当前可用内存。
// 优先 MemAvailable（内核估算的可分配内存），旧内核回退到 MemFree。
func availableMemoryBytes() (uint64, bool) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	return parseMemAvailable(data)
}

// parseMemAvailable 从 /proc/meminfo 文本提取 MemAvailable/MemFree（KiB）。
func parseMemAvailable(data []byte) (uint64, bool) {
	var fallback uint64
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		var target *uint64
		switch fields[0] {
		case "MemAvailable:":
			target = new(uint64)
		case "MemFree:":
			target = &fallback
		default:
			continue
		}
		kib, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		*target = kib * 1024
		if fields[0] == "MemAvailable:" {
			return kib * 1024, true
		}
	}
	return fallback, fallback > 0
}
