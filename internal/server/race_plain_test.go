//go:build !race

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// raceInstrumentation 在普通构建下为 false；-race 构建见
// race_instrumented_test.go。
const raceInstrumentation = false
