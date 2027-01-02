//go:build linux

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"math"
	"os"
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

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\v' || b == '\f'
}

// parseMemAvailable 从 /proc/meminfo 文本提取 MemAvailable/MemFree（KiB）。
// 直接在字节切片上扫描，避免字符串转换、切片分割与堆分配。
func parseMemAvailable(data []byte) (uint64, bool) {
	const (
		keyAvailable = "MemAvailable:"
		keyFree      = "MemFree:"
	)
	var fallback uint64
	for i := 0; i < len(data); {
		end := i
		for end < len(data) && data[end] != '\n' {
			end++
		}
		line := data[i:end]
		i = end + 1

		// 跳过行首空白，与 strings.Fields 行为一致。
		pos := 0
		for pos < len(line) && isASCIIWhitespace(line[pos]) {
			pos++
		}
		line = line[pos:]
		if len(line) == 0 {
			continue
		}

		var isAvailable bool
		var keyLen int
		switch {
		case len(line) >= len(keyAvailable) && string(line[:len(keyAvailable)]) == keyAvailable:
			isAvailable = true
			keyLen = len(keyAvailable)
		case len(line) >= len(keyFree) && string(line[:len(keyFree)]) == keyFree:
			keyLen = len(keyFree)
		default:
			continue
		}

		val := line[keyLen:]
		// 跳过键名后的空白。
		vpos := 0
		for vpos < len(val) && isASCIIWhitespace(val[vpos]) {
			vpos++
		}
		if vpos == 0 || vpos >= len(val) {
			continue
		}

		// 解析十进制无符号整数，遇空白或行尾结束；若出现非数字则跳过该行。
		var kib uint64
		digits := 0
		overflow := false
		invalid := false
		for vpos < len(val) && !isASCIIWhitespace(val[vpos]) {
			d := val[vpos] - '0'
			if d > 9 {
				invalid = true
				break
			}
			if kib > (math.MaxUint64-uint64(d))/10 {
				overflow = true
				break
			}
			kib = kib*10 + uint64(d)
			digits++
			vpos++
		}
		if invalid || overflow || digits == 0 || kib > math.MaxUint64/1024 {
			continue
		}

		bytes := kib * 1024
		if isAvailable {
			return bytes, true
		}
		fallback = bytes
	}
	return fallback, fallback > 0
}
