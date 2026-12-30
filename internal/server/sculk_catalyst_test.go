//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 幽匿催化剂蔓延（1.21.11）回归测试。
//
// 原版依据（server.jar 1.21.11 反编译 + Mojang server mappings）：
//   - SculkSpreader.createLevelSpreader() =
//     new SculkSpreader(false, #sculk_replaceable, 10, 4, 10, 5)；
//   - ChargeCursor 初始 pos = 死亡位置向上 0.5 格所在方块；
//   - attemptSpreadVein 先在死亡格铺 sculk_vein，SculkVeinBlock 再把它
//     朝向的 #sculk_replaceable 方块转换成 sculk（每次 1 charge）；
//   - SculkBlock.getRandomGrowthState：random(11)==0 生长
//     can_summon=false 的 sculk_shrieker，否则生长 sculk_sensor；
//   - SculkBlock.getDecayPenalty 按到催化剂距离平方衰减；
//   - 8 格内的催化剂会消费死亡经验，使 LivingEntity.skipDropExperience()
//     生效（dropMobLoot 返回值报告该情况）。

// placeSculkCatalystTestBlock 放置方块默认状态并断言成功。
func placeSculkCatalystTestBlock(t *testing.T, w *world.World, x, y, z int, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块默认状态：%s", name)
	}
	if !w.SetBlock(x, y, z, state) {
		t.Fatalf("放置 %s 失败：(%d,%d,%d)", name, x, y, z)
	}
	return state
}

// sculkCatalystTestSetup 在测试平台中心放置催化剂，返回平台中心与地面 Y。
func sculkCatalystTestSetup(t *testing.T, instance *Server) (*world.World, int, int, int) {
	t.Helper()
	w := instance.testWorld()
	baseX, _, baseZ := redstoneBase(instance)
	groundY := hopperTestPad(t, instance, baseX, baseZ, 6)
	placeSculkCatalystTestBlock(t, w, baseX+3, groundY+1, baseZ, sculkCatalystBlockName)
	return w, baseX, groundY, baseZ
}

// TestSculkCatalystBloomConvertsBlocksAndPlacesVeins 验证一次死亡 bloom：
// 死亡格铺出脉络、下方 stone 被转换成 sculk，且非 #sculk_replaceable 方块
// （bedrock）保持原样。
func TestSculkCatalystBloomConvertsBlocksAndPlacesVeins(t *testing.T) {
	instance := newHopperTestServer(t)
	w, x, groundY, z := sculkCatalystTestSetup(t, instance)
	// hopperTestPad 的地面顶面是 groundY；死亡实体脚部在 groundY+1。
	deathY := groundY + 1
	// 死位高度放一块 bedrock：它不在 #sculk_replaceable 中，不能被转换。
	bedrock := placeSculkCatalystTestBlock(t, w, x+1, deathY, z, "minecraft:bedrock")

	if !instance.bloomSculkCatalyst(world.DimensionOverworld,
		float64(x)+0.5, float64(deathY), float64(z)+0.5, 8) {
		t.Fatal("死亡位置 8 格内存在催化剂，bloomSculkCatalyst = false")
	}

	if got := w.BlockAt(x, groundY, z); got == world.AirBlock {
		t.Fatal("死亡格下方的 stone 未被转换成 sculk")
	} else if name, _ := registry.BlockNameByState(got); name != sculkBlockName {
		t.Fatalf("死亡格下方方块 = %s, want %s", name, sculkBlockName)
	}

	if got := w.BlockAt(x+1, deathY, z); got != bedrock {
		t.Fatalf("非 #sculk_replaceable 的 bedrock 被改写：%d -> %d", bedrock, got)
	}

	foundVein := false
	for dx := -3; dx <= 3 && !foundVein; dx++ {
		for dy := -2; dy <= 3 && !foundVein; dy++ {
			for dz := -3; dz <= 3; dz++ {
				state := w.BlockAt(x+dx, deathY+dy, z+dz)
				if name, _ := registry.BlockNameByState(state); name == sculkVeinBlockName {
					foundVein = true
					break
				}
			}
		}
	}
	if !foundVein {
		t.Fatal("bloom 未在催化剂周围铺出 sculk_vein")
	}
}

// TestSculkCatalystBloomRequiresCatalyst 验证没有催化剂时不消费经验、不写方块。
func TestSculkCatalystBloomRequiresCatalyst(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, _, baseZ := redstoneBase(instance)
	groundY := hopperTestPad(t, instance, baseX, baseZ, 6)
	deathY := groundY + 1
	before := w.BlockAt(baseX, groundY, baseZ)
	if instance.bloomSculkCatalyst(world.DimensionOverworld,
		float64(baseX)+0.5, float64(deathY), float64(baseZ)+0.5, 8) {
		t.Fatal("范围内没有催化剂，bloomSculkCatalyst = true")
	}
	if got := w.BlockAt(baseX, groundY, baseZ); got != before {
		t.Fatalf("没有催化剂时方块被改写：%d -> %d", before, got)
	}
}

// TestDropMobLootReportsSculkChargeConsumption 验证 dropMobLoot 在催化剂范围内
// 返回 true（经验被转换成 sculk charge，调用方不再生成经验球）；范围外 false。
func TestDropMobLootReportsSculkChargeConsumption(t *testing.T) {
	instance := newHopperTestServer(t)
	_, x, groundY, z := sculkCatalystTestSetup(t, instance)
	deathY := groundY + 1
	if !instance.dropMobLoot(mobZombie, world.DimensionOverworld,
		float64(x)+0.5, float64(deathY), float64(z)+0.5, 0, false, true) {
		t.Fatal("催化剂范围内的僵尸死亡应报告 sculk charge 消费")
	}

	// 远离催化剂：同一区块内、8 格外且没有催化剂的位置。
	farX := x + 12
	if instance.dropMobLoot(mobZombie, world.DimensionOverworld,
		float64(farX)+0.5, float64(deathY), float64(z)+0.5, 0, false, true) {
		t.Fatal("催化剂范围外不应报告 sculk charge 消费")
	}
}

// TestSculkVeinStateLayout 验证按 blocks.json 排列构造的 sculk_vein 状态与
// 生成数据一致（状态 24969 = 全 true + waterlogged=true，25096 = 默认）。
func TestSculkVeinStateLayout(t *testing.T) {
	var none [6]bool
	state, ok := sculkVeinStateFor(none, false)
	if !ok {
		t.Fatal("sculkVeinStateFor(none,false) 失败")
	}
	if want, ok := registry.BlockStateIDs[sculkVeinBlockName]; !ok || state != want {
		t.Fatalf("sculk_vein 默认状态 = %d, want %d", state, want)
	}

	var all [6]bool
	for i := range all {
		all[i] = true
	}
	state, ok = sculkVeinStateFor(all, true)
	if !ok || state != 24969 {
		t.Fatalf("全朝向 + waterlogged 的 sculk_vein 状态 = %d ok=%v, want 24969", state, ok)
	}
	faces, waterlogged, ok := sculkVeinFaces(state)
	if !ok || !waterlogged {
		t.Fatalf("sculkVeinFaces(%d) = %v waterlogged=%v ok=%v", state, faces, waterlogged, ok)
	}
	for i, face := range faces {
		if !face {
			t.Fatalf("sculk_vein 朝向 %d 应为 true", i)
		}
	}
}

// TestSculkGrowthStateFor 验证生长状态：random(11)==0 为 can_summon=false 的
// sculk_shrieker，其余为 sculk_sensor。
func TestSculkGrowthStateFor(t *testing.T) {
	shrieker, ok := sculkGrowthStateFor(0, false)
	if !ok {
		t.Fatal("sculkGrowthStateFor(0) 失败")
	}
	canSummon, shrieking, waterlogged, ok := sculkShriekerFlags(shrieker)
	if !ok || canSummon || shrieking || waterlogged {
		t.Fatalf("生长尖啸者 = canSummon=%v shrieking=%v waterlogged=%v ok=%v, want false/false/false",
			canSummon, shrieking, waterlogged, ok)
	}

	sensor, ok := sculkGrowthStateFor(1, false)
	if !ok {
		t.Fatal("sculkGrowthStateFor(1) 失败")
	}
	if name, _ := registry.BlockNameByState(sensor); name != sculkSensorBlockName {
		t.Fatalf("非 0 roll 生长方块 = %s, want %s", name, sculkSensorBlockName)
	}
	phase, ok := sculkSensorPhaseOf(sensor)
	if !ok || phase != sculkSensorInactive {
		t.Fatalf("生长传感器相位 = %v ok=%v, want inactive", phase, ok)
	}
}

// TestSculkCatalystDecayPenalty 验证 SculkBlock.getDecayPenalty 公式。
func TestSculkCatalystDecayPenalty(t *testing.T) {
	tests := []struct {
		charge   int
		distance float64
		want     int
	}{
		{100, 4, 1},
		{100, 8, 2},
		{100, 24, 50},
		{1, 24, 1},
		{0, 24, 0},
	}
	for _, tc := range tests {
		if got := sculkCatalystDecayPenalty(tc.charge, tc.distance); got != tc.want {
			t.Errorf("sculkCatalystDecayPenalty(%d, %v) = %d, want %d",
				tc.charge, tc.distance, got, tc.want)
		}
	}
}

// TestSculkCatalystChargeForMob 验证死亡经验到 charge 的换算：幼年生物
// shouldDropExperience=false，不产生 charge。
func TestSculkCatalystChargeForMob(t *testing.T) {
	if got := sculkCatalystChargeForMob(mobZombie, false); got != int(mobKinds[mobZombie].experience) {
		t.Fatalf("成年僵尸 charge = %d, want %d", got, mobKinds[mobZombie].experience)
	}
	if got := sculkCatalystChargeForMob(mobZombie, true); got != 0 {
		t.Fatalf("幼年僵尸 charge = %d, want 0", got)
	}
	if got := sculkCatalystChargeForMob(mobBat, false); got != 0 {
		t.Fatalf("经验为 0 的蝙蝠 charge = %d, want 0", got)
	}
}

// TestSculkCursorCoralAndFrostedIcePersistence 验证幽匿催发体游标、珊瑚死亡计划刻
// 与冰霜行者霜冰老化的持久化保存、重载恢复及继续推进。
func TestSculkCursorCoralAndFrostedIcePersistence(t *testing.T) {
	worldDir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = worldDir
	cfg.SpawnMonsters = false

	srv1, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w1 := srv1.testWorld()

	// 1) 幽匿催发体游标
	srv1.enqueueSculkCursor(sculkCursorRecord{
		Dimension: world.DimensionOverworld.Name(),
		Catalyst:  [3]int{4, 64, 4},
		Pos:       [3]int{5, 64, 4},
		Charge:    25,
		Decay:     1,
		NilFaces:  true,
	})
	// 2) 珊瑚脱水死亡计划刻
	liveCoral := registry.BlockStateIDs["minecraft:tube_coral_block"]
	if !w1.SetBlock(6, 65, 6, liveCoral) {
		t.Fatal("放置活珊瑚失败")
	}
	srv1.scheduleRedstoneTick(world.DimensionOverworld, [3]int{6, 65, 6}, 3)
	// 3) 霜冰老化计划刻
	frosted0, ok := frostedIceStateOfAge(0)
	if !ok || !w1.SetBlock(8, 65, 8, frosted0) {
		t.Fatal("放置霜冰失败")
	}
	srv1.trackServerFrostedIce(containerKey{dim: world.DimensionOverworld, x: 8, y: 65, z: 8}, 2)

	if err := srv1.saveLevelState(); err != nil {
		t.Fatalf("saveLevelState: %v", err)
	}
	if err := w1.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	w1.Close()

	// 重载并验证三者均被恢复且能继续到期结算
	srv2, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.testWorld().Close()
	w2 := srv2.testWorld()
	if _, err := w2.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	if err := srv2.loadLevelState(); err != nil {
		t.Fatalf("loadLevelState: %v", err)
	}

	if got := len(srv2.snapshotSculkCursors()); got != 1 {
		t.Fatalf("恢复后的幽匿游标数量 = %d, want 1", got)
	}
	if got := len(srv2.snapshotCoralDeathTicks()); got != 1 {
		t.Fatalf("恢复后的珊瑚死亡计划刻数量 = %d, want 1", got)
	}
	if got := len(srv2.snapshotFrostedIceTicks()); got != 1 {
		t.Fatalf("恢复后的霜冰老化计划刻数量 = %d, want 1", got)
	}

	// 推进红石刻直至珊瑚脱水死亡
	for i := 0; i < 4; i++ {
		srv2.tickRedstone()
	}
	deadCoral := registry.BlockStateIDs["minecraft:dead_tube_coral_block"]
	if got := w2.BlockAt(6, 65, 6); got != deadCoral {
		t.Fatalf("重载后珊瑚未按计划刻死亡: got %d, want %d", got, deadCoral)
	}
	// 推进霜冰老化刻：2 tick 到期后由服务端队列结算（暗处重排 20–40 tick，亮处推进老化等级）
	for i := 0; i < 2; i++ {
		srv2.tickFrostWalkerIce(nil)
	}
	afterTicks := srv2.snapshotFrostedIceTicks()
	if len(afterTicks) != 1 || afterTicks[0].Remaining < frostWalkerIceStepMin {
		t.Fatalf("重载后霜冰计划刻未按预期到期并重排: %+v", afterTicks)
	}
}

// TestSculkCatalystAsyncBloomPlayerArmorStandArrowAndAdvancement 验证：
//  1. 幽匿催发体 bloom=true 动画状态在 8 tick 后自动恢复 bloom=false；
//  2. 无界异步游标队列可接纳超过 256 条游标并在后续 tick 中持续推进；
//  3. 玩家死亡（抑制经验球并授予击杀者进度）、盔甲架破坏与爆炸（含 doMobLoot=false）均可触发催发体。
func TestSculkCatalystAsyncBloomPlayerArmorStandArrowAndAdvancement(t *testing.T) {
	instance := newHopperTestServer(t)
	w, x, groundY, z := sculkCatalystTestSetup(t, instance)
	catX, catY, catZ := x+3, groundY+1, z

	bloomTrue, okT := sculkCatalystBloomState(true)
	bloomFalse, okF := sculkCatalystBloomState(false)
	if !okT || !okF || bloomTrue == bloomFalse {
		t.Fatalf("sculkCatalystBloomState invalid: true=%d(%v) false=%d(%v)", bloomTrue, okT, bloomFalse, okF)
	}

	// 1) 触发 bloom → bloom=true，8 tick 后恢复 bloom=false
	if !instance.bloomSculkCatalyst(world.DimensionOverworld, float64(x)+0.5, float64(groundY+1), float64(z)+0.5, 5) {
		t.Fatal("expected catalyst bloom near death site")
	}
	if got := w.BlockAtNoLoad(catX, catY, catZ); got != bloomTrue {
		t.Fatalf("catalyst state after bloom = %d, want bloom=true (%d)", got, bloomTrue)
	}
	for i := 0; i < sculkCatalystBloomTicks-1; i++ {
		instance.tickSculk()
		if got := w.BlockAtNoLoad(catX, catY, catZ); got != bloomTrue {
			t.Fatalf("tick %d: catalyst reverted early to %d", i+1, got)
		}
	}
	instance.tickSculk()
	if got := w.BlockAtNoLoad(catX, catY, catZ); got != bloomFalse {
		t.Fatalf("after %d ticks: catalyst state = %d, want bloom=false (%d)", sculkCatalystBloomTicks, got, bloomFalse)
	}

	// 2) 无界异步游标队列（> 256 条不截断）
	for i := 0; i < 300; i++ {
		instance.enqueueSculkCursor(sculkCursorRecord{
			Dimension: world.DimensionOverworld.Name(),
			Catalyst:  [3]int{catX, catY, catZ},
			Pos:       [3]int{x, groundY, z},
			Charge:    1,
			Decay:     1,
			NilFaces:  true,
		})
	}
	if snap := instance.snapshotSculkCursors(); len(snap) < 300 {
		t.Fatalf("unbounded cursor queue truncated: got %d, want >= 300", len(snap))
	}
	instance.tickSculkCatalystCursors()

	// 3) 盔甲架破坏触发 bloom 动画（charge=0）
	stand := instance.addMob(world.DimensionOverworld, mobArmorStand, float64(x)+1.5, float64(groundY+1), float64(z)+0.5)
	if stand == nil {
		t.Fatal("failed to spawn armor stand")
	}
	attacker := &session{server: instance, writer: io.Discard, name: "SculkKiller", entityID: 501, uuid: [16]byte{51}}
	attacker.joined.Store(true)
	attacker.setDimension(world.DimensionOverworld)
	attacker.setPlayerPosition(float64(x)+1.5, float64(groundY+1), float64(z)+1.5, 0, 0)
	attacker.gameMode.Store(uint32(config.GameModeSurvival))
	instance.mu.Lock()
	instance.players[attacker.uuid] = attacker
	instance.mu.Unlock()

	instance.handleAttack(attacker, stand.ID)
	if got := w.BlockAtNoLoad(catX, catY, catZ); got != bloomTrue {
		t.Fatalf("armor stand break should set catalyst bloom=true (%d), got %d", bloomTrue, got)
	}
	for i := 0; i < sculkCatalystBloomTicks; i++ {
		instance.tickSculk()
	}

	// 4) 玩家死亡：抑制经验球掉落 + 触发催发体 + 授予击杀者 It Spreads 进度
	if err := instance.registerAdvancementJSON("minecraft:adventure/kill_mob_near_sculk_catalyst",
		[]byte(vanilla12111AdvancementJSONs["minecraft:adventure/kill_mob_near_sculk_catalyst"])); err != nil {
		t.Fatalf("registerAdvancementJSON: %v", err)
	}
	victim := &session{server: instance, writer: io.Discard, name: "SculkVictim", entityID: 502, uuid: [16]byte{52}}
	victim.joined.Store(true)
	victim.setDimension(world.DimensionOverworld)
	victim.setPlayerPosition(float64(x)+1.5, float64(groundY+1), float64(z)+0.5, 0, 0)
	victim.gameMode.Store(uint32(config.GameModeSurvival))
	victim.setExperience(500)
	instance.mu.Lock()
	instance.players[victim.uuid] = victim
	instance.mu.Unlock()

	instance.xpOrbsEnabled = true
	orbsBefore := len(instance.xpOrbs)
	instance.damagePlayer(victim, 25, attacker.name, attacker.entityID, instance.magicDamageTypeID, nil)
	if got := w.BlockAtNoLoad(catX, catY, catZ); got != bloomTrue {
		t.Fatalf("player death should trigger catalyst bloom=true (%d), got %d", bloomTrue, got)
	}
	if len(instance.xpOrbs) != orbsBefore {
		t.Fatalf("catalyst should suppress player death XP orbs: before=%d after=%d", orbsBefore, len(instance.xpOrbs))
	}
	if !instance.advancementCompleted(attacker, "minecraft:adventure/kill_mob_near_sculk_catalyst") {
		t.Fatal("killer should earn minecraft:adventure/kill_mob_near_sculk_catalyst on player death near catalyst")
	}

	// 5) 爆炸击杀（即使 doMobLoot=false）仍触发催发体
	for i := 0; i < sculkCatalystBloomTicks; i++ {
		instance.tickSculk()
	}
	instance.rules.doMobLoot.Store(false)
	defer instance.rules.doMobLoot.Store(true)
	zomb := instance.addMob(world.DimensionOverworld, mobZombie, float64(x)+1.5, float64(groundY+1), float64(z)+0.5)
	if zomb == nil {
		t.Fatal("failed to spawn zombie")
	}
	zomb.Health = 1
	instance.damageMobsInExplosion(world.DimensionOverworld, float64(x)+1.5, float64(groundY+1), float64(z)+0.5, 4, 40, false)
	if got := w.BlockAtNoLoad(catX, catY, catZ); got != bloomTrue {
		t.Fatalf("explosion kill with doMobLoot=false should still bloom catalyst: got %d, want %d", got, bloomTrue)
	}
}
