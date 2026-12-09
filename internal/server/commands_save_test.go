//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestSaveOffOnCommands(t *testing.T) {
	instance, player, _ := newBossBarCommandTest(t)
	instance.handleCommand(player, "/save-off")
	if !instance.savesOff.Load() {
		t.Fatal("/save-off 未关闭自动保存")
	}
	instance.handleCommand(player, "/save-on")
	if instance.savesOff.Load() {
		t.Fatal("/save-on 未开启自动保存")
	}
}
