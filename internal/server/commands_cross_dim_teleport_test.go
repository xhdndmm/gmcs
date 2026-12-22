//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestTeleportNonPlayerAcrossDimensions 验证 /tp 非玩家实体跨维度：
// 更新 Mob.Dim 与坐标、清空旧维度跟踪并广播移除，旧坐标不再残留。
func TestTeleportNonPlayerAcrossDimensions(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 8.5, 100, 9.5)
	if zombie == nil {
		t.Fatal("addMob returned nil")
	}
	// 先记录一个旧维度跟踪会话，确认跨维度后跟踪 ID 被清除。
	watcher := &session{server: instance, name: "Watcher", writer: buffer}
	watcher.setPlayerPosition(8.5, 100, 9.5, 0, 0)
	watcher.setDimension(world.DimensionOverworld)
	watcher.markJoined()
	instance.entityMu.Lock()
	watcherTracker := instance.ensureTrackerLocked(watcher)
	instance.entityMu.Unlock()
	instance.tickEntityTracking([]*session{watcher})

	instance.handleCommand(player, "/execute as @e[type=zombie] in minecraft:the_nether run tp @s 3 70 4")
	if out := sessionOutputText(t, buffer.Bytes()); out != "" && containsAny(out, "不支持", "不存在", "错误") {
		t.Fatalf("跨维度 tp 报错: %q", out)
	}
	instance.entityMu.Lock()
	dim, x, y, z := zombie.Dim, zombie.X, zombie.Y, zombie.Z
	stillTracked := false
	if watcherTracker != nil && watcherTracker.ids != nil {
		stillTracked = watcherTracker.ids.has(zombie.ID)
	}
	instance.entityMu.Unlock()
	if dim != world.DimensionNether || x != 3 || y != 70 || z != 4 {
		t.Fatalf("跨维度 tp 后 zombie = dim:%v (%v,%v,%v), want nether (3,70,4)", dim, x, y, z)
	}
	if stillTracked {
		t.Fatal("跨维度 tp 后旧维度仍保留 zombie 跟踪记录")
	}
	// /execute as 非玩家目标后，@s 可在实体命令中解析到该生物。
	instance.handleCommand(player, "/execute in minecraft:the_nether as @e[type=zombie] run effect give @s[type=zombie] minecraft:glowing 10 0 false")
	instance.entityMu.Lock()
	glowing := zombie.Effects[registry.MobEffectGlowing].active
	instance.entityMu.Unlock()
	if !glowing {
		t.Fatal("execute as 非玩家实体后 @s[type=zombie] 未作用于该生物")
	}
	// 不匹配的 @s[...] 选项应拒绝，不修改实体。
	buffer.Reset()
	instance.handleCommand(player, "/execute in minecraft:the_nether as @e[type=zombie] run effect give @s[type=creeper] minecraft:speed 10 0 false")
	instance.entityMu.Lock()
	speedActive := zombie.Effects[registry.MobEffectSpeed].active
	instance.entityMu.Unlock()
	if speedActive {
		t.Fatal("@s[type=creeper] 不应匹配 zombie")
	}
	if out := sessionOutputText(t, buffer.Bytes()); !containsAny(out, "没有匹配") {
		t.Fatalf("不匹配 @s[...] 未返回错误：%q", out)
	}
}

// TestTeleportCrossDimensionRestrictions 验证固定维度实体与载有玩家的载具
// 拒绝跨维度传输。
func TestTeleportCrossDimensionRestrictions(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	dragon := &dragonEntity{ID: 77, Dim: world.DimensionEnd, X: 0, Y: 70, Z: 0}
	instance.entityMu.Lock()
	instance.dragon = dragon
	instance.entityMu.Unlock()
	cmd := commandEntity{
		kind: commandEntityDragon, id: 77, dim: world.DimensionEnd,
		x: 0, y: 70, z: 0, dragon: dragon,
	}
	if err := instance.teleportCommandEntity(cmd, world.DimensionOverworld, 1, 70, 1, 0, 0); err == nil {
		t.Fatal("末影龙不应允许跨维度传送")
	}
	vehicle := &vehicle{ID: 88, Dim: world.DimensionOverworld, X: 0, Y: 70, Z: 0, Passenger: player}
	cmdV := commandEntity{
		kind: commandEntityVehicle, id: 88, dim: world.DimensionOverworld,
		x: 0, y: 70, z: 0, vehicle: vehicle,
	}
	if err := instance.teleportCommandEntity(cmdV, world.DimensionNether, 1, 70, 1, 0, 0); err == nil {
		t.Fatal("载有玩家的载具不应允许跨维度传送")
	}
	buffer.Reset()
	player.setGameMode(uint8(config.GameModeCreative))
	instance.handleCommand(player, "/tp @e[type=zombie] ~ ~ ~")
	if out := sessionOutputText(t, buffer.Bytes()); out == "" {
		t.Fatal("空实体选择器应给出错误提示")
	}
}

func containsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		for i := 0; i+len(needle) <= len(text) && len(needle) > 0; i++ {
			if text[i:i+len(needle)] == needle {
				return true
			}
		}
	}
	return false
}
