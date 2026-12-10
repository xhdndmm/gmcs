//go:build race

package server

// raceInstrumentation 为 true 时测试应放宽纯耗时断言：-race 会显著放慢
// 区块生成、序列化和调度，但不应掩盖“tick 内阻塞等待”这类回归。
const raceInstrumentation = true
