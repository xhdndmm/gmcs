//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 唱片机测试：
//   - 右键插入/弹出唱片的世界事件（1010 播放 / 1011 停止）、has_record 状态与
//     物品消耗（网络 e2e）；
//   - 空手/非唱片物品不改变唱片机；
//   - 比较器读取唱片对应 jukebox_song 的 comparator_output（边界 1/9/15 与空 0）；
//   - 唱片机不向朝向它的中继器发射信号；
//   - 唱片随区块持久化、破坏唱片机时掉出唱片。
//
// 客户端是否真的按世界事件 1010/1011 播放/停止音效不做验证（需要真实客户端）。

// jukeboxEmptyState 返回空唱片机（has_record=false）的方块状态。
func jukeboxEmptyState(t *testing.T) uint16 {
	t.Helper()
	state, ok := jukeboxState(false)
	if !ok {
		t.Fatal("缺少唱片机 has_record=false 状态")
	}
	return state
}

// jukeboxWithRecordState 返回有唱片（has_record=true）的唱片机方块状态。
func jukeboxWithRecordState(t *testing.T) uint16 {
	t.Helper()
	state, ok := jukeboxState(true)
	if !ok {
		t.Fatal("缺少唱片机 has_record=true 状态")
	}
	return state
}

// setJukeboxWithRecord 把坐标设为带指定唱片的唱片机（方块实体 + has_record）。
func setJukeboxWithRecord(t *testing.T, instance *Server, x, y, z int, discName string) {
	t.Helper()
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", jukeboxBlockName)
	if !ok {
		t.Fatal("缺少 minecraft:jukebox 方块实体类型")
	}
	entity := world.BlockEntity{
		TypeID: typeID,
		Items:  []world.ContainerItem{containerItemFromStack(testStack(t, discName, 1))},
	}
	if err := instance.testWorld().SetBlockEntity(x, y, z, entity); err != nil {
		t.Fatalf("SetBlockEntity 失败：%v", err)
	}
	if !instance.testWorld().SetBlock(x, y, z, jukeboxWithRecordState(t)) {
		t.Fatal("SetBlock 失败")
	}
}

// setJukeboxEmpty 把坐标设为空唱片机并清空方块实体。
func setJukeboxEmpty(t *testing.T, instance *Server, x, y, z int) {
	t.Helper()
	if err := instance.testWorld().RemoveBlockEntity(x, y, z); err != nil {
		t.Fatalf("RemoveBlockEntity 失败：%v", err)
	}
	if !instance.testWorld().SetBlock(x, y, z, jukeboxEmptyState(t)) {
		t.Fatal("SetBlock 失败")
	}
}

// jukeboxSongRegistryID 返回 jukebox_song 同步注册表 ID。
func jukeboxSongRegistryID(t *testing.T, song string) int32 {
	t.Helper()
	id, ok := registry.SyncEntryID("minecraft:jukebox_song", song)
	if !ok {
		t.Fatalf("缺少 jukebox_song 注册表项 %s", song)
	}
	return id
}

// assertJukeboxWorldEvent 校验 World Event 的 effectID 与 data。
func assertJukeboxWorldEvent(t *testing.T, payload []byte, wantEffect, wantData int32) {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) < offset+16 {
		t.Fatalf("世界事件包过短：% x", payload)
	}
	if effect := int32(binary.BigEndian.Uint32(payload[offset : offset+4])); effect != wantEffect {
		t.Fatalf("世界事件 = %d, want %d", effect, wantEffect)
	}
	if data := int32(binary.BigEndian.Uint32(payload[offset+12 : offset+16])); data != wantData {
		t.Fatalf("世界事件 data = %d, want %d", data, wantData)
	}
}

// jukeboxItems 返回实例当前全部掉落物的物品名。
func jukeboxItems(instance *Server) []string {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	names := make([]string, 0, len(instance.items))
	for _, drop := range instance.items {
		name, ok := registry.ItemName(drop.Stack.ItemID)
		if !ok {
			continue
		}
		names = append(names, name)
	}
	return names
}

// TestJukeboxInsertAndEject 验证右键插入/弹出唱片的主流程：
// 插入发送世界事件 1010（data = cat 的 jukebox_song ID）、has_record=true、
// 消耗 1 张唱片、唱片写进方块实体；空手右键弹出时发送 1011、has_record=false、
// 方块实体清空并掉出唱片。
func TestJukeboxInsertAndEject(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "JukeboxUser")
	defer conn.Close()

	w := instance.testWorld()
	x, y, z := chestPositions(t, instance)
	setJukeboxEmpty(t, instance, x, y, z)
	player := activeSession(t, instance, "JukeboxUser")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:music_disc_cat", 1))

	// 插入唱片。
	sendUseItemOn(t, conn, x, y, z, 1)
	event := expectPlayPacket(t, conn, protocol.PlayPacketIDWorldEvent)
	assertJukeboxWorldEvent(t, event, levelEventPlayJukeboxSong, jukeboxSongRegistryID(t, "minecraft:cat"))
	waitFor(t, func() bool { return w.BlockAt(x, y, z) == jukeboxWithRecordState(t) },
		"插入唱片后 has_record 应为 true")
	waitFor(t, func() bool { return player.inventory.Get(item.SlotHotbarStart).IsEmpty() },
		"生存模式插入唱片应消耗 1 张")
	discID, err := registry.ItemID("minecraft:music_disc_cat")
	if err != nil {
		t.Fatal(err)
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 1 || entity.Items[0].ItemID != discID || entity.Items[0].Count != 1 {
		t.Fatalf("方块实体应保存 1 张 cat 唱片：%+v", entity.Items)
	}

	// 空手右键弹出唱片。
	sendUseItemOn(t, conn, x, y, z, 1)
	event = expectPlayPacket(t, conn, protocol.PlayPacketIDWorldEvent)
	assertJukeboxWorldEvent(t, event, levelEventStopJukeboxSong, 0)
	waitFor(t, func() bool { return w.BlockAt(x, y, z) == jukeboxEmptyState(t) },
		"弹出唱片后 has_record 应为 false")
	waitFor(t, func() bool {
		entity, err := w.BlockEntityAt(x, y, z)
		return err == nil && len(entity.Items) == 0
	}, "弹出唱片后应清空方块实体")
	waitFor(t, func() bool {
		for _, name := range jukeboxItems(instance) {
			if name == "minecraft:music_disc_cat" {
				return true
			}
		}
		return false
	}, "弹出唱片应生成 cat 唱片掉落物")
}

// TestJukeboxEjectIgnoresHeldDisc 验证唱片机已有唱片时，手持另一张唱片右键
// 只弹出原唱片（原版 useItemOn 直接返回 TRY_WITH_EMPTY_HAND），不替换。
func TestJukeboxEjectIgnoresHeldDisc(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "JukeboxSwap")
	defer conn.Close()

	w := instance.testWorld()
	x, y, z := chestPositions(t, instance)
	setJukeboxWithRecord(t, instance, x, y, z, "minecraft:music_disc_cat")
	player := activeSession(t, instance, "JukeboxSwap")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:music_disc_5", 1))

	if !instance.tryUseJukebox(player, w, world.DimensionOverworld,
		protocol.UseItemOn{X: x, Y: y, Z: z}, jukeboxWithRecordState(t)) {
		t.Fatal("已有唱片时右键应由唱片机处理")
	}
	if got := w.BlockAt(x, y, z); got != jukeboxEmptyState(t) {
		t.Fatalf("弹出后 has_record 应为 false，得到状态 %d", got)
	}
	if entity, err := w.BlockEntityAt(x, y, z); err != nil || len(entity.Items) != 0 {
		t.Fatalf("弹出后应清空方块实体：%+v（err=%v）", entity.Items, err)
	}
	if got := player.inventory.Get(item.SlotHotbarStart); got.Count != 1 {
		t.Fatalf("弹出不应消耗手持唱片：%+v", got)
	}
	if got := jukeboxItems(instance); len(got) != 1 || got[0] != "minecraft:music_disc_cat" {
		t.Fatalf("掉落的应是原唱片 cat：%v", got)
	}
}

// TestJukeboxEmptyHandAndNonDiscIgnored 验证空手与手持非唱片物品右键空唱片机
// 不会被唱片机处理（保持空唱片机，交给后续物品使用/放置流程）。
func TestJukeboxEmptyHandAndNonDiscIgnored(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "JukeboxEmpty")
	defer conn.Close()

	w := instance.testWorld()
	x, y, z := chestPositions(t, instance)
	setJukeboxEmpty(t, instance, x, y, z)
	player := activeSession(t, instance, "JukeboxEmpty")
	use := protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}

	player.inventory.Set(item.SlotHotbarStart, item.Empty())
	if instance.tryUseJukebox(player, w, world.DimensionOverworld, use, w.BlockAt(x, y, z)) {
		t.Fatal("空手右键空唱片机不应被处理")
	}
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:stone", 1))
	if instance.tryUseJukebox(player, w, world.DimensionOverworld, use, w.BlockAt(x, y, z)) {
		t.Fatal("手持非唱片物品右键空唱片机不应被处理")
	}
	if got := w.BlockAt(x, y, z); got != jukeboxEmptyState(t) {
		t.Fatalf("空唱片机状态不应改变，得到 %d", got)
	}
	if entity, err := w.BlockEntityAt(x, y, z); err != nil || len(entity.Items) != 0 {
		t.Fatalf("空唱片机不应有方块实体内容：%+v（err=%v）", entity.Items, err)
	}
	if got := jukeboxItems(instance); len(got) != 0 {
		t.Fatalf("不应产生掉落物：%v", got)
	}
}

// TestJukeboxComparatorOutput 验证比较器读取唱片机的模拟输出：
// 唱片对应 jukebox_song 的 comparator_output（边界 13→1、strad→9、5→15），
// 空唱片机输出 0。
func TestJukeboxComparatorOutput(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "JukeboxCmp")

	w := instance.testWorld()
	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	clearRedstoneArea(instance, baseX, y, baseZ, 1, 0, 0)
	placeState(t, instance, baseX, y, baseZ, comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
	comparatorPos := [3]int{baseX, y, baseZ}
	jukeboxX := baseX + 1

	cases := []struct {
		disc string
		want int
	}{
		{"minecraft:music_disc_13", 1},
		{"minecraft:music_disc_strad", 9},
		{"minecraft:music_disc_5", 15},
	}
	for _, tc := range cases {
		setJukeboxWithRecord(t, instance, jukeboxX, y, baseZ, tc.disc)
		state := w.BlockAt(baseX, y, baseZ)
		if got := instance.comparatorOutputSignal(w, comparatorPos, state); got != tc.want {
			t.Fatalf("%s 的比较器输出 = %d, want %d", tc.disc, got, tc.want)
		}
	}

	setJukeboxEmpty(t, instance, jukeboxX, y, baseZ)
	if got := instance.comparatorOutputSignal(w, comparatorPos, w.BlockAt(baseX, y, baseZ)); got != 0 {
		t.Fatalf("空唱片机的比较器输出 = %d, want 0", got)
	}
}

// TestJukeboxDoesNotPowerRepeater 验证唱片机不发射红石信号：
// 背面朝唱片机的中继器输入为 0，且不会因此上电（原版唱片机只有模拟输出）。
func TestJukeboxDoesNotPowerRepeater(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "JukeboxRepeater")

	w := instance.testWorld()
	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	clearRedstoneArea(instance, baseX, y, baseZ, 1, 0, 0)
	placeRepeater(t, instance, baseX, y, baseZ, "east", "1")
	setJukeboxWithRecord(t, instance, baseX+1, y, baseZ, "minecraft:music_disc_5")

	if got := instance.diodeInputPower(w, [3]int{baseX, y, baseZ}, "east"); got != 0 {
		t.Fatalf("朝向唱片机的中继器输入 = %d, want 0", got)
	}
	instance.updateRedstoneAround(world.DimensionOverworld, baseX+1, y, baseZ)
	for i := 0; i < 4; i++ {
		instance.tick()
	}
	if _, props := blockProps(t, instance, baseX, y, baseZ); props["powered"] != "false" {
		t.Fatalf("唱片机不应点亮中继器：powered=%q", props["powered"])
	}
}

// TestJukeboxRecordPersistsAcrossUnload 验证唱片保存在方块实体中并随区块
// 写盘/加载（UnloadAll 会先保存脏区块，再按需从磁盘加载）。
func TestJukeboxRecordPersistsAcrossUnload(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "JukeboxSave")
	defer conn.Close()

	w := instance.testWorld()
	x, y, z := chestPositions(t, instance)
	setJukeboxEmpty(t, instance, x, y, z)
	player := activeSession(t, instance, "JukeboxSave")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:music_disc_stal", 1))
	if !instance.tryUseJukebox(player, w, world.DimensionOverworld,
		protocol.UseItemOn{X: x, Y: y, Z: z}, jukeboxEmptyState(t)) {
		t.Fatal("插入唱片应被处理")
	}

	if _, err := w.UnloadAll(); err != nil {
		t.Fatalf("UnloadAll 失败：%v", err)
	}
	discID, err := registry.ItemID("minecraft:music_disc_stal")
	if err != nil {
		t.Fatal(err)
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 1 || entity.Items[0].ItemID != discID {
		t.Fatalf("重新加载后唱片丢失：%+v", entity.Items)
	}
	if got := w.BlockAt(x, y, z); got != jukeboxWithRecordState(t) {
		t.Fatalf("重新加载后 has_record 应为 true，得到状态 %d", got)
	}
}

// TestJukeboxBreakDropsRecord 验证破坏唱片机时掉出唱片并删除方块实体。
func TestJukeboxBreakDropsRecord(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "JukeboxBreak")
	defer conn.Close()

	w := instance.testWorld()
	x, y, z := chestPositions(t, instance)
	setJukeboxWithRecord(t, instance, x, y, z, "minecraft:music_disc_ward")
	player := activeSession(t, instance, "JukeboxBreak")

	instance.playerBreakHooks(player, world.DimensionOverworld, w, x, y, z, jukeboxWithRecordState(t))
	if entity, err := w.BlockEntityAt(x, y, z); err != nil || len(entity.Items) != 0 {
		t.Fatalf("破坏后应删除方块实体：%+v（err=%v）", entity.Items, err)
	}
	if got := jukeboxItems(instance); len(got) != 1 || got[0] != "minecraft:music_disc_ward" {
		t.Fatalf("破坏唱片机应掉出 ward 唱片：%v", got)
	}
}
