//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// axolotlBucketTestServer 建立一个可交互的测试服务器并返回主世界。
func axolotlBucketTestServer(t *testing.T, name string) (*Server, *session, *world.World) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, name)
	return instance, activeSession(t, instance, name), instance.testWorld()
}

// axolotlBucketTestStack 构造带变体与年龄组件的axolotl_bucket 物品。
func axolotlBucketTestStack(t *testing.T, variant uint8, age int32) item.Stack {
	t.Helper()
	id, err := registry.ItemID(axolotlBucketItemName)
	if err != nil {
		t.Fatal(err)
	}
	stack := item.Stack{ItemID: id, Count: 1}
	stack = stack.WithComponent(bucketEntityDataComponentID, axolotlBucketEntityData(age))
	return stack.WithComponent(axolotlVariantComponentID, protocol.AppendVarInt(nil, int32(variant)))
}

// axolotlBucketTestWater 在 (x,y,z) 放置水源方块。
func axolotlBucketTestWater(t *testing.T, w *world.World, x, y, z int) {
	t.Helper()
	source, ok := fluidSourceState(waterBlockName)
	if !ok || !w.SetBlock(x, y, z, source) {
		t.Fatalf("无法放置水源方块 (%d,%d,%d)", x, y, z)
	}
}

// TestAxolotlBucketCapture 验证水桶右键美西螈收起为美西螈桶，
// 桶内保存变体与年龄（Age 负值表示幼年），且生物从世界中移除。
func TestAxolotlBucketCapture(t *testing.T) {
	instance, player, _ := axolotlBucketTestServer(t, "AxolotlCatcher")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	axolotl := instance.addMob(world.DimensionOverworld, mobAxolotl, x+2, y, z)
	axolotl.AxolotlVariant = 3
	axolotl.Baby = true
	axolotl.AgeTicks = 1200
	slot := player.selectedHotbarSlot()

	// 原版 Bucketable 要求手持水桶：空桶不捕获。
	emptyBucket, err := item.FromName(bucketItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, emptyBucket)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: axolotl.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := player.inventory.Get(slot); !isItem(got, bucketItemName) {
		t.Fatalf("空桶捕获后手持物品 = %+v，want bucket", got)
	}
	instance.entityMu.Lock()
	_, alive := instance.mobs[axolotl.ID]
	instance.entityMu.Unlock()
	if !alive {
		t.Fatal("空桶不应收起美西螈")
	}

	waterBucket, err := item.FromName(waterBucketItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, waterBucket)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: axolotl.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	got := player.inventory.Get(slot)
	if !isItem(got, axolotlBucketItemName) {
		t.Fatalf("捕获后手持物品 = %+v，want axolotl_bucket", got)
	}
	if variant := axolotlBucketVariant(got); variant != 3 {
		t.Fatalf("桶内变体 = %d，want 3", variant)
	}
	if age := axolotlBucketAge(got); age != -1200 {
		t.Fatalf("桶内 Age = %d，want -1200", age)
	}
	instance.entityMu.Lock()
	_, alive = instance.mobs[axolotl.ID]
	instance.entityMu.Unlock()
	if alive {
		t.Fatal("捕获后生物仍然存在")
	}
}

// TestAxolotlBucketRelease 验证美西螈桶右键水面释放对应美西螈并变回空桶。
func TestAxolotlBucketRelease(t *testing.T) {
	instance, player, w := axolotlBucketTestServer(t, "AxolotlReleaser")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	axolotlBucketTestWater(t, w, int(x), int(y), int(z))
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, axolotlBucketTestStack(t, 2, -600))

	use := protocol.UseItemOn{X: int(x), Y: int(y), Z: int(z), Direction: 1}
	if !instance.tryUseBucket(player, w, use) {
		t.Fatal("美西螈桶释放失败")
	}
	if got := player.inventory.Get(slot); !isItem(got, bucketItemName) {
		t.Fatalf("释放后手持物品 = %+v，want bucket", got)
	}
	released := findAxolotlNear(t, instance, x+0.5, y+1, z+0.5)
	if released.AxolotlVariant != 2 {
		t.Fatalf("释放出的变体 = %d，want 2", released.AxolotlVariant)
	}
	if !released.Baby || released.AgeTicks != 600 {
		t.Fatalf("释放出的年龄 = Baby:%v AgeTicks:%d，want true/600", released.Baby, released.AgeTicks)
	}
}

// TestAxolotlBucketPreservesVariantAndAge 验证捕获后再释放保持变体与年龄。
func TestAxolotlBucketPreservesVariantAndAge(t *testing.T) {
	instance, player, w := axolotlBucketTestServer(t, "AxolotlRoundTrip")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	axolotl := instance.addMob(world.DimensionOverworld, mobAxolotl, x+2, y, z)
	axolotl.AxolotlVariant = 4
	axolotl.Baby = false
	axolotl.AgeTicks = 0
	slot := player.selectedHotbarSlot()
	waterBucket, err := item.FromName(waterBucketItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, waterBucket)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: axolotl.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := player.inventory.Get(slot); !isItem(got, axolotlBucketItemName) {
		t.Fatalf("捕获后手持物品 = %+v，want axolotl_bucket", got)
	}

	axolotlBucketTestWater(t, w, int(x), int(y), int(z))
	use := protocol.UseItemOn{X: int(x), Y: int(y), Z: int(z), Direction: 1}
	if !instance.tryUseBucket(player, w, use) {
		t.Fatal("美西螈桶释放失败")
	}
	released := findAxolotlNear(t, instance, x+0.5, y+1, z+0.5)
	if released.AxolotlVariant != 4 {
		t.Fatalf("往返后的变体 = %d，want 4", released.AxolotlVariant)
	}
	if released.Baby {
		t.Fatal("成年美西螈往返后变成了幼年")
	}
}

// TestAxolotlBucketCreativeDoesNotConsume 验证创造模式捕获/释放都不改变手持物品。
func TestAxolotlBucketCreativeDoesNotConsume(t *testing.T) {
	instance, player, w := axolotlBucketTestServer(t, "AxolotlCreative")
	player.setGameMode(uint8(config.GameModeCreative))
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	axolotl := instance.addMob(world.DimensionOverworld, mobAxolotl, x+2, y, z)
	slot := player.selectedHotbarSlot()
	waterBucket, err := item.FromName(waterBucketItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, waterBucket)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: axolotl.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := player.inventory.Get(slot); !isItem(got, waterBucketItemName) {
		t.Fatalf("创造模式捕获后手持物品 = %+v，want water_bucket", got)
	}
	instance.entityMu.Lock()
	_, alive := instance.mobs[axolotl.ID]
	instance.entityMu.Unlock()
	if alive {
		t.Fatal("创造模式捕获后生物仍然存在")
	}

	player.inventory.Set(slot, axolotlBucketTestStack(t, 1, 0))
	axolotlBucketTestWater(t, w, int(x), int(y), int(z))
	use := protocol.UseItemOn{X: int(x), Y: int(y), Z: int(z), Direction: 1}
	if !instance.tryUseBucket(player, w, use) {
		t.Fatal("创造模式释放失败")
	}
	if got := player.inventory.Get(slot); !isItem(got, axolotlBucketItemName) {
		t.Fatalf("创造模式释放后手持物品 = %+v，want axolotl_bucket", got)
	}
	if released := findAxolotlNear(t, instance, x+0.5, y+1, z+0.5); released.AxolotlVariant != 1 {
		t.Fatalf("创造模式释放出的变体 = %d，want 1", released.AxolotlVariant)
	}
}

// TestAxolotlBucketIgnoresNonAxolotl 验证水桶右键其它水生生物不会捕获。
func TestAxolotlBucketIgnoresNonAxolotl(t *testing.T) {
	instance, player, _ := axolotlBucketTestServer(t, "AxolotlNonTarget")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	cod := instance.addMob(world.DimensionOverworld, mobCod, x+2, y, z)
	slot := player.selectedHotbarSlot()
	waterBucket, err := item.FromName(waterBucketItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, waterBucket)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: cod.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := player.inventory.Get(slot); !isItem(got, waterBucketItemName) {
		t.Fatalf("非美西螈捕获后手持物品 = %+v，want water_bucket", got)
	}
	instance.entityMu.Lock()
	_, alive := instance.mobs[cod.ID]
	instance.entityMu.Unlock()
	if !alive {
		t.Fatal("非美西螈生物被错误移除")
	}
}

// findAxolotlNear 返回距离 (x,y,z) 最近的存活美西螈；找不到时让测试失败。
func findAxolotlNear(t *testing.T, instance *Server, x, y, z float64) *mob {
	t.Helper()
	var best *mob
	bestDistance := 2.0
	instance.entityMu.Lock()
	for _, m := range instance.mobs {
		if m.Kind != mobAxolotl || m.Dead {
			continue
		}
		dx, dy, dz := m.X-x, m.Y-y, m.Z-z
		distance := dx*dx + dy*dy + dz*dz
		if distance < bestDistance {
			best, bestDistance = m, distance
		}
	}
	instance.entityMu.Unlock()
	if best == nil {
		t.Fatalf("在 (%.1f,%.1f,%.1f) 附近找不到美西螈", x, y, z)
	}
	return best
}

// TestAxolotlBucketVariantSync 验证桶释放/状态写回变体变化时补发
// DATA_VARIANT_ID（索引 17），不会让客户端继续显示 addMob 的随机初始变体。
func TestAxolotlBucketVariantSync(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{0x79}
	player.markJoined()
	instance.players[player.uuid] = player
	player.setPlayerPosition(0.5, 64, 0.5, 0, 0)
	axolotl := instance.addMob(world.DimensionOverworld, mobAxolotl, 1.5, 64, 0.5)
	if axolotl == nil {
		t.Fatal("生成美西螈失败")
	}
	instance.entityMu.Lock()
	axolotl.AxolotlVariant = 1
	instance.entityMu.Unlock()
	buffer.Reset()
	instance.applyAxolotlBucketState(axolotl, axolotlVariantBlue, 0)
	want := protocol.EncodeEntityMetadataVarInt(axolotl.ID,
		protocol.EntityMetadataAxolotlVariantIndex, axolotlVariantBlue)
	if !bytes.Contains(buffer.Bytes(), want) {
		t.Fatalf("变体变化未广播元数据包 %x，输出 %x", want, buffer.Bytes())
	}
}
