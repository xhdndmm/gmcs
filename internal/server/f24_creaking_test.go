//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f24CreakingJoinedArena 启动一台完整测试服务器（玩家已登录、区块已加载），
// 在出生点清出平地并返回玩家。需要 tickMobs 看到真实玩家的用例使用它。
func f24CreakingJoinedArena(t *testing.T, spawnMonsters bool) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = spawnMonsters
	instance, _ := joinServer(t, cfg, "F24Creak")
	player := findSession(t, instance, "F24Creak")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	flattenTestArea(instance, int(x), int(y), int(z), 8)
	player.setPlayerPosition(x, y, z, 0, 0)
	return instance, player
}

// f24CreakingFindMob 返回第一只指定种类的存活生物（测试辅助）。
func f24CreakingFindMob(instance *Server, kind mobKind) *mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, m := range instance.mobs {
		if m.Kind == kind && !m.Dead {
			return m
		}
	}
	return nil
}

// f24CreakingPlaceHeartWithLogs 在 (x,y,z) 放一颗处于 awake 的鸣骇者心脏，
// 六个方向都放同轴 pale_oak_log，使心脏在夜晚保持 awake。
func f24CreakingPlaceHeartWithLogs(t *testing.T, instance *Server, x, y, z int) uint16 {
	t.Helper()
	w := instance.testWorld()
	heartState, ok := registry.BlockStateIDs[creakingHeartBlockName]
	if !ok {
		t.Fatal("缺少 creaking_heart 状态")
	}
	heartState, ok = creakingHeartStateWith(heartState, 2)
	if !ok {
		t.Fatal("无法构造 awake 心脏状态")
	}
	logState, ok := registry.PlacementAxis["minecraft:pale_oak_log"]
	if !ok {
		t.Fatal("缺少 pale_oak_log 状态")
	}
	if !w.SetBlock(x, y, z, heartState) {
		t.Fatal("放置心脏失败")
	}
	for _, offset := range [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
		if !w.SetBlock(x+offset[0], y+offset[1], z+offset[2], logState[1]) {
			t.Fatalf("放置心脏周围原木失败：%v", offset)
		}
	}
	return heartState
}

// TestF24CreakingHeartBindingSurvivesReload 验证绑定关系由已保存的心脏方块
// 状态与鸣骇者位置恢复，而不是依赖新增的 entities.json 字段。
func TestF24CreakingHeartBindingSurvivesReload(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	// 固定为白昼，确保心脏在 bind 后写回 dormant(1)，同时验证该状态随区块恢复。
	first.worldAge.Store(6000)
	groundY := hopperTestPad(t, first, 8, 8, 6)
	w := first.testWorld()
	heartState, ok := registry.BlockStateIDs[creakingHeartBlockName]
	if !ok {
		t.Fatal("缺少 creaking_heart 状态")
	}
	heartState, ok = creakingHeartStateWith(heartState, 2)
	if !ok || !w.SetBlock(8, groundY+1, 8, heartState) {
		t.Fatal("放置 awake 心脏失败")
	}
	creaking := first.addMob(world.DimensionOverworld, mobCreaking, 9.5, float64(groundY+1), 8.5)
	if creaking == nil {
		t.Fatal("生成鸣骇者失败")
	}
	first.entityMu.Lock()
	bound := creaking.HasHeart
	creaking.X = 8.5
	creaking.Z = 30.5 // 22 格：仍在 34 格绑定边界内，超出 16 格生成半径
	first.entityMu.Unlock()
	if !bound {
		t.Fatal("初始鸣骇者未绑定心脏")
	}
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	// 模拟区块按需加载：先触碰心脏所在列，再让 20 tick 的心脏恢复节拍运行。
	if state := second.testWorld().BlockAt(8, groundY+1, 8); state == world.AirBlock {
		t.Fatal("重载后心脏方块丢失")
	}
	if state, ok := creakingHeartStateOf(second.testWorld().BlockAt(8, groundY+1, 8)); !ok || state != 1 {
		t.Fatalf("重载后心脏状态 = %d ok=%v, want dormant(1)", state, ok)
	}
	for i := 0; i < creakingHeartUpdateInterval*3; i++ {
		second.tick()
	}
	restored := f24CreakingFindMob(second, mobCreaking)
	if restored == nil {
		t.Fatal("重载后鸣骇者丢失")
	}
	second.entityMu.Lock()
	hasHeart := restored.HasHeart
	heartX, heartY, heartZ := restored.HeartX, restored.HeartY, restored.HeartZ
	boundID := second.creakingHearts[containerKey{dim: world.DimensionOverworld, x: 8, y: groundY + 1, z: 8}]
	second.entityMu.Unlock()
	if !hasHeart || heartX != 8 || heartY != groundY+1 || heartZ != 8 {
		t.Fatalf("重载后绑定 = (%d,%d,%d) hasHeart=%v, want (8,%d,8)", heartX, heartY, heartZ, hasHeart, groundY+1)
	}
	if boundID != restored.ID {
		t.Fatalf("重载后心脏绑定表 ID=%d, want %d", boundID, restored.ID)
	}
}

// TestF24CreakingHeartBindingBoundaries 验证一个心脏只绑定一只鸣骇者、破坏
// 心脏只结算绑定者，以及超过 34 格时解除绑定。
func TestF24CreakingHeartBindingBoundaries(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	w := instance.testWorld()
	heartState, ok := registry.BlockStateIDs[creakingHeartBlockName]
	if !ok {
		t.Fatal("缺少 creaking_heart 状态")
	}
	heartState, ok = creakingHeartStateWith(heartState, 2)
	if !ok || !w.SetBlock(8, groundY+1, 8, heartState) {
		t.Fatal("放置 awake 心脏失败")
	}
	first := instance.addMob(world.DimensionOverworld, mobCreaking, 9.5, float64(groundY+1), 8.5)
	second := instance.addMob(world.DimensionOverworld, mobCreaking, 9.5, float64(groundY+1), 8.5)
	if first == nil || second == nil {
		t.Fatal("生成鸣骇者失败")
	}
	instance.entityMu.Lock()
	firstBound, secondBound := first.HasHeart, second.HasHeart
	instance.entityMu.Unlock()
	if !firstBound || secondBound {
		t.Fatalf("同一心脏绑定状态 = first:%v second:%v, want first 绑定、second 未绑定", firstBound, secondBound)
	}

	instance.removeBlockAndBroadcast(world.DimensionOverworld, w, 8, groundY+1, 8, heartState)
	instance.entityMu.Lock()
	firstDead, secondDead := first.Dead, second.Dead
	instance.entityMu.Unlock()
	if !firstDead {
		t.Fatal("破坏心脏后绑定鸣骇者未死亡")
	}
	if secondDead {
		t.Fatal("破坏心脏杀死了未绑定的鸣骇者")
	}

	// 距离边界：把唯一绑定者移到 35 格外，下一 tick 应解除绑定。
	distanceInstance := newHopperTestServer(t)
	distanceGroundY := hopperTestPad(t, distanceInstance, 8, 8, 6)
	distanceWorld := distanceInstance.testWorld()
	if !distanceWorld.SetBlock(8, distanceGroundY+1, 8, heartState) {
		t.Fatal("放置距离测试心脏失败")
	}
	moved := distanceInstance.addMob(world.DimensionOverworld, mobCreaking, 9.5, float64(distanceGroundY+1), 8.5)
	if moved == nil {
		t.Fatal("生成距离测试鸣骇者失败")
	}
	distanceInstance.entityMu.Lock()
	moved.X = 43.5 // 心脏中心 x=8.5，水平距离 35
	distanceInstance.entityMu.Unlock()
	distanceInstance.tick()
	distanceInstance.entityMu.Lock()
	stillBound := moved.HasHeart
	dead := moved.Dead
	_, mapEntry := distanceInstance.creakingHearts[containerKey{dim: world.DimensionOverworld, x: 8, y: distanceGroundY + 1, z: 8}]
	distanceInstance.entityMu.Unlock()
	if stillBound || mapEntry || !dead {
		t.Fatalf("超过 34 格后仍保持绑定或存活：hasHeart=%v map=%v dead=%v", stillBound, mapEntry, dead)
	}
}

// TestF24CreakingGazeFreezeActivation 验证激活/冻结/恢复移动，以及雕刻南瓜的
// 注视免疫。
func TestF24CreakingGazeFreezeActivation(t *testing.T) {
	instance, player := f24CreakingJoinedArena(t, false)
	px, py, pz, _, _ := player.playerPosition()
	creaking := instance.addMob(world.DimensionOverworld, mobCreaking, px, py, pz+3)
	if creaking == nil {
		t.Fatal("生成鸣骇者失败")
	}
	player.setPlayerPosition(px, py, pz, 0, 0)
	instance.tick()
	instance.entityMu.Lock()
	active := creaking.CreakingActive
	canMove := creaking.CreakingCanMove
	startX, startZ := creaking.X, creaking.Z
	instance.entityMu.Unlock()
	if !active || canMove {
		t.Fatalf("被注视后 active=%v canMove=%v, want active 且冻结", active, canMove)
	}
	for i := 0; i < 20; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	frozenX, frozenZ := creaking.X, creaking.Z
	instance.entityMu.Unlock()
	if frozenX != startX || frozenZ != startZ {
		t.Fatalf("被注视的鸣骇者移动了：(%v,%v) → (%v,%v)", startX, startZ, frozenX, frozenZ)
	}

	player.setPlayerPosition(px, py, pz, 180, 0)
	instance.tick()
	instance.entityMu.Lock()
	activeAfterLookAway := creaking.CreakingActive
	canMoveAfterLookAway := creaking.CreakingCanMove
	moveStartX, moveStartZ := creaking.X, creaking.Z
	instance.entityMu.Unlock()
	if !activeAfterLookAway || !canMoveAfterLookAway {
		t.Fatalf("移开视线后 active=%v canMove=%v, want 保持 active 且恢复移动",
			activeAfterLookAway, canMoveAfterLookAway)
	}
	for i := 0; i < 20; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	movedX, movedZ := creaking.X, creaking.Z
	instance.entityMu.Unlock()
	if movedX == moveStartX && movedZ == moveStartZ {
		t.Fatal("移开视线后鸣骇者没有移动")
	}

	player.setPlayerPosition(px, py, pz, 0, 0)
	instance.tick()
	instance.entityMu.Lock()
	canMoveAgain := creaking.CreakingCanMove
	instance.entityMu.Unlock()
	if canMoveAgain {
		t.Fatal("重新注视后未恢复冻结")
	}

	pumpkinInstance, pumpkinPlayer := f24CreakingJoinedArena(t, false)
	pumpkin, err := item.FromName(creakingCarvedPumpkinItem, 1)
	if err != nil {
		t.Fatal(err)
	}
	pumpkinPlayer.inventory.Set(item.SlotHead, pumpkin)
	ppx, ppy, ppz, _, _ := pumpkinPlayer.playerPosition()
	pumpkinCreaking := pumpkinInstance.addMob(world.DimensionOverworld, mobCreaking, ppx, ppy, ppz+3)
	if pumpkinCreaking == nil {
		t.Fatal("生成南瓜测试鸣骇者失败")
	}
	pumpkinPlayer.setPlayerPosition(ppx, ppy, ppz, 0, 0)
	pumpkinInstance.tick()
	pumpkinInstance.entityMu.Lock()
	pumpkinActive := pumpkinCreaking.CreakingActive
	pumpkinCanMove := pumpkinCreaking.CreakingCanMove
	pumpkinStartX, pumpkinStartZ := pumpkinCreaking.X, pumpkinCreaking.Z
	pumpkinInstance.entityMu.Unlock()
	if pumpkinActive || !pumpkinCanMove {
		t.Fatalf("戴南瓜注视后 active=%v canMove=%v, want 未激活且可移动", pumpkinActive, pumpkinCanMove)
	}
	for i := 0; i < 20; i++ {
		pumpkinInstance.tick()
	}
	pumpkinInstance.entityMu.Lock()
	pumpkinMovedX, pumpkinMovedZ := pumpkinCreaking.X, pumpkinCreaking.Z
	pumpkinInstance.entityMu.Unlock()
	if pumpkinMovedX == pumpkinStartX && pumpkinMovedZ == pumpkinStartZ {
		t.Fatal("戴南瓜注视不应该冻结鸣骇者")
	}
}

// TestF24CreakingHeartNaturalSpawn 验证心脏在夜晚 awake 时自然生成保护者，
// 白昼转为 dormant 后停止生成，并确认鸣骇者不在 pale_garden 通用刷怪池中。
func TestF24CreakingHeartNaturalSpawn(t *testing.T) {
	instance, _ := f24CreakingJoinedArena(t, true)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	heartX, heartY, heartZ := int(x)+2, int(y), int(z)
	f24CreakingPlaceHeartWithLogs(t, instance, heartX, heartY, heartZ)
	instance.worldAge.Store(18000) // creaking_active = true
	spawned := (*mob)(nil)
	for i := 0; i < 240 && spawned == nil; i++ {
		instance.tick()
		spawned = f24CreakingFindMob(instance, mobCreaking)
	}
	if spawned == nil {
		t.Fatal("夜晚 awake 心脏没有生成鸣骇者")
	}
	instance.entityMu.Lock()
	bound := spawned.HasHeart && spawned.HeartX == heartX && spawned.HeartY == heartY && spawned.HeartZ == heartZ
	instance.entityMu.Unlock()
	if !bound {
		t.Fatalf("心脏生成的鸣骇者未绑定到 (%d,%d,%d)", heartX, heartY, heartZ)
	}
	if state, ok := creakingHeartStateOf(instance.testWorld().BlockAt(heartX, heartY, heartZ)); !ok || state != 2 {
		t.Fatalf("夜晚心脏状态 = %d ok=%v, want awake(2)", state, ok)
	}

	instance.entityMu.Lock()
	delete(instance.mobs, spawned.ID)
	instance.entityMu.Unlock()
	instance.worldAge.Store(6000) // 白昼
	for i := 0; i < creakingHeartUpdateInterval+1; i++ {
		instance.tick()
	}
	if state, ok := creakingHeartStateOf(instance.testWorld().BlockAt(heartX, heartY, heartZ)); !ok || state != 1 {
		t.Fatalf("白昼心脏状态 = %d ok=%v, want dormant(1)", state, ok)
	}
	if late := f24CreakingFindMob(instance, mobCreaking); late != nil {
		t.Fatal("dormant 心脏在白昼仍生成了鸣骇者")
	}

	for _, kind := range biomeHostileMobs["minecraft:pale_garden"] {
		if kind == mobCreaking {
			t.Fatal("minecraft:creaking 不应出现在 pale_garden 通用刷怪池")
		}
	}
}

// TestF24CreakingDeathAndHeartCrack 验证受击只启动 100 tick 裂纹计时、心脏
// 方块不会被自动破坏；破坏心脏后鸣骇者立即移除且不产生掉落/经验。
func TestF24CreakingDeathAndHeartCrack(t *testing.T) {
	instance, player, creaking, w, groundY, heartState := creakingHeartArena(t)
	instance.entityMu.Lock()
	creaking.NoAI = true
	itemsBefore, orbsBefore := len(instance.items), len(instance.xpOrbs)
	instance.entityMu.Unlock()

	instance.handleAttack(player, creaking.ID)
	instance.entityMu.Lock()
	crackAfterFirst := creaking.CreakingHeartCrackTicks
	hurtAfterFirst := creaking.CreakingHurtTicks
	aliveAfterFirst := !creaking.Dead
	instance.entityMu.Unlock()
	if crackAfterFirst != creakingHeartCrackTicks || hurtAfterFirst != creakingHeartHurtTicks || !aliveAfterFirst {
		t.Fatalf("首次命中 crack=%d hurt=%d alive=%v, want %d/%d/alive",
			crackAfterFirst, hurtAfterFirst, aliveAfterFirst, creakingHeartCrackTicks, creakingHeartHurtTicks)
	}

	instance.handleAttack(player, creaking.ID)
	instance.entityMu.Lock()
	crackAfterSecond := creaking.CreakingHeartCrackTicks
	instance.entityMu.Unlock()
	if crackAfterSecond != creakingHeartCrackTicks {
		t.Fatalf("无敌帧内命中不应重置裂纹：%d → %d", crackAfterFirst, crackAfterSecond)
	}

	for i := 0; i < creakingHeartCrackTicks+20; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	crackEnd := creaking.CreakingHeartCrackTicks
	aliveAfterCrack := !creaking.Dead
	instance.entityMu.Unlock()
	if crackEnd != 0 || !aliveAfterCrack {
		t.Fatalf("裂纹计时结束后 crack=%d alive=%v, want 0/alive", crackEnd, aliveAfterCrack)
	}
	if state := w.BlockAt(8, groundY+1, 8); state == world.AirBlock {
		t.Fatal("鸣骇者受击不应移除心脏方块")
	}

	instance.removeBlockAndBroadcast(world.DimensionOverworld, w, 8, groundY+1, 8, heartState)
	instance.entityMu.Lock()
	dead := creaking.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("破坏心脏方块后鸣骇者未死亡")
	}
	instance.tick()
	instance.entityMu.Lock()
	_, stillPresent := instance.mobs[creaking.ID]
	itemsAfter, orbsAfter := len(instance.items), len(instance.xpOrbs)
	instance.entityMu.Unlock()
	if stillPresent {
		t.Fatal("心脏破坏后鸣骇者未在下一 tick 移除")
	}
	if itemsAfter != itemsBefore || orbsAfter != orbsBefore {
		t.Fatalf("心脏破坏死亡产生掉落/经验：items %d→%d orbs %d→%d",
			itemsBefore, itemsAfter, orbsBefore, orbsAfter)
	}
}

// TestF24CreakingUnboundDeathDropsNothing 验证无心脏鸣骇者按 1 生命死亡，
// 且 loot_table/entities/creaking.json 为空、经验值为 0。
func TestF24CreakingUnboundDeathDropsNothing(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	creaking := instance.addMob(world.DimensionOverworld, mobCreaking, 9.5, float64(groundY+1), 8.5)
	if creaking == nil {
		t.Fatal("生成鸣骇者失败")
	}
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 9.5)
	instance.entityMu.Lock()
	itemsBefore, orbsBefore := len(instance.items), len(instance.xpOrbs)
	instance.entityMu.Unlock()
	instance.handleAttack(player, creaking.ID)
	for i := 0; i < mobDeathTicks+1; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	_, stillPresent := instance.mobs[creaking.ID]
	itemsAfter, orbsAfter := len(instance.items), len(instance.xpOrbs)
	instance.entityMu.Unlock()
	if stillPresent {
		t.Fatal("无心脏鸣骇者死亡后未移除")
	}
	if itemsAfter != itemsBefore || orbsAfter != orbsBefore {
		t.Fatalf("无心脏鸣骇者产生掉落/经验：items %d→%d orbs %d→%d",
			itemsBefore, itemsAfter, orbsBefore, orbsAfter)
	}
}
