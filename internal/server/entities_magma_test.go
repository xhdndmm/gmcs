//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// magmaPlayerSetup 让玩家站在岩浆块顶面（把脚下方块换成岩浆块），返回
// 服务端、玩家与会话初始化完成后的世界坐标。自然恢复会掩盖生命值变化，
// 这里统一关闭。
func magmaPlayerSetup(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	processBarrier(t, conn)
	instance.rules.naturalRegeneration.Store(false)

	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	clearPlayerArea(instance, bx, by-1, bz, 1, 4)
	if !instance.testWorld().SetBlock(bx, by-1, bz, world.MagmaBlock) {
		t.Fatal("无法设置岩浆块")
	}
	player.setPlayerPosition(x, float64(by), z, 0, 0)
	clearHurtCooldown(player)
	return instance, player, bx, by, bz
}

// magmaMobSetup 铺好石质平台，把基准位置旁一格的支撑方块换成岩浆块，
// 并在其顶面放一只 NoAI 生物（位置固定，不会被 AI 移走）。
func magmaMobSetup(t *testing.T, name string, kind mobKind) (*Server, *world.World, [3]int, *mob) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	pos := [3]int{baseX + 3, floorY, baseZ}
	if !w.SetBlock(pos[0], pos[1]-1, pos[2], world.MagmaBlock) {
		t.Fatal("无法设置岩浆块")
	}
	m := instance.addMob(world.DimensionOverworld, kind, float64(pos[0])+0.5, float64(pos[1]), float64(pos[2])+0.5)
	if m == nil {
		t.Fatal("addMob 失败")
	}
	instance.entityMu.Lock()
	m.NoAI = true
	instance.entityMu.Unlock()
	return instance, w, pos, m
}

// mobHealthLocked 在 entityMu 下读取生物当前生命。
func mobHealthLocked(instance *Server, m *mob) float32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.Health
}

// setPlayerLastHurt 设定玩家最近一次受伤时间。instance.tick() 在慢机器上
// 可能超过 500ms，直接驱动 tickEnvironment 并显式设定受伤时间，才能确定性
// 地验证 0.5 秒无敌帧的开/关两种状态。
func setPlayerLastHurt(player *session, at time.Time) {
	player.stateMu.Lock()
	player.lastHurt = at
	player.stateMu.Unlock()
}

// tickMobMagmaAt 在 entityMu 下把生物放到指定脚底高度并结算一帧岩浆块踩踏，
// 返回是否结算了伤害。
func tickMobMagmaAt(instance *Server, w *world.World, m *mob, y float64) bool {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	m.Y = y
	_, hit := instance.tickMobMagma(w, m)
	return hit
}

// TestMagmaBlockPlayerDamageCadence 验证玩家踩在岩浆块顶面的伤害节奏：
// stepOn 每 tick 触发，但 0.5 秒（10 tick）受击无敌帧使实际结算每 0.5 秒
// 一次 1 点；离开岩浆块后不再受伤。
func TestMagmaBlockPlayerDamageCadence(t *testing.T) {
	instance, player, bx, by, bz := magmaPlayerSetup(t, "MagmaCadence")
	players := []*session{player}
	hurtHealth := float32(maxPlayerHealth - envMagmaDamage)

	player.tickEnvironment(instance, players)
	if health, _, _ := player.healthStatus(); health != hurtHealth {
		t.Fatalf("岩浆块伤害后生命 = %v, want %v", health, hurtHealth)
	}
	// 无敌帧内继续站在岩浆块上不再结算。
	for i := 0; i < 4; i++ {
		setPlayerLastHurt(player, time.Now())
		player.tickEnvironment(instance, players)
	}
	if health, _, _ := player.healthStatus(); health != hurtHealth {
		t.Fatalf("无敌帧内生命 = %v, want %v", health, hurtHealth)
	}
	// 无敌帧过期（0.5 秒后）再结算 1 点。
	setPlayerLastHurt(player, time.Now().Add(-playerHurtCooldown-time.Millisecond))
	player.tickEnvironment(instance, players)
	hurtTwice := hurtHealth - envMagmaDamage
	if health, _, _ := player.healthStatus(); health != hurtTwice {
		t.Fatalf("无敌帧后生命 = %v, want %v", health, hurtTwice)
	}
	// 离开岩浆块：支撑方块换回石头后不再受伤。
	if !instance.testWorld().SetBlock(bx, by-1, bz, world.StoneBlock) {
		t.Fatal("无法替换岩浆块")
	}
	setPlayerLastHurt(player, time.Now().Add(-playerHurtCooldown-time.Millisecond))
	player.tickEnvironment(instance, players)
	if health, _, _ := player.healthStatus(); health != hurtTwice {
		t.Fatalf("离开岩浆块后生命 = %v, want %v", health, hurtTwice)
	}
}

// TestMagmaBlockDamagesMob 验证生物踩在岩浆块顶面时按 0.5 秒无敌帧节奏
// 受到 1 点伤害，离开后停止（tick 循环接线生效）。
func TestMagmaBlockDamagesMob(t *testing.T) {
	instance, w, pos, m := magmaMobSetup(t, "MagmaCow", mobCow)
	want := mobKinds[mobCow].health - envMagmaDamage

	instance.tick()
	if got := mobHealthLocked(instance, m); got != want {
		t.Fatalf("岩浆块上的生物生命 = %v, want %v", got, want)
	}
	// 生物无敌帧按 tick 计数：首次结算那一 tick 已消耗 1，剩余 9 tick 不结算。
	for i := 0; i < mobHurtCooldownTicks-1; i++ {
		instance.tick()
	}
	if got := mobHealthLocked(instance, m); got != want {
		t.Fatalf("无敌帧内生物生命 = %v, want %v", got, want)
	}
	instance.tick()
	want -= envMagmaDamage
	if got := mobHealthLocked(instance, m); got != want {
		t.Fatalf("无敌帧后生物生命 = %v, want %v", got, want)
	}
	// 离开岩浆块后不再受伤。
	if !w.SetBlock(pos[0], pos[1]-1, pos[2], world.StoneBlock) {
		t.Fatal("无法替换岩浆块")
	}
	instance.entityMu.Lock()
	m.HurtCooldown = 0
	instance.entityMu.Unlock()
	instance.tick()
	if got := mobHealthLocked(instance, m); got != want {
		t.Fatalf("离开岩浆块后生物生命 = %v, want %v", got, want)
	}
}

// TestMagmaBlockCreativePlayerImmune 验证创造模式玩家踩在岩浆块顶面不受伤；
// 同一位置切回生存模式立即受伤（排除“根本没触发判定”的假阳性）。
func TestMagmaBlockCreativePlayerImmune(t *testing.T) {
	instance, player, _, _, _ := magmaPlayerSetup(t, "MagmaCreative")
	player.setGameMode(uint8(config.GameModeCreative))

	instance.tick()
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("创造模式玩家生命 = %v, want %v", health, maxPlayerHealth)
	}
	player.setGameMode(uint8(config.GameModeSurvival))
	clearHurtCooldown(player)
	instance.tick()
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-envMagmaDamage {
		t.Fatalf("生存模式玩家生命 = %v, want %v", health, maxPlayerHealth-envMagmaDamage)
	}
}

// TestMagmaBlockDoesNotDamageOffTop 验证岩浆块只在“踩在顶面”时伤害：
// 站在岩浆块上方的石块上、以及悬空在岩浆块顶面上方都不触发。
func TestMagmaBlockDoesNotDamageOffTop(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "MagmaOffTop")
	player := findSession(t, instance, "MagmaOffTop")
	processBarrier(t, conn)
	instance.rules.naturalRegeneration.Store(false)

	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	clearPlayerArea(instance, bx, by-1, bz, 1, 4)
	// 岩浆块在石块下方一层：玩家踩的是石块顶面，不是岩浆块顶面。
	if !instance.testWorld().SetBlock(bx, by-2, bz, world.MagmaBlock) {
		t.Fatal("无法设置岩浆块")
	}
	player.setPlayerPosition(x, float64(by), z, 0, 0)
	clearHurtCooldown(player)
	instance.tick()
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("站在岩浆块上方石块上的生命 = %v, want %v", health, maxPlayerHealth)
	}

	// 生物悬空在岩浆块顶面上方 1 格：脚底不在顶面，不结算踩踏伤害。
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	if !w.SetBlock(baseX+3, floorY-1, baseZ, world.MagmaBlock) {
		t.Fatal("无法设置岩浆块")
	}
	m := instance.addMob(world.DimensionOverworld, mobCow, float64(baseX)+3.5, float64(floorY), float64(baseZ)+0.5)
	if m == nil {
		t.Fatal("addMob 失败")
	}
	if tickMobMagmaAt(instance, w, m, float64(floorY)+1) {
		t.Fatal("悬空生物触发了岩浆块踩踏伤害")
	}
	// 脚底嵌在岩浆块内部时同样不是“踩在顶面”。
	if tickMobMagmaAt(instance, w, m, float64(floorY)-0.5) {
		t.Fatal("嵌入岩浆块的生物触发了踩踏伤害")
	}
	if got := mobHealthLocked(instance, m); got != mobKinds[mobCow].health {
		t.Fatalf("未踩在顶面的生物生命 = %v, want %v", got, mobKinds[mobCow].health)
	}
}

// TestMagmaBlockFireResistantMobImmune 验证抗火效果免疫岩浆块踩踏伤害
// （原版 magma_block 的 hot_floor 属于 is_fire 伤害）。
func TestMagmaBlockFireResistantMobImmune(t *testing.T) {
	instance, _, _, m := magmaMobSetup(t, "MagmaFireRes", mobCow)
	instance.entityMu.Lock()
	m.Effects[registry.MobEffectFireResistance] = mobEffectInstance{active: true, duration: 200}
	instance.entityMu.Unlock()

	instance.tick()
	if got := mobHealthLocked(instance, m); got != mobKinds[mobCow].health {
		t.Fatalf("抗火生物生命 = %v, want %v", got, mobKinds[mobCow].health)
	}
}
