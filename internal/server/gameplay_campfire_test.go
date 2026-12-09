//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 营火基础烹饪测试（功能范围见 campfire.go 顶部说明）：
// 4 个食物槽、右键放入/取出、点燃时每槽并行按营火配方（600 tick）烹饪、
// 水桶/铲子熄灭并掉落内容、非食物拒绝，以及方块实体随区块存档持久化。

// campfireTestSpec 是营火测试的服务端与临时世界目录。
type campfireTestSpec struct {
	server   *Server
	player   *session
	worldDir string
}

// newCampfireTestSpec 启动服务端并返回一个不接入网络的会话
// （可直接调用方块交互入口）。
func newCampfireTestSpec(t *testing.T) campfireTestSpec {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { instance.closeWorlds() })
	return campfireTestSpec{
		server:   instance,
		player:   &session{server: instance, name: "Cook", writer: io.Discard},
		worldDir: cfg.WorldDir,
	}
}

// placeCampfireAtNearSpawn 在出生点附近放置一个默认状态的营火（lit=true）。
func placeCampfireAtNearSpawn(t *testing.T, spec campfireTestSpec) (int, int, int) {
	t.Helper()
	x, y, z := buildSpotNearSpawn(t, spec.server)
	state := placeBlockAt(t, spec.server, x, y, z, campfireBlockName)
	if !campfireLitOf(state) {
		t.Fatalf("营火默认状态 %d 应为点燃", state)
	}
	return x, y, z
}

// holdCampfireItem 把物品放到玩家主手槽位（快捷栏 0）。
func holdCampfireItem(spec campfireTestSpec, stack item.Stack) {
	spec.player.inventory.Set(spec.player.selectedHotbarSlot(), stack)
}

// useCampfire 以主手物品右键营火（调用方块交互入口使用的同一函数）。
func useCampfire(spec campfireTestSpec, x, y, z int) bool {
	w := spec.server.testWorld()
	return spec.server.tryCampfireUse(spec.player, w, protocol.UseItemOn{X: x, Y: y, Z: z}, w.BlockAt(x, y, z))
}

// campfireItemID 解析物品 ID，缺失时终止测试。
func campfireItemID(t *testing.T, name string) int32 {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("缺少物品 %s：%v", name, err)
	}
	return id
}

// campfireSnapshot 是营火运行时状态的一份副本（避免直接读未加锁字段）。
type campfireSnapshot struct {
	slots    [campfireFoodSlots]item.Stack
	progress [campfireFoodSlots]int32
	total    [campfireFoodSlots]int32
	lit      bool
}

func snapshotCampfire(state *campfireState) campfireSnapshot {
	state.mu.Lock()
	defer state.mu.Unlock()
	return campfireSnapshot{slots: state.slots, progress: state.progress, total: state.total, lit: state.lit}
}

// campfireStateAt 返回（必要时注册）指定位置的营火运行时状态。
func campfireStateAt(t *testing.T, spec campfireTestSpec, x, y, z int) *campfireState {
	t.Helper()
	state := spec.server.registerCampfire(world.DimensionOverworld, x, y, z)
	if state == nil {
		t.Fatalf("营火状态注册失败 (%d, %d, %d)", x, y, z)
	}
	return state
}

// campfireDroppedItems 返回世界中全部掉落物的堆栈快照。
func campfireDroppedItems(spec campfireTestSpec) []item.Stack {
	spec.server.entityMu.Lock()
	defer spec.server.entityMu.Unlock()
	stacks := make([]item.Stack, 0, len(spec.server.items))
	for _, entity := range spec.server.items {
		stacks = append(stacks, entity.Stack)
	}
	return stacks
}

// TestCampfirePlacesCooksAndTakesFood 覆盖主流程：放入食物 → 点燃时每 tick
// 推进进度（600 tick 烤熟）→ 烤熟后产物弹出并清空槽位 → 空手取出未烤熟食物。
func TestCampfirePlacesCooksAndTakesFood(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z := placeCampfireAtNearSpawn(t, spec)
	beef := campfireItemID(t, "minecraft:beef")
	cookedBeef := campfireItemID(t, "minecraft:cooked_beef")

	holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 3})
	if !useCampfire(spec, x, y, z) {
		t.Fatal("手持生牛肉右键营火应放入食物")
	}
	state := campfireStateAt(t, spec, x, y, z)
	snapshot := snapshotCampfire(state)
	if snapshot.slots[0].ItemID != beef || snapshot.slots[0].Count != 1 {
		t.Fatalf("槽位 0 = %+v，应为 1 个生牛肉", snapshot.slots[0])
	}
	if snapshot.total[0] != campfireFallbackCookTicks || snapshot.progress[0] != 0 {
		t.Fatalf("放入后进度 %d/%d，应为 0/%d", snapshot.progress[0], snapshot.total[0], campfireFallbackCookTicks)
	}
	if held := spec.player.inventory.Get(spec.player.selectedHotbarSlot()); held.Count != 2 {
		t.Fatalf("放入后手上剩余 %+v，应为 2 个", held)
	}

	// 服务端 Tick 必须驱动营火（entity.go 的方块实体段调用 tickCampfires）。
	spec.server.tick()
	if snapshot = snapshotCampfire(state); snapshot.progress[0] != 1 {
		t.Fatalf("单次 Tick 后进度 = %d，应为 1", snapshot.progress[0])
	}
	// 累计到 600 tick 前不得烤熟。
	for i := 1; i < campfireFallbackCookTicks-1; i++ {
		spec.server.tickCampfires()
	}
	snapshot = snapshotCampfire(state)
	if snapshot.slots[0].IsEmpty() {
		t.Fatalf("%d tick 时不应烤熟", campfireFallbackCookTicks-1)
	}
	if snapshot.progress[0] != campfireFallbackCookTicks-1 {
		t.Fatalf("进度 = %d，应为 %d", snapshot.progress[0], campfireFallbackCookTicks-1)
	}
	// 第 600 tick 烤熟：槽位清空、产物作为掉落物弹出。
	spec.server.tickCampfires()
	snapshot = snapshotCampfire(state)
	if !snapshot.slots[0].IsEmpty() || snapshot.progress[0] != 0 || snapshot.total[0] != 0 {
		t.Fatalf("烤熟后槽位 = %+v（进度 %d/%d），应清空并归零", snapshot.slots[0], snapshot.progress[0], snapshot.total[0])
	}
	drops := campfireDroppedItems(spec)
	if len(drops) != 1 || drops[0].ItemID != cookedBeef || drops[0].Count != 1 {
		t.Fatalf("烤熟掉落物 = %+v，应为 1 个熟牛肉", drops)
	}

	// 空手取出：放入后推进 100 tick，再取回未烤熟的食物（进度归零）。
	holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 1})
	if !useCampfire(spec, x, y, z) {
		t.Fatal("第二次放入失败")
	}
	for i := 0; i < 100; i++ {
		spec.server.tickCampfires()
	}
	if snapshot = snapshotCampfire(state); snapshot.progress[0] != 100 {
		t.Fatalf("取出前进度 = %d，应为 100", snapshot.progress[0])
	}
	holdCampfireItem(spec, item.Empty())
	if !useCampfire(spec, x, y, z) {
		t.Fatal("空手右键营火应取回食物")
	}
	snapshot = snapshotCampfire(state)
	if !snapshot.slots[0].IsEmpty() || snapshot.progress[0] != 0 {
		t.Fatalf("取出后槽位 = %+v（进度 %d），应清空并归零", snapshot.slots[0], snapshot.progress[0])
	}
	if held := spec.player.inventory.Get(spec.player.selectedHotbarSlot()); held.ItemID != beef || held.Count != 1 {
		t.Fatalf("取回后手上 = %+v，应为 1 个生牛肉", held)
	}
}

// TestCampfireFourSlotsCookInParallel 覆盖 4 个食物槽：4 个槽位各放一份食物、
// 第 5 份被拒绝（不消耗），点燃时 4 个槽位并行烹饪并在同一 tick 全部烤熟。
func TestCampfireFourSlotsCookInParallel(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z := placeCampfireAtNearSpawn(t, spec)
	rawNames := [campfireFoodSlots]string{"minecraft:beef", "minecraft:porkchop", "minecraft:chicken", "minecraft:cod"}
	cookedNames := [campfireFoodSlots]string{"minecraft:cooked_beef", "minecraft:cooked_porkchop", "minecraft:cooked_chicken", "minecraft:cooked_cod"}
	for i, name := range rawNames {
		holdCampfireItem(spec, item.Stack{ItemID: campfireItemID(t, name), Count: 1})
		if !useCampfire(spec, x, y, z) {
			t.Fatalf("第 %d 份食物放入失败", i+1)
		}
	}
	state := campfireStateAt(t, spec, x, y, z)
	snapshot := snapshotCampfire(state)
	for i := range snapshot.slots {
		if snapshot.slots[i].ItemID != campfireItemID(t, rawNames[i]) {
			t.Fatalf("槽位 %d = %+v，应为 %s", i, snapshot.slots[i], rawNames[i])
		}
	}
	// 第 5 份食物：4 槽已满，交互被消费但不消耗物品。
	mutton := campfireItemID(t, "minecraft:mutton")
	holdCampfireItem(spec, item.Stack{ItemID: mutton, Count: 2})
	if !useCampfire(spec, x, y, z) {
		t.Fatal("槽位已满时右键营火仍应消费交互")
	}
	if held := spec.player.inventory.Get(spec.player.selectedHotbarSlot()); held.Count != 2 {
		t.Fatalf("槽位已满时不应消耗食物，手上 = %+v", held)
	}
	snapshot = snapshotCampfire(state)
	for i := range snapshot.slots {
		if snapshot.slots[i].ItemID != campfireItemID(t, rawNames[i]) {
			t.Fatalf("槽位 %d 被第 5 份食物改动：%+v", i, snapshot.slots[i])
		}
	}

	// 4 个槽位并行烹饪：600 tick 后同时烤熟。
	for i := 0; i < campfireFallbackCookTicks; i++ {
		spec.server.tickCampfires()
	}
	snapshot = snapshotCampfire(state)
	for i := range snapshot.slots {
		if !snapshot.slots[i].IsEmpty() {
			t.Fatalf("槽位 %d 在 %d tick 后仍未烤熟：%+v", i, campfireFallbackCookTicks, snapshot.slots[i])
		}
	}
	drops := campfireDroppedItems(spec)
	if len(drops) != campfireFoodSlots {
		t.Fatalf("掉落物数量 = %d，应为 %d：%+v", len(drops), campfireFoodSlots, drops)
	}
	got := make(map[int32]int32, len(drops))
	for _, drop := range drops {
		got[drop.ItemID] += drop.Count
	}
	for _, name := range cookedNames {
		if id := campfireItemID(t, name); got[id] != 1 {
			t.Fatalf("掉落物缺少 %s（got=%v）", name, got)
		}
	}
}

// TestCampfireExtinguishDropsContents 覆盖熄灭：水桶与铲子都能熄灭点燃的营火，
// 熄灭后内容物掉落到世界中、方块状态 lit 变为 false，且之后不再推进烹饪。
func TestCampfireExtinguishDropsContents(t *testing.T) {
	cases := []struct {
		name      string
		held      string
		waterSeal bool
	}{
		{name: "水桶", held: "minecraft:water_bucket", waterSeal: true},
		{name: "铁铲", held: "minecraft:iron_shovel"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := newCampfireTestSpec(t)
			x, y, z := placeCampfireAtNearSpawn(t, spec)
			beef := campfireItemID(t, "minecraft:beef")

			holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 1})
			if !useCampfire(spec, x, y, z) {
				t.Fatal("放入食物失败")
			}
			state := campfireStateAt(t, spec, x, y, z)
			for i := 0; i < 120; i++ {
				spec.server.tickCampfires()
			}

			holdCampfireItem(spec, item.Stack{ItemID: campfireItemID(t, tc.held), Count: 1})
			if !useCampfire(spec, x, y, z) {
				t.Fatalf("手持 %s 右键应熄灭营火", tc.held)
			}
			if campfireLitOf(spec.server.testWorld().BlockAt(x, y, z)) {
				t.Fatal("熄灭后方块状态 lit 应为 false")
			}
			snapshot := snapshotCampfire(state)
			if snapshot.lit {
				t.Fatal("熄灭后运行时状态 lit 应为 false")
			}
			if !snapshot.slots[0].IsEmpty() || snapshot.progress[0] != 0 {
				t.Fatalf("熄灭后槽位 = %+v（进度 %d），应清空并归零", snapshot.slots[0], snapshot.progress[0])
			}
			drops := campfireDroppedItems(spec)
			if len(drops) != 1 || drops[0].ItemID != beef || drops[0].Count != 1 {
				t.Fatalf("熄灭掉落物 = %+v，应为 1 个生牛肉", drops)
			}
			// 水桶变为空桶（近似原版）；铲子保持原样。
			held := spec.player.inventory.Get(spec.player.selectedHotbarSlot())
			wantHeld := campfireItemID(t, tc.held)
			if tc.waterSeal {
				wantHeld = campfireItemID(t, "minecraft:bucket")
			}
			if held.ItemID != wantHeld {
				t.Fatalf("熄灭后手上 = %+v，应为 %s", held, tc.held)
			}

			// 熄灭后不再烹饪：继续 tick 不掉落新物品、进度保持 0。
			holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 1})
			if !useCampfire(spec, x, y, z) {
				t.Fatal("熄灭后仍应能放入食物（交互仍有效）")
			}
			snapshot = snapshotCampfire(state)
			if snapshot.slots[0].ItemID != beef {
				t.Fatalf("熄灭后放入失败：槽位 0 = %+v", snapshot.slots[0])
			}
			for i := 0; i < 200; i++ {
				spec.server.tickCampfires()
			}
			if snapshot = snapshotCampfire(state); snapshot.progress[0] != 0 {
				t.Fatalf("熄灭状态下进度 = %d，应为 0", snapshot.progress[0])
			}
			if drops := campfireDroppedItems(spec); len(drops) != 1 {
				t.Fatalf("熄灭状态下不应再掉落物品：%+v", drops)
			}
		})
	}
}

// TestCampfireRejectsNonFood 覆盖非食物拒绝：不可烤物品不消耗、不放入，
// 且交互未被消费（继续走放置流程）；熔炉配方物品（铁矿）不属于营火配方。
func TestCampfireRejectsNonFood(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z := placeCampfireAtNearSpawn(t, spec)
	state := campfireStateAt(t, spec, x, y, z)
	for _, name := range []string{"minecraft:stick", "minecraft:iron_ore", "minecraft:cobblestone"} {
		holdCampfireItem(spec, item.Stack{ItemID: campfireItemID(t, name), Count: 1})
		if useCampfire(spec, x, y, z) {
			t.Fatalf("%s 不应被营火接受", name)
		}
		if held := spec.player.inventory.Get(spec.player.selectedHotbarSlot()); held.Count != 1 {
			t.Fatalf("%s 被误消耗：手上 = %+v", name, held)
		}
		snapshot := snapshotCampfire(state)
		for i := range snapshot.slots {
			if !snapshot.slots[i].IsEmpty() {
				t.Fatalf("%s 被误放入槽位 %d：%+v", name, i, snapshot.slots[i])
			}
		}
	}
}

// TestCampfireStatePersistsAcrossChunkReload 覆盖持久化：槽位与每槽烹饪进度
// 写入区块方块实体，卸载并重新从磁盘加载区块后继续烹饪。
func TestCampfireStatePersistsAcrossChunkReload(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z := placeCampfireAtNearSpawn(t, spec)
	beef := campfireItemID(t, "minecraft:beef")
	porkchop := campfireItemID(t, "minecraft:porkchop")

	holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 1})
	if !useCampfire(spec, x, y, z) {
		t.Fatal("放入生牛肉失败")
	}
	holdCampfireItem(spec, item.Stack{ItemID: porkchop, Count: 1})
	if !useCampfire(spec, x, y, z) {
		t.Fatal("放入生猪排失败")
	}
	const cooked = 250
	for i := 0; i < cooked; i++ {
		spec.server.tickCampfires()
	}

	// 先验证存档字节：直接从磁盘重新读取区块，方块实体应带槽位与进度。
	chunkX, chunkZ := x>>4, z>>4
	checkStoredCampfire := func() {
		t.Helper()
		stored, err := world.LoadChunk(spec.worldDir, chunkX, chunkZ)
		if err != nil {
			t.Fatalf("读取区块失败：%v", err)
		}
		entity, ok := stored.BlockEntityAt(x&15, y, z&15)
		if !ok {
			t.Fatal("磁盘中的区块缺少营火方块实体")
		}
		if entity.TypeID != campfireBlockEntityTypeID() {
			t.Fatalf("方块实体类型 = %d，应为营火 %d", entity.TypeID, campfireBlockEntityTypeID())
		}
		if len(entity.Items) != campfireFoodSlots {
			t.Fatalf("方块实体槽位数 = %d，应为 %d", len(entity.Items), campfireFoodSlots)
		}
		if entity.Items[0].ItemID != beef || entity.Items[1].ItemID != porkchop {
			t.Fatalf("存档槽位 = %+v, %+v，应为生牛肉/生猪排", entity.Items[0], entity.Items[1])
		}
		if entity.CampfireCookProgress[0] != cooked || entity.CampfireCookProgress[1] != cooked {
			t.Fatalf("存档进度 = %v，应为 %d", entity.CampfireCookProgress, cooked)
		}
		if entity.CampfireCookTotal[0] != campfireFallbackCookTicks {
			t.Fatalf("存档总时长 = %v，应为 %d", entity.CampfireCookTotal, campfireFallbackCookTicks)
		}
	}
	if err := spec.server.testWorld().Flush(); err != nil {
		t.Fatalf("保存世界失败：%v", err)
	}
	checkStoredCampfire()

	// 卸载全部区块（运行时状态随之丢弃），重新注册时应从存档恢复进度。
	if _, err := spec.server.testWorld().UnloadAll(); err != nil {
		t.Fatalf("卸载区块失败：%v", err)
	}
	spec.server.tickCampfires()
	spec.server.campfireMu.Lock()
	remaining := len(spec.server.campfires)
	spec.server.campfireMu.Unlock()
	if remaining != 0 {
		t.Fatalf("区块卸载后仍有 %d 个营火运行时状态", remaining)
	}
	// 区块需要重新从磁盘加载（BlockAt 触发加载）；加载前不得读运行时缓存。
	if state := spec.server.testWorld().BlockAt(x, y, z); !isCampfireState(state) {
		t.Fatalf("重载后方块不是营火：%d", state)
	}
	reloaded := campfireStateAt(t, spec, x, y, z)
	snapshot := snapshotCampfire(reloaded)
	if snapshot.slots[0].ItemID != beef || snapshot.slots[1].ItemID != porkchop {
		t.Fatalf("重载后槽位 = %+v, %+v，应为生牛肉/生猪排", snapshot.slots[0], snapshot.slots[1])
	}
	if snapshot.progress[0] != cooked || snapshot.progress[1] != cooked {
		t.Fatalf("重载后进度 = %v，应为 %d", snapshot.progress, cooked)
	}
	// 重载后继续烹饪到完成（共 600 tick）。
	for i := cooked; i < campfireFallbackCookTicks; i++ {
		spec.server.tickCampfires()
	}
	drops := campfireDroppedItems(spec)
	if len(drops) != 2 {
		t.Fatalf("重载后继续烹饪的掉落物 = %+v，应为 2 个", drops)
	}
	got := make(map[int32]int32, len(drops))
	for _, drop := range drops {
		got[drop.ItemID] += drop.Count
	}
	if got[campfireItemID(t, "minecraft:cooked_beef")] != 1 || got[campfireItemID(t, "minecraft:cooked_porkchop")] != 1 {
		t.Fatalf("熟食掉落 = %v，应为熟牛肉 + 熟猪排", got)
	}
}
