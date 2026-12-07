//go:build !linux && !windows

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

// availableMemoryBytes 在未提供系统探针的平台上返回 false；调用方会
// 保守回退到低内存模式，而不是猜测可用内存。
func availableMemoryBytes() (uint64, bool) {
	return 0, false
}
