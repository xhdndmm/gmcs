//go:build !race

package server

// raceInstrumentation 在普通构建下为 false；-race 构建见
// race_instrumented_test.go。
const raceInstrumentation = false
