//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "time"

// testShutdownWait 是测试等待 Serve 退出的时间。-race 下区块保存/worker
// 退出明显变慢，2 秒会把正常关闭误判为挂起；普通构建保持原来的严格值。
func testShutdownWait() time.Duration {
	if raceInstrumentation {
		return 30 * time.Second
	}
	return 2 * time.Second
}
