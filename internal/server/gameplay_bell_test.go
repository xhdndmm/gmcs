//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 钟（minecraft:bell）测试：右键敲响后，只有 32 格内存在袭击者才共鸣；
// 共鸣时给 48 格内全部袭击者施加 60 tick 发光，非袭击者不受影响。

// bellTestArena 放置一个钟并把玩家放到可交互范围。
func bellTestArena(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	x, y, z := spawnAreaBlock(t, instance, 3, 0)
	state, ok := registry.BlockStateIDs["minecraft:bell"]
	if !ok || !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatal("无法放置钟")
	}
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	return instance, player, x, y, z
}

// spawnAreaBlock 返回出生点水平偏移后的方块坐标，并在该位置清出空气。
func spawnAreaBlock(t *testing.T, instance *Server, dx, dz int) (int, int, int) {
	t.Helper()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX)+dx, int(spawnY), int(spawnZ)+dz
	w := instance.testWorld()
	w.SetBlock(x, y-1, z, world.StoneBlock)
	w.SetBlock(x, y, z, world.AirBlock)
	w.SetBlock(x, y+1, z, world.AirBlock)
	return x, y, z
}

// TestBellRingsAndGlowsRaiders 验证共鸣时袭击者获得 60 tick 发光，
// 非袭击者不发光。
func TestBellRingsAndGlowsRaiders(t *testing.T) {
	instance, player, x, y, z := bellTestArena(t, "BellRing")
	pillager := instance.addMob(world.DimensionOverworld, mobPillager, float64(x)+3.5, float64(y), float64(z)+0.5)
	if pillager == nil {
		t.Fatal("生成掠夺者失败")
	}
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, float64(x)+4.5, float64(y), float64(z)+0.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}

	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})

	instance.entityMu.Lock()
	glow := pillager.Effects[registry.MobEffectGlowing]
	zombieGlow := zombie.Effects[registry.MobEffectGlowing]
	pillagerGlowing := pillager.Glowing
	zombieGlowing := zombie.Glowing
	instance.entityMu.Unlock()
	if !glow.active || glow.duration != bellGlowingTicks || !pillagerGlowing {
		t.Fatalf("掠夺者发光 = %+v / Glowing=%v, want active duration %d", glow, pillagerGlowing, bellGlowingTicks)
	}
	if zombieGlow.active || zombieGlowing {
		t.Fatal("非袭击者不应获得钟的发光")
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatBellRing); got != 1 {
		t.Fatalf("bell_ring = %d, want 1", got)
	}
}

// TestBellWithoutNearbyRaiderDoesNotGlow 验证 32 格内没有袭击者时不共鸣，
// 即使 48 格内还有另一个袭击者。
func TestBellWithoutNearbyRaiderDoesNotGlow(t *testing.T) {
	instance, player, x, y, z := bellTestArena(t, "BellNoResonance")
	pillager := instance.addMob(world.DimensionOverworld, mobPillager, float64(x)+40.5, float64(y), float64(z)+0.5)
	if pillager == nil {
		t.Fatal("生成掠夺者失败")
	}
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	instance.entityMu.Lock()
	glow := pillager.Effects[registry.MobEffectGlowing]
	instance.entityMu.Unlock()
	if glow.active || pillager.Glowing {
		t.Fatal("32 格内无袭击者时不应共鸣发光")
	}
}

// TestBellIgnoresOtherBlocks 验证非钟方块不触发敲钟路径。
func TestBellIgnoresOtherBlocks(t *testing.T) {
	instance, player, x, y, z := bellTestArena(t, "BellOtherBlock")
	instance.testWorld().SetBlock(x, y, z, world.StoneBlock)
	if instance.tryUseBell(player, instance.testWorld(), world.DimensionOverworld, x, y, z, world.StoneBlock) {
		t.Fatal("石头被当作钟处理")
	}
}
