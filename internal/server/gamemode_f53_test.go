//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// parseEntityEventPacket 解码 Entity Event 包（payload 已包含包 ID）。
func parseEntityEventPacket(t *testing.T, payload []byte) (entityID int32, status uint8) {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatalf("解析 Entity Event 包 ID：%v（% x）", err, payload)
	}
	entityID, offset, err = protocol.DecodeInt32(payload, offset)
	if err != nil || offset+1 != len(payload) {
		t.Fatalf("Entity Event 负载不合法：% x（err=%v）", payload, err)
	}
	return entityID, payload[offset]
}

// loginPlayGameMode 从 Login 包负载中读取 Spawn 的游戏模式：按协议顺序跳过
// 实体 ID、维度名列表等固定前缀字段后返回 game mode 字节。
func loginPlayGameMode(t *testing.T, payload []byte) uint8 {
	t.Helper()
	offset := 0
	readVarInt := func() int32 {
		if offset >= len(payload) {
			t.Fatalf("Login 包在 offset %d 处截断（len=%d）", offset, len(payload))
		}
		value, next, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatalf("解析 Login 包 offset %d 处的 VarInt：%v", offset, err)
		}
		offset += next
		return value
	}
	skipString := func() {
		length := int(readVarInt())
		if length < 0 || offset+length > len(payload) {
			t.Fatalf("Login 包字符串越界：length=%d offset=%d len=%d", length, offset, len(payload))
		}
		offset += length
	}
	readVarInt() // 包 ID
	offset += 4  // Entity ID（int32）
	offset++     // Hardcore
	for count := readVarInt(); count > 0; count-- {
		skipString() // 维度名列表
	}
	readVarInt() // Max Players
	readVarInt() // View Distance
	readVarInt() // Simulation Distance
	offset += 3  // Reduced Debug Info / Enable Respawn Screen / Limited Crafting
	readVarInt() // Spawn.DimensionTypeID
	skipString() // Spawn.DimensionName
	offset += 8  // Spawn.HashedSeed
	if offset >= len(payload) {
		t.Fatalf("Login 包缺少 Spawn 游戏模式字段：offset=%d len=%d", offset, len(payload))
	}
	return payload[offset]
}

// TestJoinSendsPermissionLevelEntityEvent 验证登录进入世界时下发权限等级
// Entity Event（原版状态 24..28 对应权限等级 0..4）：普通玩家为 24，
// 名单中的等级按等级偏移，客户端据此允许 F3+F4 切换游戏模式。
func TestJoinSendsPermissionLevelEntityEvent(t *testing.T) {
	cases := []struct {
		name      string
		ops       []string
		wantEvent uint8
	}{
		{name: "普通玩家状态 24", ops: nil, wantEvent: 24},
		{name: "2 级管理员状态 26", ops: []string{"Leveled:2"}, wantEvent: 26},
		{name: "4 级管理员状态 28", ops: []string{"Leveled"}, wantEvent: 28},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			cfg.Ops = tc.ops
			type permissionEvent struct {
				entityID int32
				status   uint8
			}
			var events []permissionEvent
			instance, _ := joinServerObserved(t, cfg, "Leveled", func(id int32, payload []byte) {
				if id != protocol.PlayPacketIDEntityEvent {
					return
				}
				entityID, status := parseEntityEventPacket(t, payload)
				events = append(events, permissionEvent{entityID: entityID, status: status})
			})
			player := findSession(t, instance, "Leveled")
			if len(events) != 1 {
				t.Fatalf("进入世界收到 %d 个 Entity Event，want 1：%+v", len(events), events)
			}
			if events[0].entityID != player.entityID || events[0].status != tc.wantEvent {
				t.Fatalf("权限等级事件 = %+v，want entityID=%d status=%d",
					events[0], player.entityID, tc.wantEvent)
			}
		})
	}
}

// TestOpCommandSendsPermissionLevelEntityEvent 验证 /op、/deop 变更在线玩家
// 权限时，按名字匹配到该玩家并下发新的权限等级事件（2 级 → 26，撤销 → 24）。
func TestOpCommandSendsPermissionLevelEntityEvent(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2 // 与 joinServer 内部一致（第二个玩家的 joinAt 依赖同一值）
	cfg.Ops = []string{"Admin"}
	instance, adminConn := joinServer(t, cfg, "Admin")
	guestConn := joinAt(t, cfg, adminConn.RemoteAddr().String(), "Guest")
	guest := findSession(t, instance, "Guest")

	sendChatCommand(t, adminConn, "/op Guest 2")
	entityID, status := parseEntityEventPacket(t, expectPlayPacket(t, guestConn, protocol.PlayPacketIDEntityEvent))
	if entityID != guest.entityID || status != 26 {
		t.Fatalf("/op 后权限等级事件 = (entityID=%d, status=%d)，want (%d, 26)",
			entityID, status, guest.entityID)
	}

	sendChatCommand(t, adminConn, "/deop Guest")
	entityID, status = parseEntityEventPacket(t, expectPlayPacket(t, guestConn, protocol.PlayPacketIDEntityEvent))
	if entityID != guest.entityID || status != 24 {
		t.Fatalf("/deop 后权限等级事件 = (entityID=%d, status=%d)，want (%d, 24)",
			entityID, status, guest.entityID)
	}
}

// TestForceGameModeOnLogin 验证 force_gamemode：开启时用配置的 game_mode
// 覆盖存档模式（Login 包的 Spawn 与登录后的运行状态都是最终模式），
// 关闭时沿用存档中的模式。
func TestForceGameModeOnLogin(t *testing.T) {
	cases := []struct {
		name  string
		force bool
		want  config.GameMode
	}{
		{name: "开启时覆盖为配置模式", force: true, want: config.GameModeAdventure},
		{name: "关闭时沿用存档模式", force: false, want: config.GameModeCreative},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			cfg.ViewDistance = 2 // 重连的 joinAt 复用同一 cfg
			cfg.GameMode = "adventure"
			cfg.ForceGameMode = tc.force
			instance, conn := joinServer(t, cfg, "Forced")
			addr := conn.RemoteAddr().String()
			sess := findSession(t, instance, "Forced")
			// 存档里写入与配置不同的创造模式。
			sess.setGameMode(uint8(config.GameModeCreative))
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			waitPlayerOffline(t, instance, sess.uuid)
			if record := readSavedPlayer(t, cfg.WorldDir, sess.uuid); record.GameMode != "creative" {
				t.Fatalf("存档游戏模式 = %q，want creative", record.GameMode)
			}

			var loginPayload []byte
			conn2 := joinAt(t, cfg, addr, "Forced", func(id int32, payload []byte) {
				if id == protocol.PlayPacketIDLogin {
					loginPayload = payload
				}
			})
			defer conn2.Close()
			restored := findSession(t, instance, "Forced")
			if got := restored.gameModeID(); got != uint8(tc.want) {
				t.Fatalf("登录后游戏模式 = %d，want %d", got, tc.want)
			}
			if loginPayload == nil {
				t.Fatal("重连时未收到 Login 包")
			}
			if got := loginPlayGameMode(t, loginPayload); got != uint8(tc.want) {
				t.Fatalf("Login 包 Spawn 游戏模式 = %d，want %d", got, tc.want)
			}
		})
	}
}
