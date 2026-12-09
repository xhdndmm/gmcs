//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 灵魂营火（minecraft:soul_campfire）测试（功能范围见 campfire.go 顶部说明）：
// 灵魂沙/灵魂土基座（合成材料与放置基底）、放置即点燃、烹饪、熄灭与破坏掉落。
// 每个断言都与普通营火对照执行（两种方块共用同一套烹饪逻辑）。

// soulCampfireBaseNames 是灵魂营火的基座方块：原版配方以灵魂沙或灵魂土
// 作为合成格中心的基座材料。
var soulCampfireBaseNames = [...]string{"minecraft:soul_sand", "minecraft:soul_soil"}

// campfireKind 是一种营火：方块名与放置时下方的基底方块。
type campfireKind struct {
	name  string
	block string
	base  string
}

// campfireKinds 是灵魂营火与作为对照的普通营火。
var campfireKinds = [...]campfireKind{
	{name: "灵魂营火", block: soulCampfireBlockName, base: "minecraft:soul_sand"},
	{name: "普通营火", block: campfireBlockName, base: "minecraft:oak_log"},
}

// placeCampfireOnBase 在出生点附近放好基底方块与默认状态的营火，返回营火坐标。
func placeCampfireOnBase(t *testing.T, spec campfireTestSpec, kind campfireKind) (int, int, int) {
	t.Helper()
	x, y, z := buildSpotNearSpawn(t, spec.server)
	placeBlockAt(t, spec.server, x, y-1, z, kind.base)
	state := placeBlockAt(t, spec.server, x, y, z, kind.block)
	if name, ok := registry.BlockNameByState(state); !ok || name != kind.block {
		t.Fatalf("放置的方块状态 %d 属于 %s，应为 %s", state, name, kind.block)
	}
	if !campfireLitOf(state) {
		t.Fatalf("%s 默认放置状态 %d 应为点燃", kind.block, state)
	}
	return x, y, z
}

// campfireCraftGrid 返回营火的 3×3 合成格（行优先）：木棍十字 + 中心基座 +
// 底部 3 个原木，与原版营火/灵魂营火配方一致。
func campfireCraftGrid(stick, base, log int32) []int32 {
	return []int32{0, stick, 0, stick, base, stick, log, log, log}
}

// TestSoulCampfireCraftingUsesSoulBase 覆盖基座：灵魂营火配方以灵魂沙或灵魂土
// 作为合成格中心材料，结果固定为 1 个灵魂营火；普通营火的基座是煤炭/木炭，
// 两种基座互不替代。
func TestSoulCampfireCraftingUsesSoulBase(t *testing.T) {
	stick := campfireItemID(t, "minecraft:stick")
	log := campfireItemID(t, "minecraft:oak_log")
	soulCampfire := campfireItemID(t, soulCampfireBlockName)
	campfire := campfireItemID(t, campfireBlockName)

	for _, base := range soulCampfireBaseNames {
		result, count, ok := registry.MatchCrafting(campfireCraftGrid(stick, campfireItemID(t, base), log), 3, 3)
		if !ok {
			t.Fatalf("以 %s 为基座应匹配灵魂营火配方", base)
		}
		if result != soulCampfire || count != 1 {
			t.Fatalf("以 %s 为基座的合成 = %d × %d，应为 1 个灵魂营火 %d", base, result, count, soulCampfire)
		}
	}
	// 对照：普通营火的基座是煤炭/木炭，都不产出灵魂营火。
	for _, base := range []string{"minecraft:coal", "minecraft:charcoal"} {
		result, count, ok := registry.MatchCrafting(campfireCraftGrid(stick, campfireItemID(t, base), log), 3, 3)
		if !ok || result != campfire || count != 1 {
			t.Fatalf("以 %s 为基座的合成 = %d × %d (ok=%v)，应为 1 个普通营火 %d", base, result, count, ok, campfire)
		}
	}
	// 灵魂营火配方只接受灵魂沙/灵魂土：泥土为基座时不匹配任何营火配方。
	if result, _, ok := registry.MatchCrafting(campfireCraftGrid(stick, campfireItemID(t, "minecraft:dirt"), log), 3, 3); ok {
		t.Fatalf("泥土为基座时不应匹配营火配方，实际产出物品 %d", result)
	}
}

// TestCampfireLitLayoutMatchesPropertyStates 用原版方块属性状态表核对 lit 的
// 状态区间推导：普通营火逐状态比对（属性表与推导必须一致，否则共用 lit 判定会
// 悄悄改变普通营火行为）；灵魂营火不在属性状态表中，验证 32 状态区间、
// 16/16 的点燃/熄灭分组以及 lit 切换的互逆性。
func TestCampfireLitLayoutMatchesPropertyStates(t *testing.T) {
	states := registry.BlockPropertyStates[campfireBlockName]
	if len(states) != campfireStatesPerBlock {
		t.Fatalf("普通营火属性状态数 = %d，应为 %d", len(states), campfireStatesPerBlock)
	}
	for _, state := range states {
		wantLit := state.Props["lit"] == "true"
		if got := campfireLitOf(state.ID); got != wantLit {
			t.Fatalf("普通营火 state=%d lit=%v，推导得到 %v（属性 %v）", state.ID, wantLit, got, state.Props)
		}
		next, ok := campfireLitState(state.ID, !wantLit)
		if !ok {
			t.Fatalf("普通营火 state=%d 切换 lit 失败", state.ID)
		}
		name, nextProps, ok := registry.StateProps(next)
		if !ok || name != campfireBlockName {
			t.Fatalf("切换 lit 后的状态 %d 不在属性状态表中（%s）", next, name)
		}
		if (nextProps["lit"] == "true") == wantLit {
			t.Fatalf("普通营火 state=%d 切换 lit 后仍为 lit=%v（得到 %d）", state.ID, wantLit, next)
		}
		for key, value := range state.Props {
			if key == "lit" {
				continue
			}
			if nextProps[key] != value {
				t.Fatalf("普通营火 state=%d 切换 lit 改动了 %s：%s → %s", state.ID, key, value, nextProps[key])
			}
		}
	}

	defaultState, ok := registry.BlockStateIDs[soulCampfireBlockName]
	if !ok {
		t.Fatalf("缺少方块 %s", soulCampfireBlockName)
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.Name != soulCampfireBlockName {
		t.Fatalf("灵魂营火默认状态 %d 的区间 = %+v，应为 %s", defaultState, r, soulCampfireBlockName)
	}
	if int(r.End-r.Start)+1 != campfireStatesPerBlock {
		t.Fatalf("灵魂营火状态数 = %d，应为 %d", int(r.End-r.Start)+1, campfireStatesPerBlock)
	}
	if !campfireLitOf(defaultState) {
		t.Fatalf("灵魂营火默认状态 %d 应为点燃", defaultState)
	}
	lit, unlit := 0, 0
	for id := r.Start; ; id++ {
		litHere := campfireLitOf(id)
		if litHere {
			lit++
		} else {
			unlit++
		}
		toggled, ok := campfireLitState(id, !litHere)
		if !ok {
			t.Fatalf("灵魂营火 state=%d 切换 lit 失败", id)
		}
		if back, ok := campfireLitState(toggled, litHere); !ok || back != id {
			t.Fatalf("灵魂营火 state=%d 两次切换 lit 得到 %d（ok=%v），应回到原状态", id, back, ok)
		}
		if id == r.End {
			break
		}
	}
	if lit != campfireStatesPerBlock/2 || unlit != campfireStatesPerBlock/2 {
		t.Fatalf("灵魂营火点燃/熄灭状态数 = %d/%d，应为 %d/%d", lit, unlit, campfireStatesPerBlock/2, campfireStatesPerBlock/2)
	}
}

// TestSoulCampfirePlacementOnSoulBaseCooks 覆盖基座与点燃：手持灵魂营火右键
// 灵魂沙/灵魂土基座顶面，放置结果为点燃的灵魂营火；随后放入生牛肉，600 tick
// 后烤熟并以掉落物弹出（烹饪与普通营火一致）。
func TestSoulCampfirePlacementOnSoulBaseCooks(t *testing.T) {
	soulCampfire := campfireItemID(t, soulCampfireBlockName)
	beef := campfireItemID(t, "minecraft:beef")
	cookedBeef := campfireItemID(t, "minecraft:cooked_beef")
	for _, base := range soulCampfireBaseNames {
		t.Run(base, func(t *testing.T) {
			spec := newCampfireTestSpec(t)
			x, y, z := buildSpotNearSpawn(t, spec.server)
			placeBlockAt(t, spec.server, x, y-1, z, base)
			w := spec.server.testWorld()
			spec.player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
			holdCampfireItem(spec, item.Stack{ItemID: soulCampfire, Count: 1})
			spec.server.handleUseItemOn(spec.player, protocol.UseItemOn{X: x, Y: y - 1, Z: z, Direction: 1})

			state := w.BlockAt(x, y, z)
			name, ok := registry.BlockNameByState(state)
			if !ok || name != soulCampfireBlockName {
				t.Fatalf("%s 上方放置结果 = %d (%s)，应为灵魂营火", base, state, name)
			}
			if !campfireLitOf(state) {
				t.Fatalf("放置的灵魂营火 state=%d 应为点燃", state)
			}

			holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 1})
			if !useCampfire(spec, x, y, z) {
				t.Fatal("手持生牛肉右键灵魂营火应放入食物")
			}
			campfire := campfireStateAt(t, spec, x, y, z)
			snapshot := snapshotCampfire(campfire)
			if !snapshot.lit {
				t.Fatal("灵魂营火运行时状态应为点燃")
			}
			if snapshot.slots[0].ItemID != beef || snapshot.total[0] != campfireFallbackCookTicks {
				t.Fatalf("槽位 0 = %+v（总时长 %d），应为生牛肉 %d tick", snapshot.slots[0], snapshot.total[0], campfireFallbackCookTicks)
			}
			for i := 0; i < campfireFallbackCookTicks; i++ {
				spec.server.tickCampfires()
			}
			if snapshot = snapshotCampfire(campfire); !snapshot.slots[0].IsEmpty() {
				t.Fatalf("%d tick 后槽位 0 仍未清空：%+v", campfireFallbackCookTicks, snapshot.slots[0])
			}
			drops := campfireDroppedItems(spec)
			if len(drops) != 1 || drops[0].ItemID != cookedBeef || drops[0].Count != 1 {
				t.Fatalf("烤熟掉落物 = %+v，应为 1 个熟牛肉", drops)
			}
		})
	}
}

// TestSoulCampfireScannedFromBlockEntity 覆盖扫描注册：灵魂营火与营火共用方块
// 实体类型 minecraft:campfire，因此区块中已存在的灵魂营火方块实体会被周期
// 扫描重新注册（区块重载后无需玩家再交互），槽位与 lit 从存档恢复后继续烹饪。
func TestSoulCampfireScannedFromBlockEntity(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z := placeCampfireOnBase(t, spec, campfireKinds[0])
	beef := campfireItemID(t, "minecraft:beef")
	cookedBeef := campfireItemID(t, "minecraft:cooked_beef")
	holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 1})
	if !useCampfire(spec, x, y, z) {
		t.Fatal("放入食物失败")
	}

	// 丢弃运行时缓存，模拟区块重载后的首次扫描。
	spec.server.campfireMu.Lock()
	states := make([]*campfireState, 0, len(spec.server.campfires))
	for _, state := range spec.server.campfires {
		states = append(states, state)
	}
	spec.server.campfireMu.Unlock()
	for _, state := range states {
		spec.server.dropCampfireState(state)
	}
	spec.server.scanCampfires()

	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	spec.server.campfireMu.Lock()
	campfire, registered := spec.server.campfires[key]
	spec.server.campfireMu.Unlock()
	if !registered {
		t.Fatal("扫描未从方块实体注册灵魂营火")
	}
	snapshot := snapshotCampfire(campfire)
	if !snapshot.lit {
		t.Fatal("扫描恢复的灵魂营火应为点燃")
	}
	if snapshot.slots[0].ItemID != beef || snapshot.slots[0].Count != 1 {
		t.Fatalf("扫描恢复的槽位 0 = %+v，应为 1 个生牛肉", snapshot.slots[0])
	}
	for i := 0; i < campfireFallbackCookTicks; i++ {
		spec.server.tickCampfires()
	}
	drops := campfireDroppedItems(spec)
	if len(drops) != 1 || drops[0].ItemID != cookedBeef || drops[0].Count != 1 {
		t.Fatalf("烤熟掉落物 = %+v，应为 1 个熟牛肉", drops)
	}
}

// TestCampfireExtinguishDropsContentsPerKind 覆盖熄灭与掉落：水桶与铁铲都能熄灭
// 灵魂营火与普通营火，熄灭后内容物掉落到世界中、lit 变为 false、方块种类不变，
// 且熄灭状态下不再烹饪；重新点燃只改 lit，方块状态回到熄灭前。
func TestCampfireExtinguishDropsContentsPerKind(t *testing.T) {
	tools := []struct{ name, held, want string }{
		{name: "水桶", held: "minecraft:water_bucket", want: "minecraft:bucket"},
		{name: "铁铲", held: "minecraft:iron_shovel", want: "minecraft:iron_shovel"},
	}
	beef := campfireItemID(t, "minecraft:beef")
	for _, kind := range campfireKinds {
		for _, tool := range tools {
			t.Run(kind.name+"/"+tool.name, func(t *testing.T) {
				spec := newCampfireTestSpec(t)
				x, y, z := placeCampfireOnBase(t, spec, kind)
				litState := spec.server.testWorld().BlockAt(x, y, z)

				holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 1})
				if !useCampfire(spec, x, y, z) {
					t.Fatal("放入食物失败")
				}
				campfire := campfireStateAt(t, spec, x, y, z)
				for i := 0; i < 120; i++ {
					spec.server.tickCampfires()
				}

				holdCampfireItem(spec, item.Stack{ItemID: campfireItemID(t, tool.held), Count: 1})
				if !useCampfire(spec, x, y, z) {
					t.Fatalf("手持 %s 右键%s应熄灭", tool.held, kind.name)
				}
				extinguished := spec.server.testWorld().BlockAt(x, y, z)
				if name, ok := registry.BlockNameByState(extinguished); !ok || name != kind.block {
					t.Fatalf("熄灭后方块 = %d (%s)，应仍为 %s", extinguished, name, kind.block)
				}
				if campfireLitOf(extinguished) {
					t.Fatal("熄灭后方块 lit 应为 false")
				}
				snapshot := snapshotCampfire(campfire)
				if snapshot.lit {
					t.Fatal("熄灭后运行时状态 lit 应为 false")
				}
				if !snapshot.slots[0].IsEmpty() || snapshot.progress[0] != 0 {
					t.Fatalf("熄灭后槽位 0 = %+v（进度 %d），应清空并归零", snapshot.slots[0], snapshot.progress[0])
				}
				drops := campfireDroppedItems(spec)
				if len(drops) != 1 || drops[0].ItemID != beef || drops[0].Count != 1 {
					t.Fatalf("熄灭掉落物 = %+v，应为 1 个生牛肉", drops)
				}
				held := spec.player.inventory.Get(spec.player.selectedHotbarSlot())
				if held.ItemID != campfireItemID(t, tool.want) {
					t.Fatalf("熄灭后手上 = %+v，应为 %s", held, tool.want)
				}

				// 熄灭状态下不再烹饪：重新放入食物后进度保持 0、没有新掉落。
				holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 1})
				if !useCampfire(spec, x, y, z) {
					t.Fatal("熄灭后仍应能放入食物（交互仍有效）")
				}
				for i := 0; i < 200; i++ {
					spec.server.tickCampfires()
				}
				if snapshot = snapshotCampfire(campfire); snapshot.progress[0] != 0 {
					t.Fatalf("熄灭状态下进度 = %d，应为 0", snapshot.progress[0])
				}
				if drops = campfireDroppedItems(spec); len(drops) != 1 {
					t.Fatalf("熄灭状态下不应再掉落物品：%+v", drops)
				}

				// 熄灭只改 lit：重新点燃后的方块状态应与熄灭前完全相同
				// （facing/signal_fire/waterlogged 均保持不变）。
				if !spec.server.setCampfireLit(world.DimensionOverworld, [3]int{x, y, z}, true) {
					t.Fatal("重新点燃失败")
				}
				if relit := spec.server.testWorld().BlockAt(x, y, z); relit != litState {
					t.Fatalf("重新点燃后的状态 = %d，应为熄灭前的 %d", relit, litState)
				}
			})
		}
	}
}

// TestCampfireBreakDropsContentsPerKind 覆盖破坏掉落：内容物掉落到世界中、方块
// 实体记录被清理、运行时状态被移除；方块本身按战利品表掉落同名物品。
func TestCampfireBreakDropsContentsPerKind(t *testing.T) {
	beef := campfireItemID(t, "minecraft:beef")
	for _, kind := range campfireKinds {
		t.Run(kind.name, func(t *testing.T) {
			spec := newCampfireTestSpec(t)
			x, y, z := placeCampfireOnBase(t, spec, kind)
			holdCampfireItem(spec, item.Stack{ItemID: beef, Count: 1})
			if !useCampfire(spec, x, y, z) {
				t.Fatal("放入食物失败")
			}
			campfireStateAt(t, spec, x, y, z)

			w := spec.server.testWorld()
			state := w.BlockAt(x, y, z)
			if spec.server.playerBreakHooks(spec.player, world.DimensionOverworld, w, x, y, z, state) {
				t.Fatal("营火破坏不应由活塞联动处理")
			}
			drops := campfireDroppedItems(spec)
			if len(drops) != 1 || drops[0].ItemID != beef || drops[0].Count != 1 {
				t.Fatalf("破坏掉落物 = %+v，应为 1 个生牛肉", drops)
			}
			blockDrops := spec.server.blockDrops(state, item.Empty())
			if len(blockDrops) != 1 || blockDrops[0].Item != kind.block || blockDrops[0].Count != 1 {
				t.Fatalf("%s 的方块掉落 = %+v，应为 1 个 %s", kind.block, blockDrops, kind.block)
			}
			if entity, err := w.BlockEntityAt(x, y, z); err == nil && len(entity.Items) > 0 {
				t.Fatalf("破坏后仍有方块实体内容：%+v", entity.Items)
			}
			spec.server.campfireMu.Lock()
			remaining := len(spec.server.campfires)
			spec.server.campfireMu.Unlock()
			if remaining != 0 {
				t.Fatalf("破坏后仍有 %d 个营火运行时状态", remaining)
			}
		})
	}
}
