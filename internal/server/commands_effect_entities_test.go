//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestEffectCommandAppliesToMobs 验证 /effect give|clear 支持 @e 生物目标：
// 施加持续效果并写入 mob.Effects，隐藏粒子标志生效，可单个/全部清除。
func TestEffectCommandAppliesToMobs(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 8.5, 100, 9.5)
	if zombie == nil {
		t.Fatal("addMob returned nil")
	}
	instance.handleCommand(player, "/effect give @e[type=zombie,limit=1] minecraft:speed 30 2 true")
	oid := registry.MobEffectSpeed
	instance.entityMu.Lock()
	effect := zombie.Effects[oid]
	instance.entityMu.Unlock()
	if !effect.active || effect.duration != 600 || effect.amplifier != 2 {
		t.Fatalf("zombie speed effect = %+v, want active duration=600 amplifier=2", effect)
	}
	if effect.visible {
		t.Fatal("隐藏粒子=true 时 mob 效果 visible 应为 false")
	}
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已给予") {
		t.Fatalf("effect give output = %q", out)
	}

	buffer.Reset()
	instance.handleCommand(player, "/effect clear @e[type=zombie,limit=1] minecraft:speed")
	instance.entityMu.Lock()
	active := zombie.Effects[oid].active
	instance.entityMu.Unlock()
	if active {
		t.Fatal("clear <effect> 未移除生物速度效果")
	}

	// 全部清除：同时移除多个效果。
	instance.handleCommand(player, "/effect give @e[type=zombie,limit=1] minecraft:glowing 10 0 false")
	instance.handleCommand(player, "/effect give @e[type=zombie,limit=1] minecraft:invisibility 10 0 false")
	instance.handleCommand(player, "/effect clear @e[type=zombie,limit=1]")
	instance.entityMu.Lock()
	glowActive := zombie.Effects[registry.MobEffectGlowing].active
	invisActive := zombie.Effects[registry.MobEffectInvisibility].active
	glowing := zombie.Glowing
	instance.entityMu.Unlock()
	if glowActive || invisActive || glowing {
		t.Fatalf("clear all 后仍残留效果: glowing=%v invis=%v field=%v", glowActive, invisActive, glowing)
	}
}

// TestSelectorGameModeAndLevelOptions 验证目标选择器的 gamemode 与 level
// 过滤选项（含 ! 取反与 @e 玩家过滤）。
func TestSelectorGameModeAndLevelOptions(t *testing.T) {
	instance, source, near, far := selectorTestServer(t)
	near.setGameMode(uint8(config.GameModeCreative))
	far.setGameMode(uint8(config.GameModeAdventure))
	near.giveExperienceLevels(30)
	far.giveExperienceLevels(5)

	targets, err := instance.resolveCommandTargets(source, "@a[gamemode=creative]")
	if err != nil || len(targets) != 1 || targets[0] != near {
		t.Fatalf("@a[gamemode=creative] = %v, %v; want Bob", targets, err)
	}
	targets, err = instance.resolveCommandTargets(source, "@a[gamemode=!creative]")
	if err != nil || len(targets) != 2 {
		t.Fatalf("@a[gamemode=!creative] = %v, %v; want Alice+Carol", targets, err)
	}
	targets, err = instance.resolveCommandTargets(source, "@a[level=10..]")
	if err != nil || len(targets) != 1 || targets[0] != near {
		t.Fatalf("@a[level=10..] = %v, %v; want Bob(level 30)", targets, err)
	}
	targets, err = instance.resolveCommandTargets(source, "@a[level=..10]")
	if err != nil || len(targets) != 2 {
		t.Fatalf("@a[level=..10] = %v, %v; want Alice+Carol", targets, err)
	}
	// @e 同样支持 gamemode/level（只在玩家实体上匹配）。
	entityServer, entityPlayer, _ := newExecuteTestServer(t)
	entityPlayer.uuid = [16]byte{9}
	entityPlayer.entityID = 9
	entityPlayer.setGameMode(uint8(config.GameModeAdventure))
	entityPlayer.giveExperienceLevels(5)
	entityPlayer.markJoined()
	entityServer.players[entityPlayer.uuid] = entityPlayer
	entities, err := entityServer.resolveCommandEntities(entityPlayer, "@e[type=player,gamemode=adventure,level=..10]")
	if err != nil {
		t.Fatalf("@e gamemode/level: %v", err)
	}
	if len(entities) != 1 || entities[0].kind != commandEntityPlayer || entities[0].name != entityPlayer.name {
		t.Fatalf("@e[gamemode=adventure,level=..10] = %+v, want Builder", entities)
	}
}
