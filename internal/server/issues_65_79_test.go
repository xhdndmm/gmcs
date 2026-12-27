//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestIssue66ZombieEquipmentMatchesVanillaWeights(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "EquipWeights")
	instance.randState.Store(0x66)

	armorPieces, armored, weapons := 0, 0, 0
	for i := 0; i < 2000; i++ {
		m := &mob{Kind: mobZombie}
		instance.rollMobEquipment(m)
		pieces := 0
		for _, slot := range []int{protocol.EquipmentHead, protocol.EquipmentChest, protocol.EquipmentLegs, protocol.EquipmentFeet} {
			if !m.Equipment[slot].IsEmpty() {
				pieces++
			}
		}
		if pieces > 0 {
			armored++
			armorPieces += pieces
		}
		if !m.Equipment[protocol.EquipmentMainHand].IsEmpty() {
			weapons++
		}
	}
	// 原版 Normal：15% 触发护甲，首件后每槽 25% 继续；旧实现每槽 18%
	// 且 40% 铁剑，会显著超标。
	if armored > 700 {
		t.Fatalf("2000 只僵尸中 %d 只带甲，装备概率仍过高", armored)
	}
	if weapons > 100 {
		t.Fatalf("2000 只僵尸中 %d 只带主手武器，武器概率仍过高", weapons)
	}
	if armorPieces == 0 || weapons == 0 {
		t.Fatal("装备概率不应为 0（测试随机流异常）")
	}
}

func TestIssue68HelmetStopsSunBurnAndCreeperNeverBurns(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SunHelmet")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnY)), int(math.Floor(spawnZ))
	flattenTestArea(instance, baseX, baseY, baseZ, 4)
	instance.worldAge.Store(6000) // 正午

	zombie := instance.addMob(world.DimensionOverworld, mobZombie,
		float64(baseX)+0.5, float64(baseY)+0.1, float64(baseZ)+0.5)
	creeper := instance.addMob(world.DimensionOverworld, mobCreeper,
		float64(baseX)+2.5, float64(baseY)+0.1, float64(baseZ)+0.5)
	if zombie == nil || creeper == nil {
		t.Fatal("生成测试生物失败")
	}
	instance.entityMu.Lock()
	zombie.Equipment[protocol.EquipmentHead] = equipmentTestStack(t, "minecraft:iron_helmet")
	instance.entityMu.Unlock()

	instance.tick()
	instance.entityMu.Lock()
	zombieFire, creeperFire := zombie.FireTicks, creeper.FireTicks
	instance.entityMu.Unlock()
	if zombieFire != 0 {
		t.Fatalf("戴头盔的僵尸仍被阳光点燃：FireTicks=%d", zombieFire)
	}
	// 苦力怕不在原版亡灵日光燃烧列表内。
	if creeperFire != 0 {
		t.Fatalf("苦力怕不应被阳光点燃：FireTicks=%d", creeperFire)
	}

	instance.entityMu.Lock()
	zombie.Equipment[protocol.EquipmentHead] = item.Empty()
	instance.entityMu.Unlock()
	instance.tick()
	instance.entityMu.Lock()
	zombieFire = zombie.FireTicks
	instance.entityMu.Unlock()
	if zombieFire <= 0 {
		t.Fatal("移除头盔后僵尸应被阳光点燃")
	}
}

func TestIssue69EquipmentAttributeModifiersAreSent(t *testing.T) {
	player := newEquipmentAttributePlayer(t, "ArmorPacket")
	player.inventory.Set(item.SlotChest, equipmentTestStack(t, "minecraft:diamond_chestplate"))
	player.refreshEquipmentSnapshot()

	player.stateMu.Lock()
	packet := player.attributeUpdatePacketLocked(attrArmor)
	player.stateMu.Unlock()
	if len(packet) == 0 {
		t.Fatal("装备变化后未生成 armor Update Attributes 包")
	}
	_, attributes := decodeAttributeUpdatePacket(t, packet)
	wantID, _ := attributeProtocolID(attrArmor)
	for _, attribute := range attributes {
		if attribute.AttributeID != wantID {
			continue
		}
		if len(attribute.Modifiers) == 0 {
			t.Fatal("armor 包没有装备派生修饰符（客户端护甲条仍会是 0）")
		}
		return
	}
	t.Fatal("armor 包缺少 armor 属性")
}

func TestIssue70SplashPotionThrownAtBlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BlockPotion")
	player := findSession(t, instance, "BlockPotion")

	splashID, err := registry.ItemID("minecraft:splash_potion")
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(item.SlotHotbarStart, item.Stack{ItemID: splashID, Count: 1, PotionID: registry.PotionHarming + 1})
	x, y, z, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	player.setPlayerPosition(x, y, z, 0, 90)
	// 对着脚下方块使用 Use Item On：服务端必须在方块交互未消费时回退 Item.use。
	sendUseItemOn(t, conn, baseX, baseY-1, baseZ, 1)
	processBarrier(t, conn)
	if got := player.inventory.Get(item.SlotHotbarStart); !got.IsEmpty() {
		t.Fatalf("喷溅药水未被消耗，count=%d", got.Count)
	}
	for i := 0; i < 25; i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatal("对着方块掷喷溅伤害药水没有产生效果")
	}
}

func TestIssue73MonsterSpawnsEveryTick(t *testing.T) {
	if got := mobCategorySpawnInterval(mobCategoryMonster); got != 1 {
		t.Fatalf("怪物刷怪间隔 = %d tick，want 1", got)
	}
}

func TestIssue75MushroomBiomeBlocksHostileSpawns(t *testing.T) {
	if !biomeBlocksHostileSpawns("minecraft:mushroom_fields") {
		t.Fatal("mushroom_fields 应被标记为禁止敌对自然生成")
	}
	if biomeBlocksHostileSpawns("minecraft:plains") {
		t.Fatal("plains 不应被标记为禁止敌对生成")
	}
}

func TestIssue78WorldgenLavaSourceScheduled(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "LavaSpring")
	w := instance.testWorld()
	x, y, z := 2, 80, 2
	if !w.SetBlock(x, y, z, world.LavaBlock) {
		t.Fatal("设置岩浆源失败")
	}
	_ = w.SetBlock(x, y-1, z, world.AirBlock)
	_ = w.SetBlock(x+1, y, z, world.AirBlock)
	pos := world.ChunkPos{X: x >> 4, Z: z >> 4}
	instance.scheduleWorldgenLavaTicks(w, world.DimensionOverworld, pos)
	instance.tickFluids()
	if got := w.BlockAtNoLoad(x, y-1, z); got == world.AirBlock {
		t.Fatal("世界生成岩浆源没有被安排流动")
	}
}

func TestIssue67CreeperFuseVanillaTiming(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "CreeperFuse")
	player := findSession(t, instance, "CreeperFuse")
	x, y, z, _, _ := player.playerPosition()
	creeper := instance.addMob(world.DimensionOverworld, mobCreeper, x+2, y, z)
	if creeper == nil {
		t.Fatal("生成苦力怕失败")
	}
	instance.tick()
	instance.entityMu.Lock()
	fuse := creeper.Fuse
	dead := creeper.Dead
	instance.entityMu.Unlock()
	if dead || fuse > 2 {
		t.Fatalf("苦力怕首 tick 不应爆炸/引信瞬间拉满：fuse=%d dead=%v", fuse, dead)
	}
	for i := 0; i < 5; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	fuse = creeper.Fuse
	dead = creeper.Dead
	instance.entityMu.Unlock()
	if dead || fuse > 10 {
		t.Fatalf("苦力怕引信推进过快：fuse=%d dead=%v（原版 30 tick）", fuse, dead)
	}
}

func TestIssue72PortalSearchLoadsNeighborChunk(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PortalSearch")
	w := instance.testWorld()
	if _, err := w.Chunk(1, 0); err != nil {
		t.Fatal(err)
	}
	state, ok := portalBlockState("x")
	if !ok {
		t.Fatal("nether portal state missing")
	}
	if !w.SetBlock(16, 64, 0, state) {
		t.Fatal("设置邻区传送门失败")
	}
	if _, err := w.UnloadAll(); err != nil {
		t.Fatal(err)
	}
	x, y, z, found := instance.findExistingNetherPortal(w, 0, 64, 0)
	if !found {
		t.Fatal("目标区块邻近的传送门没有被找到（会重复建门）")
	}
	if math.Abs(x-16.5) > 1e-9 || math.Abs(y-64) > 1e-9 || math.Abs(z-0.5) > 1e-9 {
		t.Fatalf("found portal at (%.1f,%.0f,%.1f), want (16.5,64,0.5)", x, y, z)
	}
}

// TestIssue78FluidSpreadDoesNotGenerateChunk 验证 Tick 线程的流体扩散不会
// 因为目标格位于未加载区块而触发同步区块生成（PR #78 回归）。
func TestIssue78FluidSpreadDoesNotGenerateChunk(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FluidBorder")
	w := instance.testWorld()
	sourcePos := world.ChunkPos{X: 1000, Z: 1000}
	if _, err := w.Chunk(sourcePos.X, sourcePos.Z); err != nil {
		t.Fatal(err)
	}
	x, y, z := sourcePos.X*16+15, 80, sourcePos.Z*16+15
	neighbor := world.ChunkPos{X: sourcePos.X + 1, Z: sourcePos.Z}
	if _, ok := w.ChunkAt(neighbor); ok {
		t.Fatal("测试前提失败：相邻区块一开始应未加载")
	}
	instance.fluidSpreadTo(w, world.DimensionOverworld, [3]int{x + 1, y, z}, world.AirBlock, world.WaterBlock)
	if _, ok := w.ChunkAt(neighbor); ok {
		t.Fatal("流体扩散写入未加载区块，触发了同步区块生成")
	}
}
