//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestStopCommandSignalsServe(t *testing.T) {
	instance, player, _ := newBossBarCommandTest(t)
	instance.handleCommand(player, "/stop")
	select {
	case <-instance.stopCh:
	default:
		t.Fatal("/stop 未关闭 stopCh")
	}
}
