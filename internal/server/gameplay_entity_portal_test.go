//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// lightTestPortalFrame 在 buildPortalFrame 搭好的 2×3 框架内点亮传送门方块
// （门面沿 X 展开，axis=x）。
func lightTestPortalFrame(t *testing.T, instance *Server, x, y, z int) {
	t.Helper()
	state, ok := portalBlockState("x")
	if !ok {
		t.Fatal("nether_portal axis=x state missing from registry")
	}
	for dx := 0; dx <= 1; dx++ {
		for dy := 0; dy <= 2; dy++ {
			if !instance.testWorld().SetBlock(x+dx, y+dy, z, state) {
				t.Fatalf("SetBlock portal (%d,%d,%d) failed", x+dx, y+dy, z)
			}
		}
	}
}

// testNetherPortal 在出生点附近搭建并点亮一个下界传送门，返回门内底部中心
// 坐标（脚部）。
func testNetherPortal(t *testing.T, instance *Server) (int, int, int) {
	t.Helper()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	y := int(math.Floor(spawnY))
	clearTestArea(instance, baseX, y-1, baseZ, 4)
	buildPortalFrame(t, instance, baseX, y, baseZ)
	lightTestPortalFrame(t, instance, baseX, y, baseZ)
	return baseX, y, baseZ
}

// TestMobNetherPortalTravel 验证生物站进下界传送门后传送到下界，传送冷却
// 阻止立即回传，冷却清零后可以从下界门回到主世界。
func TestMobNetherPortalTravel(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "MobPortal")
	baseX, y, baseZ := testNetherPortal(t, instance)

	portalX, portalY, portalZ := float64(baseX)+0.5, float64(y), float64(baseZ)+0.5
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, portalX, portalY, portalZ)
	if zombie == nil {
		t.Fatal("failed to spawn zombie")
	}
	instance.entityMu.Lock()
	zombie.PortalTicks = entityPortalDelayTicks - 1
	instance.entityMu.Unlock()
	instance.tickMobs(nil)

	instance.entityMu.Lock()
	dim, x, destY, z := zombie.Dim, zombie.X, zombie.Y, zombie.Z
	kind := zombie.Kind
	cooldown := zombie.PortalCooldown
	instance.entityMu.Unlock()
	if dim != world.DimensionNether {
		t.Fatalf("mob dimension = %v, want nether", dim)
	}
	if kind != mobZombie {
		t.Fatalf("mob kind = %v after teleport, want mobZombie", kind)
	}
	if cooldown <= 0 {
		t.Fatalf("mob portal cooldown = %d, want > 0", cooldown)
	}
	nether := instance.worldFor(world.DimensionNether)
	if _, _, _, ok := instance.findExistingNetherPortal(nether, int(math.Floor(x)), int(math.Floor(destY)), int(math.Floor(z))); !ok {
		t.Fatalf("no nether portal near mob destination (%v,%v,%v)", x, destY, z)
	}
	if isNetherPortalState(nether.BlockAt(int(math.Floor(x)), int(math.Floor(destY)), int(math.Floor(z)))) {
		t.Fatalf("mob destination (%v,%v,%v) should be offset out of the portal block", x, destY, z)
	}

	// 把生物放回下界门内并把进入计时推到临界值：冷却未清时不得回传。
	portalX, portalY, portalZ, ok := instance.findExistingNetherPortal(nether, int(math.Floor(x)), int(math.Floor(destY)), int(math.Floor(z)))
	if !ok {
		t.Fatal("nether portal disappeared")
	}
	instance.entityMu.Lock()
	zombie.X, zombie.Y, zombie.Z = portalX, portalY, portalZ
	zombie.PortalTicks = entityPortalDelayTicks - 1
	instance.entityMu.Unlock()
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	dim = zombie.Dim
	instance.entityMu.Unlock()
	if dim != world.DimensionNether {
		t.Fatalf("mob dimension = %v during cooldown, want nether (no immediate return)", dim)
	}

	// 冷却清零后再次站进门内：回到主世界。
	instance.entityMu.Lock()
	zombie.X, zombie.Y, zombie.Z = portalX, portalY, portalZ
	zombie.PortalTicks = entityPortalDelayTicks - 1
	zombie.PortalCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	dim = zombie.Dim
	instance.entityMu.Unlock()
	if dim != world.DimensionOverworld {
		t.Fatalf("mob dimension = %v, want overworld after returning", dim)
	}
}

// TestItemEntityNetherPortalTravel 验证掉落物站进下界传送门后传送到下界，
// 物品堆栈保持不变，落点位于门面之外。
func TestItemEntityNetherPortalTravel(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ItemPortal")
	baseX, y, baseZ := testNetherPortal(t, instance)

	stack, err := item.FromName("minecraft:stone", 3)
	if err != nil {
		t.Fatalf("stone item missing: %v", err)
	}
	drop := instance.spawnItem(world.DimensionOverworld, stack,
		float64(baseX)+0.5, float64(y), float64(baseZ)+0.5, 0, 0, 0, 600)
	if drop == nil {
		t.Fatal("failed to spawn item entity")
	}
	instance.entityMu.Lock()
	drop.PortalTicks = entityPortalDelayTicks - 1
	instance.entityMu.Unlock()
	instance.tickItems(nil)

	instance.entityMu.Lock()
	dim, x, destY, z := drop.Dim, drop.X, drop.Y, drop.Z
	count := drop.Stack.Count
	itemID := drop.Stack.ItemID
	cooldown := drop.PortalCooldown
	instance.entityMu.Unlock()
	if dim != world.DimensionNether {
		t.Fatalf("item dimension = %v, want nether", dim)
	}
	if cooldown <= 0 {
		t.Fatalf("item portal cooldown = %d, want > 0", cooldown)
	}
	if count != 3 || itemID != stack.ItemID {
		t.Fatalf("item stack = (id=%d,count=%d), want (id=%d,count=3)", itemID, count, stack.ItemID)
	}
	nether := instance.worldFor(world.DimensionNether)
	if isNetherPortalState(nether.BlockAt(int(math.Floor(x)), int(math.Floor(destY)), int(math.Floor(z)))) {
		t.Fatalf("item destination (%v,%v,%v) should be offset out of the portal block", x, destY, z)
	}
}

// TestEntityPortalRequiresPortalBlock 验证生物与掉落物不在传送门方块内时
// 不会被传送，进入计时也会清零。
func TestEntityPortalRequiresPortalBlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "NoPortal")
	baseX, y, baseZ := testNetherPortal(t, instance)
	// 传送门右侧的空地（clearTestArea 铺了石头地面）。
	outX, outZ := float64(baseX+4)+0.5, float64(baseZ+4)+0.5

	zombie := instance.addMob(world.DimensionOverworld, mobZombie, outX, float64(y), outZ)
	if zombie == nil {
		t.Fatal("failed to spawn zombie")
	}
	stack, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatalf("stone item missing: %v", err)
	}
	drop := instance.spawnItem(world.DimensionOverworld, stack, outX, float64(y), outZ, 0, 0, 0, 600)
	if drop == nil {
		t.Fatal("failed to spawn item entity")
	}
	instance.entityMu.Lock()
	zombie.PortalTicks = entityPortalDelayTicks - 1
	drop.PortalTicks = entityPortalDelayTicks - 1
	instance.entityMu.Unlock()
	instance.tickMobs(nil)
	instance.tickItems(nil)

	instance.entityMu.Lock()
	mobDim, mobTicks := zombie.Dim, zombie.PortalTicks
	itemDim, itemTicks := drop.Dim, drop.PortalTicks
	instance.entityMu.Unlock()
	if mobDim != world.DimensionOverworld {
		t.Fatalf("mob outside portal teleported to %v", mobDim)
	}
	if mobTicks != 0 {
		t.Fatalf("mob portal ticks = %d outside portal, want 0", mobTicks)
	}
	if itemDim != world.DimensionOverworld {
		t.Fatalf("item outside portal teleported to %v", itemDim)
	}
	if itemTicks != 0 {
		t.Fatalf("item portal ticks = %d outside portal, want 0", itemTicks)
	}
}
