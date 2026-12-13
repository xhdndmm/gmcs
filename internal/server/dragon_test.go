//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestDragonCrystalsSpawnAndHeal 验证 10 颗水晶与治疗周期。
func TestDragonCrystalsSpawnAndHeal(t *testing.T) {
	instance := &Server{endCrystalTypeID: 42}
	crystals := instance.spawnDragonCrystalsLocked()
	if len(crystals) != dragonCrystalCount {
		t.Fatalf("水晶数量 = %d, want %d", len(crystals), dragonCrystalCount)
	}
	for i, crystal := range crystals {
		if crystal.Dead || crystal.Dim != world.DimensionEnd {
			t.Fatalf("水晶 %d 状态异常: %+v", i, crystal)
		}
		if d := math.Hypot(crystal.X, crystal.Z); d < dragonCrystalRadius-0.01 || d > dragonCrystalRadius+0.01 {
			t.Fatalf("水晶 %d 半径 = %v, want %v", i, d, dragonCrystalRadius)
		}
	}
	dragon := &dragonEntity{Dim: world.DimensionEnd, X: dragonCrystalRadius, Y: dragonCrystalHeight, Z: 0, Health: 100}
	instance.dragon = dragon
	instance.entityIDs.Store(100) // 保证新 ID 不与水晶冲突（测试不依赖具体值）
	for i := 0; i < dragonCrystalHealInterval; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health <= 100 {
		t.Fatalf("水晶未治疗龙：生命 = %v", dragon.Health)
	}
	// 超过最大值时封顶。
	dragon.Health = dragonMaxHealth - 1
	for i := 0; i < dragonCrystalHealInterval*20; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != dragonMaxHealth {
		t.Fatalf("治疗封顶 = %v, want %v", dragon.Health, dragonMaxHealth)
	}
}

// TestDragonCrystalUsesPillarTop 验证水晶 Y 取实际黑曜石柱顶端的上一格，
// 而不是固定 y=64/76；无世界数据时才退回旧近似值。
func TestDragonCrystalUsesPillarTop(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	if !w.SetBlock(42, 90, 0, world.ObsidianBlock) {
		t.Fatal("放置黑曜石柱失败")
	}
	if got := dragonCrystalY(w, 42, 0); got != 91 {
		t.Fatalf("柱顶水晶 Y = %v, want 91", got)
	}
	if got := dragonCrystalY(nil, 42, 0); got != dragonCrystalHeight {
		t.Fatalf("无世界回退 Y = %v, want %v", got, dragonCrystalHeight)
	}
}

// TestDragonCrystalDestroyedByAttack 验证攻击水晶会移除并返回 handled。
func TestDragonCrystalDestroyedByAttack(t *testing.T) {
	instance := &Server{endCrystalTypeID: 42}
	crystals := instance.spawnDragonCrystalsLocked()
	crystal := crystals[0]
	var buf bytes.Buffer
	player := &session{writer: &buf, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: crystal.X, y: crystal.Y, z: crystal.Z})
	if !instance.tryAttackDragonCrystal(player, crystal.ID) {
		t.Fatal("水晶攻击未被处理")
	}
	if !crystal.Dead {
		t.Fatal("水晶未销毁")
	}
	if len(instance.dragonCrystals) != dragonCrystalCount-1 {
		t.Fatalf("剩余水晶 = %d, want %d", len(instance.dragonCrystals), dragonCrystalCount-1)
	}
}

// TestDragonBossBarIncludesDragon 验证龙血条进入统一快照。
func TestDragonBossBarIncludesDragon(t *testing.T) {
	instance := &Server{dragon: &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd, Health: 100,
	}}
	var buf bytes.Buffer
	player := &session{writer: &buf, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd})
	instance.syncBossBars([]*session{player})
	action, _ := decodeBossBarPacket(t, &buf)
	if action != protocol.BossBarActionAdd {
		t.Fatalf("龙血条 action = %d, want add", action)
	}
}

// TestDragonPerchAndBreath 验证 600 tick 后进入栖息并喷吐龙息。
func TestDragonPerchAndBreath(t *testing.T) {
	instance := &Server{dragonTypeID: 1, endCrystalTypeID: 42}
	player := &session{writer: &bytes.Buffer{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, y: 70})
	instance.tickDragon([]*session{player}) // 首次生成
	instance.entityMu.Lock()
	dragon := instance.dragon
	instance.entityMu.Unlock()
	if dragon == nil {
		t.Fatal("龙未生成")
	}
	instance.entityMu.Lock()
	dragon.OrbitTicks = dragonPerchInterval - 1
	instance.entityMu.Unlock()
	instance.tickDragon([]*session{player})
	instance.entityMu.Lock()
	perch := dragon.PerchTicks
	instance.entityMu.Unlock()
	if perch != dragonPerchTicks {
		t.Fatalf("栖息 tick = %d, want %d", perch, dragonPerchTicks)
	}
	instance.entityMu.Lock()
	dragon.PerchTicks = 1
	dragon.BreathTicks = dragonBreathInterval - 1
	instance.entityMu.Unlock()
	instance.tickDragon([]*session{player})
	instance.entityMu.Lock()
	breath := dragon.BreathTicks
	instance.entityMu.Unlock()
	if breath != 0 {
		t.Fatalf("龙息计时 = %d, want 0（已喷发）", breath)
	}
}

func TestDragonDefeatBuildsExitPortalEggAndGateways(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	end := instance.worldFor(world.DimensionEnd)
	t.Cleanup(func() { _ = end.Close(); _ = instance.testWorld().Close() })

	instance.spawnEndExitPortalAndGateways()
	portal, ok := registry.BlockStateIDs["minecraft:end_portal"]
	if !ok {
		t.Fatal("missing end portal state")
	}
	centerY, ok := endExitPortalY(end)
	if !ok {
		t.Fatal("无法确定末地出口传送门中心高度")
	}
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if got := end.BlockAt(dx, centerY, dz); got != portal {
				t.Fatalf("exit portal (%d,%d,%d) = %d, want %d", dx, centerY, dz, got, portal)
			}
		}
	}
	egg, ok := registry.BlockStateIDs["minecraft:dragon_egg"]
	if !ok {
		t.Fatal("missing dragon egg state")
	}
	if got := end.BlockAt(0, centerY+1, 0); got != egg {
		t.Fatalf("dragon egg = %d, want %d", got, egg)
	}
	gateway, ok := registry.BlockStateIDs["minecraft:end_gateway"]
	if !ok {
		t.Fatal("missing end gateway state")
	}
	count := 0
	for i := 0; i < 20; i++ {
		angle := 2 * math.Pi * float64(i) / 20
		x := int(math.Round(math.Cos(angle) * 96))
		z := int(math.Round(math.Sin(angle) * 96))
		found := false
		for y := 60; y <= 70; y++ {
			if end.BlockAt(x, y, z) == gateway {
				found = true
				break
			}
		}
		if found {
			count++
		}
	}
	if count != 20 {
		t.Fatalf("gateway count = %d, want 20", count)
	}

	// 龙已被击败且出口传送门存在时，重启后的 tick 不应重新生成龙。
	player := &session{writer: &bytes.Buffer{}, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd})
	instance.dragon = nil
	instance.tickDragon([]*session{player})
	instance.entityMu.Lock()
	respawned := instance.dragon
	instance.entityMu.Unlock()
	if respawned != nil {
		t.Fatal("出口传送门已存在时不应重新生成末影龙")
	}
}

func TestDragonEggTeleportsWhenHit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	egg, ok := registry.BlockStateIDs["minecraft:dragon_egg"]
	if !ok {
		t.Fatal("missing dragon egg state")
	}
	w.SetBlock(8, 65, 8, egg)
	if !instance.teleportDragonEgg(w, world.DimensionOverworld, 8, 65, 8) {
		t.Fatal("dragon egg did not teleport")
	}
	if got := w.BlockAt(8, 65, 8); got != world.AirBlock {
		t.Fatalf("old dragon egg position = %d, want air", got)
	}
	found := false
	for x := -8; x <= 24 && !found; x++ {
		for z := -8; z <= 24 && !found; z++ {
			for y := 58; y <= 72; y++ {
				if w.BlockAt(x, y, z) == egg {
					found = true
					break
				}
			}
		}
	}
	if !found {
		t.Fatal("dragon egg not found after teleport")
	}
}

func TestPlaceEndCrystalOnObsidian(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	if !w.SetBlock(5, 64, 5, world.ObsidianBlock) {
		t.Fatal("set obsidian")
	}
	player := &session{server: instance, writer: &bytes.Buffer{}}
	stack, err := item.FromName("minecraft:end_crystal", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, stack)
	use := protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: 1}
	if !instance.placeEndCrystal(player, w, world.DimensionOverworld, use, world.ObsidianBlock) {
		t.Fatal("placeEndCrystal returned false")
	}
	instance.entityMu.Lock()
	count := len(instance.dragonCrystals)
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("crystal count = %d, want 1", count)
	}
	if got := player.inventory.Get(0); !got.IsEmpty() {
		t.Fatalf("end crystal item not consumed: %+v", got)
	}
}
