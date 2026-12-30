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

// 农业系统测试：
//   - 锄头耕地（草方块/泥土/土径 → 耕地，砂土/缠根泥土 → 泥土 + 根须掉落）；
//   - 作物种植（耕地/灵魂沙、光照要求、物品消耗）；
//   - 作物随机刻生长、下界疣 1/10 规则；
//   - 耕地湿度（近水回升、无水衰减、无作物时退化为泥土）；
//   - 骨粉催熟（年龄区间、消耗、满龄不消耗、世界事件 1505）。

// farmTestSpot 在出生点附近找一列陆地，清空上方并用泥土铺面，
// 返回地面方块坐标（作物将种在 groundY+1）。
func farmTestSpot(t *testing.T, instance *Server) (x, groundY, z int) {
	t.Helper()
	bx, _, bz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(bx)), int(math.Floor(bz))
	w := instance.testWorld()
	dirt, ok := registry.BlockStateIDs["minecraft:dirt"]
	if !ok {
		t.Fatal("缺少泥土方块状态")
	}
	for _, off := range spawnNearOffsets {
		x, z := baseX+off[0], baseZ+off[1]
		groundYf, ok := w.GroundY(x, z)
		if !ok {
			continue
		}
		gy := int(math.Floor(groundYf)) - 1
		if gy <= world.SeaLevel {
			continue
		}
		// 清空上方 20 格（覆盖树冠），保证“露天”光照近似成立。
		for dy := 1; dy <= 20; dy++ {
			w.SetBlock(x, gy+dy, z, world.AirBlock)
		}
		w.SetBlock(x, gy, z, dirt)
		return x, gy, z
	}
	t.Fatal("出生点附近找不到可耕作的陆地")
	return 0, 0, 0
}

// farmlandAt 返回指定位置的耕地含水量（非耕地返回 -1）。
func farmlandAt(instance *Server, x, y, z int) int {
	moisture, ok := registry.FarmlandMoisture(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		return -1
	}
	return moisture
}

// setFarmland 把位置设置为指定含水量的耕地。
func setFarmland(t *testing.T, instance *Server, x, y, z, moisture int) uint16 {
	t.Helper()
	state, ok := registry.FarmlandStateWithMoisture(moisture)
	if !ok {
		t.Fatalf("缺少耕地 moisture=%d 状态", moisture)
	}
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatalf("SetBlock(farmland) 失败 (%d,%d,%d)", x, y, z)
	}
	return state
}

// darkPocket 在 surface 下方 3 格处挖一个 1×2 的封闭空间并铺耕地，
// 返回耕地 y。周围是实心石头，局部光照为 0，用于测试无光/火把照明。
func darkPocket(t *testing.T, instance *Server, x, surface, z int) (groundY int) {
	t.Helper()
	groundY = surface - 3
	w := instance.testWorld()
	setFarmland(t, instance, x, groundY, z, 7)
	w.SetBlock(x, groundY+1, z, world.AirBlock)
	w.SetBlock(x, groundY+2, z, world.AirBlock)
	return groundY
}

// darkFarmSpot 用测试平台的 y=64 地面创建地下暗室。
func darkFarmSpot(t *testing.T, instance *Server, x, z int) int {
	t.Helper()
	return darkPocket(t, instance, x, hopperTestPad(t, instance, x, z, 4), z)
}

// TestHoeTillsSoil 验证锄头把泥土变为耕地并消耗 1 点耐久（e2e）。
func TestHoeTillsSoil(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Farmer")
	defer conn.Close()

	x, groundY, z := farmTestSpot(t, instance)
	player := activeSession(t, instance, "Farmer")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:wooden_hoe", 1))

	sendUseItemOn(t, conn, x, groundY, z, 1)
	waitFor(t, func() bool { return farmlandAt(instance, x, groundY, z) == 0 }, "锄头应把泥土变为耕地")
	waitFor(t, func() bool {
		return player.inventory.Get(item.SlotHotbarStart).Damage == 1
	}, "耕地应消耗 1 点耐久")

	// 耕地应登记到随机刻表。
	instance.farmMu.Lock()
	_, registered := instance.farmlands[containerKey{
		dim: world.DimensionOverworld, x: x, y: groundY, z: z,
	}]
	instance.farmMu.Unlock()
	if !registered {
		t.Fatal("耕地未登记到随机刻表")
	}
}

// TestHoeTillingRequiresAirAbove 验证上方有方块时不能耕作。
func TestHoeTillingRequiresAirAbove(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "FarmerBlocked")
	defer conn.Close()

	x, groundY, z := farmTestSpot(t, instance)
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	instance.testWorld().SetBlock(x, groundY+1, z, stone)

	player := activeSession(t, instance, "FarmerBlocked")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:wooden_hoe", 1))

	sendUseItemOn(t, conn, x, groundY, z, 1)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")

	if moisture := farmlandAt(instance, x, groundY, z); moisture != -1 {
		t.Fatalf("上方有方块时不应耕作：moisture=%d", moisture)
	}
	if damage := player.inventory.Get(item.SlotHotbarStart).Damage; damage != 0 {
		t.Fatalf("失败的耕作不应消耗耐久：damage=%d", damage)
	}
}

// TestHoeTillsCoarseAndRootedDirt 验证砂土与缠根泥土的转换
// （砂土 → 泥土；缠根泥土 → 泥土并掉落垂滴根须）。
func TestHoeTillsCoarseAndRootedDirt(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "FarmerDirt")
	defer conn.Close()

	x, groundY, z := farmTestSpot(t, instance)
	player := activeSession(t, instance, "FarmerDirt")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:wooden_hoe", 1))

	coarse, ok := registry.BlockStateIDs["minecraft:coarse_dirt"]
	if !ok {
		t.Fatal("缺少砂土方块状态")
	}
	instance.testWorld().SetBlock(x, groundY, z, coarse)
	sendUseItemOn(t, conn, x, groundY, z, 1)
	waitFor(t, func() bool {
		name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(x, groundY, z))
		return ok && name == "minecraft:dirt"
	}, "砂土应被耕成泥土")

	rooted, ok := registry.BlockStateIDs["minecraft:rooted_dirt"]
	if !ok {
		t.Fatal("缺少缠根泥土方块状态")
	}
	instance.testWorld().SetBlock(x, groundY, z, rooted)
	sendUseItemOn(t, conn, x, groundY, z, 1)
	waitFor(t, func() bool {
		name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(x, groundY, z))
		return ok && name == "minecraft:dirt"
	}, "缠根泥土应被耕成泥土")
	rootsID, err := registry.ItemID("minecraft:hanging_roots")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		for _, entity := range instance.items {
			if entity.Stack.ItemID == rootsID {
				return true
			}
		}
		return false
	}, "缠根泥土耕作应掉落垂滴根须")
}

// TestPlantCropOnFarmland 验证在耕地上种植小麦（消耗种子并登记随机刻）。
func TestPlantCropOnFarmland(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Planter")
	defer conn.Close()

	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	setFarmland(t, instance, x, groundY, z, 0)
	player := activeSession(t, instance, "Planter")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:wheat_seeds", 5))

	wheat, ok := registry.BlockStateIDs["minecraft:wheat"]
	if !ok {
		t.Fatal("缺少小麦方块状态")
	}
	sendUseItemOn(t, conn, x, groundY, z, 1) // 点击耕地顶面 → 种在 groundY+1
	waitFor(t, func() bool { return w.BlockAt(x, groundY+1, z) == wheat }, "耕地顶面应长出 age=0 小麦")
	waitFor(t, func() bool {
		return player.inventory.Get(item.SlotHotbarStart).Count == 4
	}, "种植应消耗 1 个种子")

	instance.farmMu.Lock()
	_, registered := instance.crops[containerKey{
		dim: world.DimensionOverworld, x: x, y: groundY + 1, z: z,
	}]
	instance.farmMu.Unlock()
	if !registered {
		t.Fatal("新种作物未登记到随机刻表")
	}
}

// TestPlantCropRequiresFarmland 验证种子不能直接种在泥土上。
func TestPlantCropRequiresFarmland(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PlanterDirt")
	defer conn.Close()

	x, groundY, z := farmTestSpot(t, instance)
	player := activeSession(t, instance, "PlanterDirt")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:wheat_seeds", 5))

	sendUseItemOn(t, conn, x, groundY, z, 1)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")

	if state := instance.testWorld().BlockAt(x, groundY+1, z); state != world.AirBlock {
		t.Fatalf("泥土上不应种植作物：state=%d", state)
	}
	if count := player.inventory.Get(item.SlotHotbarStart).Count; count != 5 {
		t.Fatalf("失败的种植不应消耗种子：count=%d", count)
	}
}

// TestPlantCropRequiresSkyLight 验证上方有方块（光照近似为 0）时不能种植。
func TestPlantCropRequiresSkyLight(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PlanterDark")
	defer conn.Close()

	x, surface, z := farmTestSpot(t, instance)
	groundY := darkPocket(t, instance, x, surface, z)
	w := instance.testWorld()

	player := activeSession(t, instance, "PlanterDark")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:wheat_seeds", 5))

	sendUseItemOn(t, conn, x, groundY, z, 1)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")

	if state := w.BlockAt(x, groundY+1, z); state != world.AirBlock {
		t.Fatalf("无天光时不应种植作物：state=%d", state)
	}
	if count := player.inventory.Get(item.SlotHotbarStart).Count; count != 5 {
		t.Fatalf("失败的种植不应消耗种子：count=%d", count)
	}
}

// TestPlantAndGrowCropWithTorchLight 验证封闭室内火把照明可种植并生长：
// CropBlock 使用 getRawBrightness(pos,0)（block/sky 取最大），不要求露天。
func TestPlantAndGrowCropWithTorchLight(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "TorchFarmer")
	defer conn.Close()

	x, surface, z := farmTestSpot(t, instance)
	groundY := darkPocket(t, instance, x, surface, z)
	w := instance.testWorld()
	torch, ok := registry.BlockStateIDs["minecraft:torch"]
	if !ok {
		t.Fatal("缺少火把方块状态")
	}
	// 火把放在作物同一层、相邻的实心石头上；中心作物光照为 13。
	w.SetBlock(x+1, groundY, z, world.StoneBlock)
	w.SetBlock(x+1, groundY+1, z, torch)
	if light := cropLightLevel(w, x, groundY+1, z); light < cropPlaceLight {
		t.Fatalf("火把照明不足：light=%d, want ≥%d", light, cropPlaceLight)
	}

	player := activeSession(t, instance, "TorchFarmer")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:wheat_seeds", 1))
	sendUseItemOn(t, conn, x, groundY, z, 1)
	waitFor(t, func() bool {
		_, ok := registry.BlockStateAge(w.BlockAt(x, groundY+1, z))
		return ok
	}, "火把照明下应能种下作物")

	for i := 0; i < 500000; i++ {
		instance.tickCrops()
		if age, ok := registry.BlockStateAge(w.BlockAt(x, groundY+1, z)); ok && age > 0 {
			return
		}
	}
	t.Fatal("火把照明的室内小麦在 500000 tick 内未生长")
}

// TestCropDoesNotGrowInDarkRoom 验证没有光源的封闭室内作物不生长。
func TestCropDoesNotGrowInDarkRoom(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := darkFarmSpot(t, instance, x, z)
	w := instance.testWorld()
	wheat, ok := registry.BlockStateIDs["minecraft:wheat"]
	if !ok {
		t.Fatal("缺少小麦方块状态")
	}
	w.SetBlock(x, groundY+1, z, wheat)
	if light := cropLightLevel(w, x, groundY+1, z); light >= cropGrowthLight {
		t.Fatalf("封闭室内仍有光照：light=%d", light)
	}
	instance.registerCrop(world.DimensionOverworld, x, groundY+1, z)
	for i := 0; i < 50000; i++ {
		instance.tickCrops()
		if age, ok := registry.BlockStateAge(w.BlockAt(x, groundY+1, z)); ok && age > 0 {
			t.Fatalf("无光室内作物不应生长（age=%d）", age)
		}
	}
}

// TestCropLightUnloadedChunkConservative 验证未加载区块的作物光照回退为 0。
func TestCropLightUnloadedChunkConservative(t *testing.T) {
	instance := newHopperTestServer(t)
	if light := cropLightLevel(instance.testWorld(), 100000, 100, 100000); light != 0 {
		t.Fatalf("未加载区块 cropLightLevel = %d, want 0", light)
	}
}

// TestBoneMealGrowsCrop 验证骨粉催熟：年龄 +2..5、消耗 1 个、广播 1505；
// 满龄作物不接受骨粉（不消耗）。
func TestBoneMealGrowsCrop(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Bonemeal")
	defer conn.Close()

	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	setFarmland(t, instance, x, groundY, z, 7)
	wheat, ok := registry.BlockStateIDs["minecraft:wheat"]
	if !ok {
		t.Fatal("缺少小麦方块状态")
	}
	w.SetBlock(x, groundY+1, z, wheat)

	player := activeSession(t, instance, "Bonemeal")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:bone_meal", 5))

	sendUseItemOn(t, conn, x, groundY+1, z, 1)
	waitFor(t, func() bool {
		age, ok := registry.BlockStateAge(w.BlockAt(x, groundY+1, z))
		return ok && age >= 2 && age <= 5
	}, "骨粉应把小麦催熟 2–5 级")
	waitFor(t, func() bool {
		return player.inventory.Get(item.SlotHotbarStart).Count == 4
	}, "骨粉应消耗 1 个")

	// 满龄作物：isValidBonemealTarget = false，不消耗骨粉。
	maxAgeState, ok := registry.BlockStateWithAge(wheat, 7)
	if !ok {
		t.Fatal("缺少 age=7 小麦状态")
	}
	w.SetBlock(x, groundY+1, z, maxAgeState)
	sendUseItemOn(t, conn, x, groundY+1, z, 1)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	if count := player.inventory.Get(item.SlotHotbarStart).Count; count != 4 {
		t.Fatalf("满龄作物不应消耗骨粉：count=%d", count)
	}
	if got := w.BlockAt(x, groundY+1, z); got != maxAgeState {
		t.Fatalf("满龄作物状态不应改变：state=%d want %d", got, maxAgeState)
	}
}

// TestNetherWartPlantAndGrowth 验证下界疣只能种在灵魂沙上，且按 1/10 规则生长。
func TestNetherWartPlantAndGrowth(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Wart")
	defer conn.Close()

	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	soulSand, ok := registry.BlockStateIDs["minecraft:soul_sand"]
	if !ok {
		t.Fatal("缺少灵魂沙方块状态")
	}
	w.SetBlock(x, groundY, z, soulSand)
	player := activeSession(t, instance, "Wart")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:nether_wart", 3))

	wart, ok := registry.BlockStateIDs["minecraft:nether_wart"]
	if !ok {
		t.Fatal("缺少下界疣方块状态")
	}
	sendUseItemOn(t, conn, x, groundY, z, 1)
	waitFor(t, func() bool { return w.BlockAt(x, groundY+1, z) == wart }, "灵魂沙顶面应长出下界疣")

	for i := 0; i < 500000; i++ {
		instance.tickCrops()
		if age, ok := registry.BlockStateAge(w.BlockAt(x, groundY+1, z)); ok && age > 0 {
			return
		}
	}
	t.Fatal("下界疣在 500000 tick 内未生长")
}

// TestCropRandomTickGrowth 验证露天耕地上小麦会在随机刻中生长。
func TestCropRandomTickGrowth(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 20)
	w := instance.testWorld()
	setFarmland(t, instance, x, groundY, z, 7)
	wheat, ok := registry.BlockStateIDs["minecraft:wheat"]
	if !ok {
		t.Fatal("缺少小麦方块状态")
	}
	w.SetBlock(x, groundY+1, z, wheat)
	if light := cropLightLevel(w, x, groundY+1, z); light < cropPlaceLight {
		t.Fatalf("测试场地不满足露天条件：light=%d", light)
	}
	instance.registerCrop(world.DimensionOverworld, x, groundY+1, z)

	// 单株作物、湿润耕地：每 tick 选中概率 3/4096，生长概率约 1/7，
	// 期望约 9500 tick 生长一次；50 万 tick 内必然生长。
	for i := 0; i < 500000; i++ {
		instance.tickCrops()
		if age, ok := registry.BlockStateAge(w.BlockAt(x, groundY+1, z)); ok && age > 0 {
			return
		}
	}
	t.Fatal("露天湿润耕地上的小麦在 500000 tick 内未生长")
}

// TestCropGrowthSpeed 验证生长速度公式（3×3 耕地含水量与行列/对角减半）。
func TestCropGrowthSpeed(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	wheat, ok := registry.BlockStateIDs["minecraft:wheat"]
	if !ok {
		t.Fatal("缺少小麦方块状态")
	}
	// 仅中心耕地、干燥：1 + 1 = 2。
	setFarmland(t, instance, x, groundY, z, 0)
	w.SetBlock(x, groundY+1, z, wheat)
	if got := instance.cropGrowthSpeed(w, x, groundY+1, z, wheat); got != 2 {
		t.Fatalf("干燥孤立作物 speed = %v, want 2", got)
	}
	// 湿润：1 + 3 = 4。
	setFarmland(t, instance, x, groundY, z, 7)
	if got := instance.cropGrowthSpeed(w, x, groundY+1, z, wheat); got != 4 {
		t.Fatalf("湿润孤立作物 speed = %v, want 4", got)
	}
	// 东西相邻同种作物：westEast 为真但 northSouth 为假，且无对角作物 → 不减半。
	w.SetBlock(x+1, groundY+1, z, wheat)
	w.SetBlock(x+1, groundY, z, 0) // 相邻列保持石质（非耕地）
	if got := instance.cropGrowthSpeed(w, x, groundY+1, z, wheat); got != 4 {
		t.Fatalf("单行作物 speed = %v, want 4", got)
	}
	// 再加南北相邻 → 行列齐全，减半为 2。
	w.SetBlock(x, groundY+1, z+1, wheat)
	if got := instance.cropGrowthSpeed(w, x, groundY+1, z, wheat); got != 2 {
		t.Fatalf("行列作物 speed = %v, want 2", got)
	}
}

// TestFarmlandMoistureNearWater 验证近水耕地随机刻回升到 7，且在无水
// 无作物时逐级衰减并最终退化为泥土。
func TestFarmlandMoistureNearWater(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	// 铺一块足够大的石头地面并清空上方，确保 4 格半径内没有自然水体。
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	for dx := -6; dx <= 6; dx++ {
		for dz := -6; dz <= 6; dz++ {
			w.SetBlock(x+dx, groundY, z+dz, stone)
			w.SetBlock(x+dx, groundY+1, z+dz, world.AirBlock)
		}
	}
	setFarmland(t, instance, x, groundY, z, 0)
	instance.registerFarmland(world.DimensionOverworld, x, groundY, z)
	water, ok := registry.BlockStateIDs["minecraft:water"]
	if !ok {
		t.Fatal("缺少水方块状态")
	}
	w.SetBlock(x+1, groundY, z, water)

	waitMoisture := func(want int, limit int, message string) {
		t.Helper()
		for i := 0; i < limit; i++ {
			instance.tickCrops()
			if farmlandAt(instance, x, groundY, z) == want {
				return
			}
		}
		t.Fatalf("%s（当前 moisture=%d）", message, farmlandAt(instance, x, groundY, z))
	}
	// 近水：随机刻直接把湿度设为 7（期望约 1365 tick）。
	waitMoisture(7, 200000, "近水耕地未升至湿度 7")

	// 移除水：湿度逐级衰减，最终退化为泥土。
	w.SetBlock(x+1, groundY, z, world.AirBlock)
	limit := 400000
	for i := 0; i < limit; i++ {
		instance.tickCrops()
		if name, ok := registry.BlockNameByState(w.BlockAt(x, groundY, z)); ok && name == "minecraft:dirt" {
			return
		}
	}
	t.Fatalf("无水无作物的耕地未退化为泥土（moisture=%d）", farmlandAt(instance, x, groundY, z))
}

// TestFarmlandWithCropStaysFarmland 验证上方有作物时干燥耕地不会退化为泥土。
func TestFarmlandWithCropStaysFarmland(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 20)
	w := instance.testWorld()
	setFarmland(t, instance, x, groundY, z, 0)
	instance.registerFarmland(world.DimensionOverworld, x, groundY, z)
	wheat, ok := registry.BlockStateIDs["minecraft:wheat"]
	if !ok {
		t.Fatal("缺少小麦方块状态")
	}
	w.SetBlock(x, groundY+1, z, wheat)

	for i := 0; i < 100000; i++ {
		instance.tickCrops()
		if name, ok := registry.BlockNameByState(w.BlockAt(x, groundY, z)); ok && name != "minecraft:farmland" {
			t.Fatalf("上方有作物时耕地不应退化：%s", name)
		}
	}
}

// TestTrampleFarmland 验证玩家落到耕地上的踩踏退化（原版 FarmBlock.fallOn）。
func TestTrampleFarmland(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	state := setFarmland(t, instance, x, groundY, z, 7)
	instance.registerFarmland(world.DimensionOverworld, x, groundY, z)
	top := float64(groundY) + 0.9375
	px, pz := float64(x)+0.5, float64(z)+0.5

	// 下落 0.4 格：不满足 > 0.5，不退化。
	instance.tryTrampleFarmland(world.DimensionOverworld, w, state, top, px, pz, 0.4)
	if name, _ := registry.BlockNameByState(w.BlockAt(x, groundY, z)); name != "minecraft:farmland" {
		t.Fatalf("小幅下落不应踩踏农田：%s", name)
	}
	// 下落 3 格：nextFloat() < 2.5 恒成立，必然退化。
	instance.tryTrampleFarmland(world.DimensionOverworld, w, state, top, px, pz, 3)
	if name, _ := registry.BlockNameByState(w.BlockAt(x, groundY, z)); name != "minecraft:dirt" {
		t.Fatalf("踩踏后应变为泥土：%s", name)
	}
	instance.farmMu.Lock()
	_, registered := instance.farmlands[containerKey{dim: world.DimensionOverworld, x: x, y: groundY, z: z}]
	instance.farmMu.Unlock()
	if registered {
		t.Fatal("踩踏后退化的耕地应注销随机刻登记")
	}
}

// TestMobFallingTramplesFarmland 验证生物寻路落到耕地时也会触发 fallOn。
func TestMobFallingTramplesFarmland(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 8)
	w := instance.testWorld()
	setFarmland(t, instance, x, groundY, z, 7)
	m := &mob{
		ID: 99, Kind: mobCow, Dim: world.DimensionOverworld,
		X: float64(x) + 1.5, Y: float64(groundY) + 4, Z: float64(z) + 0.5,
	}
	instance.entityMu.Lock()
	moved := instance.tryMoveMob(w, m, float64(x)+0.5, float64(z)+0.5)
	instance.entityMu.Unlock()
	if !moved {
		t.Fatal("生物应能落到 3 格下方的耕地")
	}
	if name, _ := registry.BlockNameByState(w.BlockAt(x, groundY, z)); name != "minecraft:dirt" {
		t.Fatalf("生物踩踏后应变为泥土：%s", name)
	}
}

// TestPlantCropReplacesShortGrass 验证作物可以替换目标位置的短草
// （原版 minecraft:replaceable 语义），而不是只接受空气。
func TestPlantCropReplacesShortGrass(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PlanterGrass")
	defer conn.Close()

	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	setFarmland(t, instance, x, groundY, z, 7)
	grass, ok := registry.BlockStateIDs["minecraft:short_grass"]
	if !ok {
		t.Fatal("缺少短草方块状态")
	}
	w.SetBlock(x, groundY+1, z, grass)
	player := activeSession(t, instance, "PlanterGrass")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:wheat_seeds", 5))
	wheat := registry.BlockStateIDs["minecraft:wheat"]

	sendUseItemOn(t, conn, x, groundY, z, 1)
	waitFor(t, func() bool { return w.BlockAt(x, groundY+1, z) == wheat }, "短草应被小麦替换")
}

// TestPlantCocoaOnJungleLog 验证可可豆只能贴在丛林原木水平侧面，
// 并保留正确的 facing；随机刻增长时 facing 不变。
func TestPlantCocoaOnJungleLog(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Cocoa")
	defer conn.Close()

	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	log, ok := registry.BlockStateIDs["minecraft:jungle_log"]
	if !ok {
		t.Fatal("缺少丛林原木方块状态")
	}
	if !w.SetBlock(x, groundY+1, z, log) || !w.SetBlock(x+1, groundY+1, z, world.AirBlock) {
		t.Fatal("布置可可豆测试方块失败")
	}
	player := activeSession(t, instance, "Cocoa")
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:cocoa_beans", 3))

	// 点击原木东侧：可可豆放在原木东边，facing 指向原木（west）。
	sendUseItemOn(t, conn, x, groundY+1, z, 5)
	defaultState := registry.BlockStateIDs[cocoaBlockName]
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok {
		t.Fatal("可可豆缺少状态区间")
	}
	want := r.Start + 2 // age=0、facing=west
	waitFor(t, func() bool { return w.BlockAt(x+1, groundY+1, z) == want }, "可可豆应放在丛林原木侧面")

	// 随机刻增长必须保留 facing。
	next := want
	for age := 0; age < 2; {
		candidate, grew := instance.cocoaRandomTick(next)
		if !grew {
			continue
		}
		next = candidate
		age++
	}
	gotAge, ok := registry.BlockStateAge(next)
	if !ok || gotAge != 2 {
		t.Fatalf("可可豆年龄 = %d ok=%v, want 2", gotAge, ok)
	}
	if int(next-r.Start)%4 != 2 {
		t.Fatalf("可可豆增长后 facing 改变：state=%d", next)
	}
}

// TestStemGrowsFruit 验证西瓜/南瓜茎 age=7 时会在相邻位置生成对应果实，
// 茎变为指向果实的 attached_stem；果实移除后茎恢复为 age=7。
func TestStemGrowsFruit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()

	x, groundY, z := farmTestSpot(t, instance)
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	for _, direction := range [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
		nx, nz := x+direction[0], z+direction[1]
		w.SetBlock(nx, groundY, nz, dirt)
		w.SetBlock(nx, groundY+1, nz, world.AirBlock)
	}
	stemDefault := registry.BlockStateIDs["minecraft:melon_stem"]
	stem, ok := registry.BlockStateWithAge(stemDefault, 7)
	if !ok || !w.SetBlock(x, groundY+1, z, stem) {
		t.Fatal("无法放置年龄 7 的西瓜茎")
	}
	key := containerKey{dim: world.DimensionOverworld, x: x, y: groundY + 1, z: z}
	placed := false
	attached := stem
	fruitX, fruitZ := 0, 0
	// 结果分支现在与原版一致，还要通过光照与 getGrowthSpeed 随机判定；
	// 单株茎在普通泥土上的成功概率约 1/104，循环 2000 次避免测试抖动。
	for attempt := 0; attempt < 2000 && !placed; attempt++ {
		next, ok := instance.tryGrowStemFruit(w, key, stem)
		if ok {
			attached = next
			placed = true
		}
	}
	if !placed {
		t.Fatal("西瓜茎未在相邻位置生成西瓜")
	}
	found := false
	for _, direction := range [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
		if w.BlockAt(x+direction[0], groundY+1, z+direction[1]) == registry.BlockStateIDs["minecraft:melon"] {
			fruitX, fruitZ = x+direction[0], z+direction[1]
			found = true
		}
	}
	if !found {
		t.Fatal("相邻位置没有西瓜方块")
	}
	if name := blockNameOfState(attached); name != "minecraft:attached_melon_stem" {
		t.Fatalf("结果后茎应为 attached_melon_stem，实际 %q", name)
	}
	if !w.SetBlock(x, groundY+1, z, attached) {
		t.Fatal("无法写入 attached 茎")
	}
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, groundY+1, z, int32(attached))
	w.SetBlock(fruitX, groundY+1, fruitZ, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, fruitX, groundY+1, fruitZ, int32(world.AirBlock))
	if got := w.BlockAt(x, groundY+1, z); got != stem {
		t.Fatalf("果实移除后茎未恢复：%d, want %d", got, stem)
	}
}

// TestPlantPitcherReplacesTallGrass 验证瓶子草可以覆盖高草/大型蕨的上下两格，
// 不再残留上半格。原版 replaceable 标签包含这两种双格植物。
func TestPlantPitcherReplacesTallGrass(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()
	x, groundY, z := farmTestSpot(t, instance)
	setFarmland(t, instance, x, groundY, z, 7)
	farmland := w.BlockAt(x, groundY, z)

	base, err := registry.BlockStateID("minecraft:tall_grass")
	if err != nil {
		t.Fatal(err)
	}
	// tall_grass 状态区间：start=upper，start+1=lower。
	if !w.SetBlock(x, groundY+1, z, base+1) || !w.SetBlock(x, groundY+2, z, base) {
		t.Fatal("放置高草失败")
	}

	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "PitcherGrass"}
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:pitcher_pod", 1))
	use := protocol.UseItemOn{X: x, Y: groundY, Z: z, Direction: 1}
	if !instance.tryFarmUse(player, w, use, farmland) {
		t.Fatal("高草上的瓶子草种植失败")
	}
	lower := w.BlockAt(x, groundY+1, z)
	upper := w.BlockAt(x, groundY+2, z)
	if name, _ := registry.BlockNameByState(lower); name != pitcherCropName {
		t.Fatalf("下半格 = %q, want pitcher_crop", name)
	}
	if name, _ := registry.BlockNameByState(upper); name != pitcherCropName {
		t.Fatalf("上半格 = %q, want pitcher_crop", name)
	}
	if isUpper, ok := registry.BlockStateCropUpperHalf(upper); !ok || !isUpper {
		t.Fatal("上半格状态错误")
	}
	if count := player.inventory.Get(item.SlotHotbarStart).Count; count != 0 {
		t.Fatalf("种植后瓶子草种子 = %d, want 0", count)
	}
}

// TestPlantAndGrowPitcherCrop 验证双格瓶子草的种植、上下半格同步与随机刻增长。
func TestPlantAndGrowPitcherCrop(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()
	x, groundY, z := farmTestSpot(t, instance)
	setFarmland(t, instance, x, groundY, z, 7)
	farmland := w.BlockAt(x, groundY, z)

	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Pitcher"}
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:pitcher_pod", 2))
	use := protocol.UseItemOn{X: x, Y: groundY, Z: z, Direction: 1}
	if !instance.tryFarmUse(player, w, use, farmland) {
		t.Fatal("瓶子草种植失败")
	}
	lower := w.BlockAt(x, groundY+1, z)
	upper := w.BlockAt(x, groundY+2, z)
	if name, _ := registry.BlockNameByState(lower); name != pitcherCropName {
		t.Fatalf("下半格 = %q, want pitcher_crop", name)
	}
	if isUpper, ok := registry.BlockStateCropUpperHalf(lower); !ok || isUpper {
		t.Fatal("下半格状态不是 lower")
	}
	if isUpper, ok := registry.BlockStateCropUpperHalf(upper); !ok || !isUpper {
		t.Fatal("上半格状态不是 upper")
	}
	if count := player.inventory.Get(item.SlotHotbarStart).Count; count != 1 {
		t.Fatalf("种植后瓶子草种子 = %d, want 1", count)
	}

	nextLower, nextUpper, grew := uint16(0), uint16(0), false
	for attempt := 0; attempt < 1000 && !grew; attempt++ {
		nextLower, nextUpper, grew = instance.pitcherRandomTick(w, x, groundY+1, z, lower)
	}
	if !grew {
		t.Fatal("瓶子草随机刻未增长")
	}
	if age, ok := registry.BlockStateAge(nextLower); !ok || age != 1 {
		t.Fatalf("增长后下半格 age = %d ok=%v, want 1", age, ok)
	}
	if age, ok := registry.BlockStateAge(nextUpper); !ok || age != 1 {
		t.Fatalf("增长后上半格 age = %d ok=%v, want 1", age, ok)
	}
	if isUpper, ok := registry.BlockStateCropUpperHalf(nextLower); !ok || isUpper {
		t.Fatal("增长后下半格状态错误")
	}
	if isUpper, ok := registry.BlockStateCropUpperHalf(nextUpper); !ok || !isUpper {
		t.Fatal("增长后上半格状态错误")
	}
}

func TestSugarCaneCanSurviveAndGrow(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 10, 90, 10
	w.SetBlock(x, y-1, z, world.GrassBlock)
	w.SetBlock(x+1, y-1, z, world.WaterBlock)
	state := registry.BlockStateIDs[sugarCaneBlockName]
	if !sugarCaneCanSurvive(w, x, y, z) {
		t.Fatal("sugar cane should survive next to water")
	}
	w.SetBlock(x, y, z, state)
	if !isGrowableCropState(state) {
		t.Fatal("sugar cane was not registered as growable")
	}
	top, ok := registry.BlockStateWithAge(state, 15)
	if !ok {
		t.Fatal("sugar cane age state missing")
	}
	w.SetBlock(x, y, z, top)
	instance.tickSugarCaneAt(w, containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}, top)
	if got := w.BlockAt(x, y+1, z); got != state {
		t.Fatalf("new sugar cane above = %d, want %d", got, state)
	}
	age, ok := registry.BlockStateAge(w.BlockAt(x, y, z))
	if !ok || age != 0 {
		t.Fatalf("sugar cane reset age=%d ok=%v, want 0", age, ok)
	}
}

func TestSugarCaneBoneMealGrowsTop(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 11, 90, 11
	w.SetBlock(x, y-1, z, world.GrassBlock)
	w.SetBlock(x+1, y-1, z, world.WaterBlock)
	state := registry.BlockStateIDs[sugarCaneBlockName]
	w.SetBlock(x, y, z, state)
	if !instance.applyBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, state) {
		t.Fatal("bone meal did not grow sugar cane")
	}
	if got := w.BlockAt(x, y+1, z); got != state {
		t.Fatalf("sugar cane above = %d, want %d", got, state)
	}
}

// TestMobFarmlandTrampleFallVsWalk 验证生物踩踏耕地严格区分下落与行走，
// 修正 15/16 高度耕地定位，并遵守 mob_griefing 与小型/幼体生物体积门槛。
func TestMobFarmlandTrampleFallVsWalk(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })

	w := instance.worldFor(world.DimensionOverworld)
	farmland, ok := registry.FarmlandStateWithMoisture(7)
	if !ok {
		t.Fatal("missing farmland state")
	}
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	bx, fy, bz := 10, 64, 10
	for dy := 1; dy <= 5; dy++ {
		w.SetBlock(bx, fy+dy, bz, world.AirBlock)
	}
	w.SetBlock(bx, fy, bz, farmland)

	// 1. 平地行走（高度差 0）：不踩坏耕地。
	cow := instance.addMob(world.DimensionOverworld, mobCow, float64(bx)-0.5, float64(fy)+15.0/16.0, float64(bz)+0.5)
	instance.entityMu.Lock()
	moved := instance.tryMoveMob(w, cow, float64(bx)+0.5, float64(bz)+0.5)
	instance.entityMu.Unlock()
	if !moved {
		t.Fatal("cow walk onto farmland failed")
	}
	if got := w.BlockAtNoLoad(bx, fy, bz); got != farmland {
		t.Fatalf("平地行走不应踩坏耕地，got=%d want=%d", got, farmland)
	}

	// 2. 小型生物（鸡）高处下落：体积 <= 0.512，不踩坏耕地。
	chicken := instance.addMob(world.DimensionOverworld, mobChicken, float64(bx)-0.5, float64(fy)+3.0, float64(bz)+0.5)
	instance.entityMu.Lock()
	_ = instance.tryMoveMob(w, chicken, float64(bx)+0.5, float64(bz)+0.5)
	instance.entityMu.Unlock()
	if got := w.BlockAtNoLoad(bx, fy, bz); got != farmland {
		t.Fatalf("鸡下落不应踩坏耕地，got=%d want=%d", got, farmland)
	}

	// 3. mob_griefing=false 时成年牛下落：不踩坏耕地。
	instance.rules.mobGriefing.Store(false)
	cowNoGrief := instance.addMob(world.DimensionOverworld, mobCow, float64(bx)-0.5, float64(fy)+3.0, float64(bz)+0.5)
	instance.entityMu.Lock()
	_ = instance.tryMoveMob(w, cowNoGrief, float64(bx)+0.5, float64(bz)+0.5)
	instance.entityMu.Unlock()
	if got := w.BlockAtNoLoad(bx, fy, bz); got != farmland {
		t.Fatalf("mob_griefing=false 不应踩坏耕地，got=%d want=%d", got, farmland)
	}

	// 4. mob_griefing=true 且成年牛从 2.5 格高处下落（fall-0.5 > 1.0 必触发）：退化为泥土。
	instance.rules.mobGriefing.Store(true)
	cowFall := instance.addMob(world.DimensionOverworld, mobCow, float64(bx)-0.5, float64(fy)+3.0, float64(bz)+0.5)
	instance.entityMu.Lock()
	moved = instance.tryMoveMob(w, cowFall, float64(bx)+0.5, float64(bz)+0.5)
	instance.entityMu.Unlock()
	if !moved {
		t.Fatal("cow fall onto farmland failed")
	}
	if got := w.BlockAtNoLoad(bx, fy, bz); got != dirt {
		t.Fatalf("成年牛高处下落应踩坏耕地为泥土，got=%d want=%d", got, dirt)
	}
}
