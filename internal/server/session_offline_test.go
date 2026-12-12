//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"
)

// newOfflineTestSession 构造一名不经过网络登录的测试会话：已完成进入世界、
// 生命/饥饿/饱食度为满值，并注册到服务器的在线玩家表（附近玩家广播与玩家
// 之间的伤害结算需要）。writer 为 nil 时写入 io.Discard。
func newOfflineTestSession(t *testing.T, instance *Server, name string, uuidByte byte, writer io.Writer) *session {
	t.Helper()
	if writer == nil {
		writer = io.Discard
	}
	player := &session{
		server:   instance,
		name:     name,
		uuid:     [16]byte{uuidByte},
		entityID: instance.entityIDs.Add(1),
		writer:   writer,
	}
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	player.stateMu.Lock()
	player.health = maxPlayerHealth
	player.food = maxPlayerFood
	player.saturation = playerSaturation
	player.stateMu.Unlock()
	player.markJoined()
	if instance.players != nil {
		instance.players[player.uuid] = player
	}
	return player
}
