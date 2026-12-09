//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 测试数值说明（充能上限与爆炸威力取自原版 1.21.11 的
// RespawnAnchorBlock.use / explode）：
//   - 充能上限 4，荧石（minecraft:glowstone）每次充能消耗 1 个（创造模式不消耗）；
//   - 设置重生点时消耗 1 点充能，重生点位于锚上方一格。这是本实现（及既有
//     TestRespawnAnchorChargeAndSpawn）的约定；原版是否在“设置”而非“重生”时扣
//     充能尚未与原版对拍，测试按当前已实现行为断言；
//   - 下界之外使用有充能的重生锚会以锚中心爆炸（原版 RespawnAnchorBlock.explode
//     先移除锚方块，再以威力 5.0F 爆炸）。

// anchorStateWithCharges 返回指定充能数的重生锚方块状态。
// 原版把充能存在 blockstate 属性 charges（0–4）里，而不是方块实体中，
// 因此重启后充能随区块数据恢复，不需要额外持久化字段。
func anchorStateWithCharges(t *testing.T, charges int) uint16 {
	t.Helper()
	if charges < 0 || charges > 4 {
		t.Fatalf("重生锚充能数 %d 超出原版 0–4", charges)
	}
	state, ok := registry.BlockStateWithProps(respawnAnchorName, map[string]string{"charges": strconv.Itoa(charges)})
	if !ok {
		t.Fatalf("注册表缺少 respawn_anchor charges=%d 状态", charges)
	}
	return state
}

// anchorChargesAt 返回世界里 (x,y,z) 处重生锚的充能数；该格不是重生锚时返回 -1。
func anchorChargesAt(t *testing.T, w *world.World, x, y, z int) int {
	t.Helper()
	name, props, ok := registry.StateProps(w.BlockAt(x, y, z))
	if !ok || name != respawnAnchorName {
		return -1
	}
	charges, err := strconv.Atoi(props["charges"])
	if err != nil {
		t.Fatalf("重生锚 charges 属性 %q 无法解析: %v", props["charges"], err)
	}
	return charges
}

// placeRespawnAnchor 在 w 的 (x,y,z) 放置指定充能数的重生锚，
// 并在下方放一块石头作为支撑，避免锚悬空影响后续地面判定。
func placeRespawnAnchor(t *testing.T, w *world.World, x, y, z, charges int) {
	t.Helper()
	if !w.SetBlock(x, y-1, z, world.StoneBlock) {
		t.Fatalf("在 (%d,%d,%d) 放置石头失败", x, y-1, z)
	}
	if !w.SetBlock(x, y, z, anchorStateWithCharges(t, charges)) {
		t.Fatalf("在 (%d,%d,%d) 放置重生锚失败", x, y, z)
	}
}

// TestRespawnAnchorChargeCap 验证荧石充能上限为 4：
// 满充能后继续右键荧石不再消耗荧石，但在下界会回落到“设置重生点”分支
// （原版 RespawnAnchorBlock.use 的荧石分支要求 charges < 4），
// 之后再充能仍可从 3 回到 4。
func TestRespawnAnchorChargeCap(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "AnchorCharge")
	player := findSession(t, instance, "AnchorCharge")
	nether := instance.worldFor(world.DimensionNether)
	x, y, z := 0, 80, 0
	placeRespawnAnchor(t, nether, x, y, z, 0)

	slot := player.selectedHotbarSlot()
	const glowstoneCount = int32(6)
	glowstone, err := item.FromName("minecraft:glowstone", glowstoneCount)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, glowstone)
	use := protocol.UseItemOn{X: x, Y: y, Z: z}
	for want := 1; want <= 4; want++ {
		if !instance.tryUseRespawnAnchor(player, nether, world.DimensionNether, use, nether.BlockAt(x, y, z)) {
			t.Fatalf("第 %d 次荧石充能未被处理", want)
		}
		if got := anchorChargesAt(t, nether, x, y, z); got != want {
			t.Fatalf("充能后 charges = %d, want %d", got, want)
		}
		if got := player.inventory.Get(slot).Count; got != glowstoneCount-int32(want) {
			t.Fatalf("充能 %d 次后荧石数量 = %d, want %d", want, got, glowstoneCount-int32(want))
		}
	}

	// 满充能再右键荧石：荧石不消耗，改走设置重生点路径，充能 4→3。
	if !instance.tryUseRespawnAnchor(player, nether, world.DimensionNether, use, nether.BlockAt(x, y, z)) {
		t.Fatal("满充能重生锚的右键未被处理")
	}
	if got := anchorChargesAt(t, nether, x, y, z); got != 3 {
		t.Fatalf("满充能右键荧石后 charges = %d, want 3", got)
	}
	if got := player.inventory.Get(slot).Count; got != glowstoneCount-4 {
		t.Fatalf("满充能右键荧石后荧石数量 = %d, want %d", got, glowstoneCount-4)
	}
	if _, ok := player.bedSpawnSnapshot(); !ok {
		t.Fatal("满充能右键荧石在下界应回落到设置重生点")
	}

	// 充能 3→4 仍可继续消耗荧石。
	if !instance.tryUseRespawnAnchor(player, nether, world.DimensionNether, use, nether.BlockAt(x, y, z)) {
		t.Fatal("再次荧石充能未被处理")
	}
	if got := anchorChargesAt(t, nether, x, y, z); got != 4 {
		t.Fatalf("再次充能后 charges = %d, want 4", got)
	}
	if got := player.inventory.Get(slot).Count; got != glowstoneCount-5 {
		t.Fatalf("再次充能后荧石数量 = %d, want %d", got, glowstoneCount-5)
	}

	// 创造模式：充能同样上限 4，但不消耗荧石。
	player.setGameMode(uint8(config.GameModeCreative))
	if !nether.SetBlock(x, y, z, anchorStateWithCharges(t, 0)) {
		t.Fatal("重置重生锚状态失败")
	}
	before := player.inventory.Get(slot).Count
	if !instance.tryUseRespawnAnchor(player, nether, world.DimensionNether, use, nether.BlockAt(x, y, z)) {
		t.Fatal("创造模式充能未被处理")
	}
	if got := anchorChargesAt(t, nether, x, y, z); got != 1 {
		t.Fatalf("创造模式充能后 charges = %d, want 1", got)
	}
	if got := player.inventory.Get(slot).Count; got != before {
		t.Fatalf("创造模式充能消耗了荧石：%d → %d", before, got)
	}
}

// TestRespawnAnchorSetSpawnInNether 验证下界中空手右键有充能的重生锚：
// 设置下界重生点（锚上方一格）、消耗 1 点充能、锚被破坏后重生点失效。
func TestRespawnAnchorSetSpawnInNether(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "AnchorSpawn")
	player := findSession(t, instance, "AnchorSpawn")
	nether := instance.worldFor(world.DimensionNether)
	x, y, z := 0, 80, 0
	placeRespawnAnchor(t, nether, x, y, z, 2)
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())

	if !instance.tryUseRespawnAnchor(player, nether, world.DimensionNether,
		protocol.UseItemOn{X: x, Y: y, Z: z}, nether.BlockAt(x, y, z)) {
		t.Fatal("下界重生锚使用未被处理")
	}
	expectSystemChat(t, conn, "已设置重生点。")
	point, ok := player.bedSpawnSnapshot()
	if !ok || !point.Anchor || point.Dim != world.DimensionNether {
		t.Fatalf("重生锚重生点 = %+v (ok=%v)，want 下界 anchor", point, ok)
	}
	if math.Abs(point.X-(float64(x)+0.5)) > 1e-9 ||
		math.Abs(point.Y-float64(y+1)) > 1e-9 ||
		math.Abs(point.Z-(float64(z)+0.5)) > 1e-9 {
		t.Fatalf("重生点坐标 = (%v,%v,%v)，want (%d.5,%d,%d.5)", point.X, point.Y, point.Z, x, y+1, z)
	}
	if got := anchorChargesAt(t, nether, x, y, z); got != 1 {
		t.Fatalf("设置重生点后 charges = %d, want 1", got)
	}
	if !instance.validBedSpawn(point) {
		t.Fatal("下界重生锚重生点应有效")
	}
	// 锚被破坏后重生点失效（原版重生校验要求锚仍在原位）。
	if !nether.SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("破坏重生锚失败")
	}
	if instance.validBedSpawn(point) {
		t.Fatal("重生锚被破坏后重生点应失效")
	}
}

// TestRespawnAnchorExplodesOutsideNether 验证主世界右键有充能的重生锚会爆炸：
// 原版 RespawnAnchorBlock.explode 先移除锚方块，再以锚中心威力 5.0F 爆炸。
// 本实现复用 Server.explode，参数为 radius=5 / power=5（与床爆炸一致，
// 伤害半径 = 2×radius、伤害 = (1−d/damageRadius)×power，属近似映射）。
func TestRespawnAnchorExplodesOutsideNether(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "AnchorBlast")
	player := findSession(t, instance, "AnchorBlast")
	w := instance.testWorld()
	x, groundY, z := findDigTarget(t, instance)
	// 清出 3×3×4 空间并铺石头地板，让爆炸结果只取决于本测试放置的方块。
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if !w.SetBlock(x+dx, groundY, z+dz, world.StoneBlock) {
				t.Fatalf("铺设石头地板失败 (%d,%d,%d)", x+dx, groundY, z+dz)
			}
			for dy := 1; dy <= 4; dy++ {
				if !w.SetBlock(x+dx, groundY+dy, z+dz, world.AirBlock) {
					t.Fatalf("清空空间失败 (%d,%d,%d)", x+dx, groundY+dy, z+dz)
				}
			}
		}
	}
	placeRespawnAnchor(t, w, x, groundY+1, z, 1)
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())

	if !instance.tryUseRespawnAnchor(player, w, world.DimensionOverworld,
		protocol.UseItemOn{X: x, Y: groundY + 1, Z: z}, w.BlockAt(x, groundY+1, z)) {
		t.Fatal("主世界重生锚使用未被处理")
	}
	if _, ok := player.bedSpawnSnapshot(); ok {
		t.Fatal("主世界充能重生锚不应设置重生点")
	}
	// 原版先 removeBlock 再爆炸，因此锚本身一定不保留。
	if got := w.BlockAt(x, groundY+1, z); got != world.AirBlock {
		name, props, _ := registry.StateProps(got)
		t.Fatalf("爆炸后锚格 = %q%v，want 空气", name, props)
	}
	// 相邻地板位于爆炸半径内，应被炸毁。
	if got := w.BlockAt(x+1, groundY, z); got != world.AirBlock {
		t.Fatalf("爆炸未摧毁相邻地板: %d", got)
	}
}

// TestRespawnAnchorEmptyUse 验证空锚（charges=0）右键是空操作：
// 原版 useWithoutItem 在 charges==0 时直接 PASS，不爆炸、不设置重生点。
// 主世界（非下界）也要覆盖，因为维度爆炸判定发生在 charges 检查之后。
func TestRespawnAnchorEmptyUse(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "AnchorEmpty")
	player := findSession(t, instance, "AnchorEmpty")
	w := instance.testWorld()
	nether := instance.worldFor(world.DimensionNether)
	x, groundY, z := findDigTarget(t, instance)

	// 主世界空锚：空手 / 手持非荧石物品都不应产生任何可见效果。
	// 原版 useWithoutItem 在 charges==0 时返回 PASS，本测试只断言可见结果
	// （不充能、不爆炸、不设置重生点），不固化交互是否继续向后传递。
	placeRespawnAnchor(t, w, x, groundY+1, z, 0)
	use := protocol.UseItemOn{X: x, Y: groundY + 1, Z: z}
	slot := player.selectedHotbarSlot()
	for _, held := range []item.Stack{item.Empty(), mustItemStack(t, "minecraft:stone", 1)} {
		player.inventory.Set(slot, held)
		instance.tryUseRespawnAnchor(player, w, world.DimensionOverworld, use, w.BlockAt(x, groundY+1, z))
		if got := anchorChargesAt(t, w, x, groundY+1, z); got != 0 {
			t.Fatalf("主世界空锚右键后 charges = %d, want 0", got)
		}
		if _, ok := player.bedSpawnSnapshot(); ok {
			t.Fatal("主世界空锚不应设置重生点")
		}
		if got := w.BlockAt(x, groundY, z); got != world.StoneBlock {
			t.Fatalf("主世界空锚不应爆炸：地板方块变为 %d", got)
		}
	}

	// 下界空锚：同样不设置重生点，也不消耗任何东西。
	placeRespawnAnchor(t, nether, 0, 80, 0, 0)
	player.inventory.Set(slot, item.Empty())
	instance.tryUseRespawnAnchor(player, nether, world.DimensionNether,
		protocol.UseItemOn{X: 0, Y: 80, Z: 0}, nether.BlockAt(0, 80, 0))
	if got := anchorChargesAt(t, nether, 0, 80, 0); got != 0 {
		t.Fatalf("下界空锚右键后 charges = %d, want 0", got)
	}
	if _, ok := player.bedSpawnSnapshot(); ok {
		t.Fatal("下界空锚不应设置重生点")
	}
	if got := nether.BlockAt(0, 79, 0); got != world.StoneBlock {
		t.Fatalf("下界空锚不应爆炸：地板方块变为 %d", got)
	}
}

// TestRespawnAnchorSpawnPersists 验证重生锚重生点随玩家记录持久化：
// 保存为 kind=anchor，重载后恢复为下界锚重生点；只有 kind=anchor 的记录
// 可以在下界恢复（下界中的床记录被忽略）。
func TestRespawnAnchorSpawnPersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "AnchorSave")
	player := findSession(t, instance, "AnchorSave")
	nether := instance.worldFor(world.DimensionNether)
	x, y, z := 0, 80, 0
	placeRespawnAnchor(t, nether, x, y, z, 1)
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())

	if !instance.tryUseRespawnAnchor(player, nether, world.DimensionNether,
		protocol.UseItemOn{X: x, Y: y, Z: z}, nether.BlockAt(x, y, z)) {
		t.Fatal("下界重生锚使用未被处理")
	}
	point, ok := player.bedSpawnSnapshot()
	if !ok || !point.Anchor {
		t.Fatalf("重生锚重生点 = %+v (ok=%v)", point, ok)
	}

	record := playerRecordFromSession(player)
	if record.Spawn == nil {
		t.Fatal("玩家记录缺少重生点")
	}
	if record.Spawn.Kind != "anchor" || record.Spawn.Dimension != world.DimensionNether.Name() {
		t.Fatalf("持久化重生点 = %+v，want kind=anchor 维度下界", record.Spawn)
	}
	if record.Spawn.X != point.X || record.Spawn.Y != point.Y || record.Spawn.Z != point.Z {
		t.Fatalf("持久化坐标 = (%v,%v,%v)，want (%v,%v,%v)",
			record.Spawn.X, record.Spawn.Y, record.Spawn.Z, point.X, point.Y, point.Z)
	}

	var restored session
	restored.applyPlayerRecord(record)
	got, ok := restored.bedSpawnSnapshot()
	if !ok || got != point {
		t.Fatalf("重载重生点 = %+v (ok=%v)，want %+v", got, ok, point)
	}

	// 下界中的床记录（kind 为空）必须被忽略：只有 kind=anchor 的记录
	// 可以在下界恢复重生点。
	var rejected session
	rejected.applyPlayerRecord(playerRecord{Spawn: &spawnRecord{
		Dimension: world.DimensionNether.Name(),
		X:         record.Spawn.X, Y: record.Spawn.Y, Z: record.Spawn.Z,
	}})
	if bad, ok := rejected.bedSpawnSnapshot(); ok {
		t.Fatalf("下界床记录不应恢复重生点：%+v", bad)
	}
}

// mustItemStack 构造指定数量的物品堆栈，失败时结束测试。
func mustItemStack(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatalf("构造物品 %s×%d 失败: %v", name, count, err)
	}
	return stack
}
