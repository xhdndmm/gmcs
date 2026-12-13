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

// f25PaintingTestServer 创建一台带测试世界的服务器；画测试只需要主世界。
func f25PaintingTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if gameWorld := instance.worldFor(world.DimensionOverworld); gameWorld != nil {
			_ = gameWorld.Close()
		}
	})
	return instance
}

// f25PaintingTestPlayer 创建只写内存缓冲的已加入玩家。
func f25PaintingTestPlayer(instance *Server, dim world.Dimension, x, y, z float64) (*session, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	player := &session{writer: buf, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: dim, x: x, y: y, z: z})
	return player, buf
}

// f25PaintingReadPackets 解码缓冲区中已写出的全部数据包。
func f25PaintingReadPackets(t *testing.T, buf *bytes.Buffer) [][]byte {
	t.Helper()
	var packets [][]byte
	for {
		packet, err := protocol.ReadPacketWithCompression(buf, compressionThreshold)
		if err != nil {
			return packets
		}
		packets = append(packets, packet)
	}
}

// f25PaintingVariantID 返回画变体注册表 ID。
func f25PaintingVariantID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.SyncEntryID("minecraft:painting_variant", name)
	if !ok {
		t.Fatalf("缺少画变体 %s", name)
	}
	return id
}

// f25PaintingInsert 把画放入实体表。
func f25PaintingInsert(instance *Server, p *paintingEntity) {
	instance.entityMu.Lock()
	if instance.paintings == nil {
		instance.paintings = make(map[int32]*paintingEntity)
	}
	instance.paintings[p.ID] = p
	instance.entityMu.Unlock()
}

// f25PaintingItemCount 返回掉落物数量。
func f25PaintingItemCount(instance *Server) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return len(instance.items)
}

// f25PaintingClearWall 清空锚点与支撑墙附近的所有方块。
func f25PaintingClearWall(t *testing.T, w *world.World, x, y, z int, direction byte, radius int) {
	t.Helper()
	normal := blockFaceOffsets[direction]
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				w.SetBlock(x+dx, y+dy, z+dz, world.AirBlock)
				w.SetBlock(x+dx-normal[0], y+dy, z+dz-normal[2], world.AirBlock)
			}
		}
	}
}

// f25PaintingBuildSupport 为指定宽高铺设整块支撑墙，并清空画占位空气格。
func f25PaintingBuildSupport(t *testing.T, w *world.World, x, y, z int, direction byte, width, height int) {
	t.Helper()
	footprint, ok := paintingFootprintAt(x, y, z, direction, width, height)
	if !ok {
		t.Fatalf("无法计算 %dx%d 画占位", width, height)
	}
	normal := blockFaceOffsets[direction]
	for by := footprint.y1; by <= footprint.y2; by++ {
		for bx := footprint.x1; bx <= footprint.x2; bx++ {
			for bz := footprint.z1; bz <= footprint.z2; bz++ {
				w.SetBlock(bx, by, bz, world.AirBlock)
				w.SetBlock(bx-normal[0], by, bz-normal[2], world.StoneBlock)
			}
		}
	}
}

// f25PaintingOne 返回实体表中唯一的画。
func f25PaintingOne(t *testing.T, instance *Server) *paintingEntity {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if len(instance.paintings) != 1 {
		t.Fatalf("paintings = %d, want 1", len(instance.paintings))
	}
	for _, p := range instance.paintings {
		return p
	}
	return nil
}

// TestF25PaintingPlaceableAndFullRectangle 验证变体选择只使用
// painting_variant#placeable 标签，并按完整矩形（而非一行一列）检查空间。
func TestF25PaintingPlaceableAndFullRectangle(t *testing.T) {
	instance := f25PaintingTestServer(t)
	w := instance.testWorld()
	x, y, z := 12, 72, 12

	// 2×2 空间：最大可容纳面积为 4，但 earth/fire/water/wind 不在
	// placeable 标签中，不能被选中。
	f25PaintingClearWall(t, w, x, y, z, 3, 6)
	f25PaintingBuildSupport(t, w, x, y, z, 3, 2, 2)
	if width, height := paintingWallSpace(w, x, y, z, 3); width != 2 || height != 2 {
		t.Fatalf("2×2 墙面空间 = %dx%d, want 2x2", width, height)
	}
	placeable := make(map[int32]bool)
	for _, id := range registry.SyncTagEntries("minecraft:painting_variant", "minecraft:placeable") {
		placeable[id] = true
	}
	if len(placeable) == 0 {
		t.Fatal("painting_variant#placeable 标签为空")
	}
	excluded := map[string]bool{
		"minecraft:earth": true, "minecraft:fire": true,
		"minecraft:water": true, "minecraft:wind": true,
	}
	names := registry.SyncEntryNames("minecraft:painting_variant")
	for i := 0; i < 64; i++ {
		variant, ok := instance.choosePaintingVariant(w, x, y, z, 3)
		if !ok {
			t.Fatal("2×2 墙面没有选出画")
		}
		if !placeable[variant] {
			t.Fatalf("选中了非 placeable 变体 %d（%s）", variant, names[variant])
		}
		name := names[variant]
		if excluded[name] {
			t.Fatalf("选中了不可放置变体 %s", name)
		}
		width, height, ok := paintingVariantDimensions(variant)
		if !ok || width*height != 4 {
			t.Fatalf("2×2 墙面选中的变体尺寸 = %dx%d, want 4 面积", width, height)
		}
	}

	// 3×3 支撑墙内的对角格放置石头：旧实现只扫描一行一列，会把 3×3
	// 误判为可用；完整矩形检查必须拒绝任何包含该格的变体。
	f25PaintingClearWall(t, w, x, y, z, 3, 6)
	f25PaintingBuildSupport(t, w, x, y, z, 3, 3, 3)
	if !w.SetBlock(x+1, y+1, z, world.StoneBlock) {
		t.Fatal("放置对角阻挡方块失败")
	}
	threeByThree := f25PaintingVariantID(t, "minecraft:bouquet")
	probe := &paintingEntity{
		X: float64(x) + 0.5, Y: float64(y) + 0.5, Z: float64(z) + 0.5,
		Direction: 3, Variant: threeByThree,
	}
	if paintingSpaceValid(w, probe, true) {
		t.Fatal("3×3 画忽略了内部阻挡方块")
	}
	for i := 0; i < 32; i++ {
		variant, ok := instance.choosePaintingVariant(w, x, y, z, 3)
		if !ok {
			t.Fatal("对角阻挡后没有选出更小的画")
		}
		width, height, ok := paintingVariantDimensions(variant)
		if !ok || width*height >= 4 {
			t.Fatalf("对角阻挡后仍选中 %dx%d 画", width, height)
		}
	}
}

// TestF25PaintingMultiBlockBoundsAndSupportLoss 验证多格画的碰撞盒中心、
// 完整支撑墙，以及支撑或占位被破坏后的移除与掉落。
func TestF25PaintingMultiBlockBoundsAndSupportLoss(t *testing.T) {
	instance := f25PaintingTestServer(t)
	w := instance.testWorld()
	x, y, z := 24, 76, 24
	direction := byte(3) // south
	variant := f25PaintingVariantID(t, "minecraft:burning_skull")
	f25PaintingClearWall(t, w, x, y, z, direction, 8)
	f25PaintingBuildSupport(t, w, x, y, z, direction, 4, 4)

	p := &paintingEntity{
		ID: 41, Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(y) + 0.5, Z: float64(z) + 0.5,
		Direction: direction, Variant: variant,
	}
	box, ok := paintingBounds(p)
	if !ok {
		t.Fatal("无法计算 4×4 画碰撞盒")
	}
	if box.MinX != float64(x-1) || box.MaxX != float64(x+3) ||
		box.MinY != float64(y-1) || box.MaxY != float64(y+3) ||
		box.MinZ != float64(z) || box.MaxZ != float64(z)+1.0/16 {
		t.Fatalf("4×4 画碰撞盒 = %+v", box)
	}
	cx, cy, cz := paintingCenter(p)
	if cx != float64(x+1) || cy != float64(y+1) || cz != float64(z)+0.03125 {
		t.Fatalf("4×4 画中心 = (%.5f,%.5f,%.5f)", cx, cy, cz)
	}
	if !paintingSpaceValid(w, p, true) {
		t.Fatal("完整支撑墙上的 4×4 画被判为无支撑")
	}

	f25PaintingInsert(instance, p)
	if !w.SetBlock(x+1, y, z-1, world.AirBlock) {
		t.Fatal("移除支撑方块失败")
	}
	before := f25PaintingItemCount(instance)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x+1, y, z-1, int32(world.AirBlock))
	instance.entityMu.Lock()
	remaining := len(instance.paintings)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("支撑移除后 paintings = %d, want 0", remaining)
	}
	if after := f25PaintingItemCount(instance); after != before+1 {
		t.Fatalf("支撑移除掉落 = %d, want %d", after-before, 1)
	}

	// 恢复支撑后，把方块放进画占位同样应触发移除。
	if !w.SetBlock(x+1, y, z-1, world.StoneBlock) {
		t.Fatal("恢复支撑方块失败")
	}
	if !paintingSpaceValid(w, p, true) {
		t.Fatal("恢复支撑后画仍被判为无支撑")
	}
	f25PaintingInsert(instance, p)
	if !w.SetBlock(x+1, y+1, z, world.StoneBlock) {
		t.Fatal("在画占位放置方块失败")
	}
	before = f25PaintingItemCount(instance)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x+1, y+1, z, int32(world.StoneBlock))
	instance.entityMu.Lock()
	remaining = len(instance.paintings)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("占位被占后 paintings = %d, want 0", remaining)
	}
	if after := f25PaintingItemCount(instance); after != before+1 {
		t.Fatalf("占位被占掉落 = %d, want %d", after-before, 1)
	}
}

// TestF25PaintingAttackDropRules 验证攻击画的掉落、创造模式无掉落以及
// doEntityDrops=false 时不掉落且不播放破碎音效。
func TestF25PaintingAttackDropRules(t *testing.T) {
	instance := f25PaintingTestServer(t)
	player, buf := f25PaintingTestPlayer(instance, world.DimensionOverworld, 32.5, 70, 32.5)
	players := []*session{player}
	instance.playersSnap.Store(&players)
	variant := f25PaintingVariantID(t, "minecraft:alban")
	f25PaintingMake := func(id int32) *paintingEntity {
		return &paintingEntity{
			ID: id, Dim: world.DimensionOverworld,
			X: 32.5, Y: 70.5, Z: 32.5, Direction: 3, Variant: variant,
		}
	}

	p := f25PaintingMake(51)
	f25PaintingInsert(instance, p)
	before := f25PaintingItemCount(instance)
	if !instance.tryAttackPainting(player, p.ID) {
		t.Fatal("生存模式攻击画失败")
	}
	if after := f25PaintingItemCount(instance); after != before+1 {
		t.Fatalf("生存模式画掉落 = %d, want 1", after-before)
	}
	_, cy, cz := paintingCenter(p)
	sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.painting.break")
	if !ok {
		t.Fatal("缺少画破碎音效")
	}
	wantBreak := protocol.EncodeSoundEffect(sound, protocol.SoundCategoryNeutral, 32.5, cy, cz, 1, 1, 0)
	foundBreak := false
	for _, packet := range f25PaintingReadPackets(t, buf) {
		if bytes.Equal(packet, wantBreak) {
			foundBreak = true
		}
	}
	if !foundBreak {
		t.Fatal("攻击画未播放破碎音效")
	}

	player.setGameMode(uint8(config.GameModeCreative))
	p = f25PaintingMake(52)
	f25PaintingInsert(instance, p)
	before = f25PaintingItemCount(instance)
	buf.Reset()
	if !instance.tryAttackPainting(player, p.ID) {
		t.Fatal("创造模式攻击画失败")
	}
	if after := f25PaintingItemCount(instance); after != before {
		t.Fatalf("创造模式掉落了 %d 个画物品", after-before)
	}
	foundBreak = false
	for _, packet := range f25PaintingReadPackets(t, buf) {
		if bytes.Equal(packet, wantBreak) {
			foundBreak = true
		}
	}
	if !foundBreak {
		t.Fatal("创造模式破坏画应播放音效但不掉落")
	}

	player.setGameMode(uint8(config.GameModeSurvival))
	instance.rules.doEntityDrops.Store(false)
	p = f25PaintingMake(53)
	f25PaintingInsert(instance, p)
	before = f25PaintingItemCount(instance)
	buf.Reset()
	if !instance.tryAttackPainting(player, p.ID) {
		t.Fatal("doEntityDrops=false 攻击画失败")
	}
	if after := f25PaintingItemCount(instance); after != before {
		t.Fatalf("doEntityDrops=false 掉落了 %d 个画物品", after-before)
	}
	if packets := f25PaintingReadPackets(t, buf); len(packets) != 1 {
		t.Fatalf("doEntityDrops=false 广播 = %d 个包, want 仅删除包", len(packets))
	}
}

// TestF25PaintingSyncAndPersistence 验证 Add Entity 使用原版 block_pos 与
// 朝向对象数据、方向/变体元数据正确，并验证 entities.json 的锚点、方向
// 与变体往返。
func TestF25PaintingSyncAndPersistence(t *testing.T) {
	instance := &Server{paintingTypeID: 1}
	variant := f25PaintingVariantID(t, "minecraft:burning_skull")
	p := &paintingEntity{
		ID: 61, UUID: [16]byte{1, 2, 3}, Dim: world.DimensionOverworld,
		X: 10.5, Y: 64.5, Z: -3.5, Direction: 5, Variant: variant,
	}
	cx, cy, cz := paintingCenter(p)
	if cx != 10.03125 || cy != 65 || cz != -4 {
		t.Fatalf("EAST 4×4 画中心 = (%.5f,%.5f,%.5f)", cx, cy, cz)
	}
	packets := instance.paintingPackets(p)
	if len(packets) != 3 {
		t.Fatalf("paintingPackets = %d, want 3", len(packets))
	}
	// 原版画的 Add Entity 位置是 block_pos（锚点方块整数坐标），对象数据
	// 字段是朝向；不能使用通用 EncodeAddEntity 的 0 数据。
	wantAdd := protocol.EncodeAddEntity(p.ID, p.UUID, instance.paintingTypeID, 10, 64, -4, 0, 0, 0, 0, 0)
	wantAdd[len(wantAdd)-1] = p.Direction
	wantDirection := protocol.EncodeEntityMetadataDirection(p.ID,
		protocol.EntityMetadataHangingDirectionIndex, int32(p.Direction))
	wantVariant := protocol.EncodeEntityMetadataPaintingVariant(p.ID,
		protocol.EntityMetadataPaintingVariantIndex, p.Variant)
	if !bytes.Equal(packets[0], wantAdd) || !bytes.Equal(packets[1], wantDirection) ||
		!bytes.Equal(packets[2], wantVariant) {
		t.Fatal("画的同步包内容不匹配")
	}

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first := &Server{
		config: cfg, paintingTypeID: 1,
		paintings: map[int32]*paintingEntity{p.ID: p},
	}
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	second := &Server{config: cfg, paintingTypeID: 1}
	if err := second.loadEntitiesFor(world.DimensionOverworld); err != nil {
		t.Fatal(err)
	}
	restored := f25PaintingOne(t, second)
	if restored.X != p.X || restored.Y != p.Y || restored.Z != p.Z ||
		restored.Direction != p.Direction || restored.Variant != p.Variant ||
		restored.UUID != p.UUID {
		t.Fatalf("恢复的画 = %+v, want %+v", restored, p)
	}
}

// TestF25PaintingPlacementDirectionAndSound 验证四个水平朝向的放置位置、
// 音效、物品消耗，并拒绝垂直朝向。
func TestF25PaintingPlacementDirectionAndSound(t *testing.T) {
	instance := f25PaintingTestServer(t)
	w := instance.testWorld()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(spawnX)+10, int(spawnY)+6, int(spawnZ)+10
	player, buf := f25PaintingTestPlayer(instance, world.DimensionOverworld,
		float64(baseX)+2.5, float64(baseY), float64(baseZ)+2.5)
	players := []*session{player}
	instance.playersSnap.Store(&players)
	paintingItem, err := item.FromName("minecraft:painting", 1)
	if err != nil {
		t.Fatal(err)
	}
	sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.painting.place")
	if !ok {
		t.Fatal("缺少画放置音效")
	}

	for i, direction := range []byte{2, 3, 4, 5} {
		ax, az := baseX+i*12, baseZ
		f25PaintingClearWall(t, w, ax, baseY, az, direction, 4)
		f25PaintingBuildSupport(t, w, ax, baseY, az, direction, 1, 1)
		normal := blockFaceOffsets[direction]
		wallX, wallY, wallZ := ax-normal[0], baseY, az-normal[2]
		clicked := w.BlockAt(wallX, wallY, wallZ)
		player.inventory.Set(player.selectedHotbarSlot(), paintingItem)
		buf.Reset()
		if !instance.tryPlacePainting(player, w, player.dimensionID(), protocol.UseItemOn{
			X: wallX, Y: wallY, Z: wallZ, Direction: int32(direction),
		}, clicked) {
			t.Fatalf("朝向 %d 放置画失败", direction)
		}
		p := f25PaintingOne(t, instance)
		if p.Direction != direction {
			t.Fatalf("画朝向 = %d, want %d", p.Direction, direction)
		}
		if p.X != float64(ax)+0.5 || p.Y != float64(baseY)+0.5 || p.Z != float64(az)+0.5 {
			t.Fatalf("画锚点 = (%.1f,%.1f,%.1f)", p.X, p.Y, p.Z)
		}
		if !player.inventory.Get(player.selectedHotbarSlot()).IsEmpty() {
			t.Fatalf("朝向 %d 放置后画物品未消耗", direction)
		}
		cx, cy, cz := paintingCenter(p)
		wantSound := protocol.EncodeSoundEffect(sound, protocol.SoundCategoryNeutral, cx, cy, cz, 1, 1, 0)
		found := false
		for _, packet := range f25PaintingReadPackets(t, buf) {
			if bytes.Equal(packet, wantSound) {
				found = true
			}
		}
		if !found {
			t.Fatalf("朝向 %d 未播放放置音效", direction)
		}
		instance.entityMu.Lock()
		delete(instance.paintings, p.ID)
		instance.entityMu.Unlock()
	}

	// 垂直朝向（UP/DOWN）不能放置画，也不应消耗物品。
	player.inventory.Set(player.selectedHotbarSlot(), paintingItem)
	before := len(instance.paintings)
	if instance.tryPlacePainting(player, w, player.dimensionID(), protocol.UseItemOn{
		X: baseX, Y: baseY, Z: baseZ, Direction: 1,
	}, world.StoneBlock) {
		t.Fatal("垂直朝向放置画应失败")
	}
	if after := len(instance.paintings); after != before {
		t.Fatalf("垂直朝向改变了 paintings = %d, want %d", after, before)
	}
	if player.inventory.Get(player.selectedHotbarSlot()).IsEmpty() {
		t.Fatal("垂直朝向失败不应消耗画物品")
	}
}
