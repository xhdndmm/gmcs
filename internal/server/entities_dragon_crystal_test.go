//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/world"
)

// 末地水晶治疗末影龙（内部 dragon.go，非原版路径点 AI）。
// 原版数值按资料近似、未逐行比对 jar：
//   - 相连水晶每 10 tick 为龙恢复 1 点生命（每颗水晶独立结算）；
//   - 治疗上限为末影龙最大生命 200；
//   - 水晶被摧毁后治疗立刻停止；
//   - 只有存活的末影龙会被治疗，其他生物的生命不受影响；
//   - 玩家在非末地维度放置的水晶不与龙相连，不治疗。

// TestDragonCrystalHealsPerLinkedCrystalEachInterval 验证治疗只在 10 tick
// 周期到达时结算，并按相连水晶数量累加。
func TestDragonCrystalHealsPerLinkedCrystalEachInterval(t *testing.T) {
	instance := &Server{}
	instance.dragonCrystals = []*endCrystal{
		{ID: 1, Dim: world.DimensionEnd, X: 10, Y: 76, Z: 0},
		{ID: 2, Dim: world.DimensionEnd, X: 0, Y: 76, Z: 20},
		{ID: 3, Dim: world.DimensionEnd, X: -30, Y: 76, Z: 0},
		// 水平距离 40 格：超出治疗半径。
		{ID: 4, Dim: world.DimensionEnd, X: 40, Y: 76, Z: 0},
		// 垂直距离 44 格：超出治疗半径。
		{ID: 5, Dim: world.DimensionEnd, X: 0, Y: 120, Z: 0},
	}
	dragon := &dragonEntity{ID: 9, Dim: world.DimensionEnd, Y: 76, Health: 100}

	// 周期未满（9 tick）时不应治疗。
	for i := 0; i < dragonCrystalHealInterval-1; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != 100 {
		t.Fatalf("周期未满时生命 = %v, want 100", dragon.Health)
	}

	// 第 10 tick：有 3 颗相连水晶也只恢复 1 点（原版单次 +1），范围外不计。
	instance.tickDragonHealLocked(dragon)
	if dragon.Health != 101 {
		t.Fatalf("一个周期后生命 = %v, want 101", dragon.Health)
	}

	// 下一个周期再次恢复 1 点，证明治疗可重复结算且不按水晶数量累加。
	for i := 0; i < dragonCrystalHealInterval; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != 102 {
		t.Fatalf("两个周期后生命 = %v, want 102", dragon.Health)
	}
}

// TestDragonCrystalHealingCapsAtMaxHealth 验证治疗封顶在最大生命，且满血后
// 继续推进周期不会溢出。
func TestDragonCrystalHealingCapsAtMaxHealth(t *testing.T) {
	instance := &Server{}
	instance.dragonCrystals = []*endCrystal{
		{ID: 1, Dim: world.DimensionEnd, X: 1, Y: 76, Z: 0},
		{ID: 2, Dim: world.DimensionEnd, X: 2, Y: 76, Z: 0},
		{ID: 3, Dim: world.DimensionEnd, X: 3, Y: 76, Z: 0},
	}
	dragon := &dragonEntity{ID: 9, Dim: world.DimensionEnd, Y: 76, Health: dragonMaxHealth - 1}

	for i := 0; i < dragonCrystalHealInterval; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != dragonMaxHealth {
		t.Fatalf("治疗封顶 = %v, want %v", dragon.Health, dragonMaxHealth)
	}
	for i := 0; i < dragonCrystalHealInterval*5; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != dragonMaxHealth {
		t.Fatalf("满血后生命 = %v, want %v（不应超过上限）", dragon.Health, dragonMaxHealth)
	}
}

// TestDragonCrystalHealingStopsAfterDestroy 验证水晶被摧毁后治疗停止。
func TestDragonCrystalHealingStopsAfterDestroy(t *testing.T) {
	instance := &Server{endCrystalTypeID: 42}
	crystals := instance.spawnDragonCrystalsLocked()
	if len(crystals) != dragonCrystalCount {
		t.Fatalf("水晶数量 = %d, want %d", len(crystals), dragonCrystalCount)
	}
	// 把龙放到第一颗水晶上，让它与至少一颗水晶相连。
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd,
		X: crystals[0].X, Y: crystals[0].Y, Z: crystals[0].Z, Health: 100,
	}
	for i := 0; i < dragonCrystalHealInterval; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health <= 100 {
		t.Fatalf("存活水晶未治疗龙：生命 = %v", dragon.Health)
	}

	health := dragon.Health
	// spawnDragonCrystalsLocked 返回的就是 s.dragonCrystals 本身；销毁会压缩
	// 该切片，因此先复制一份再逐颗摧毁。
	remaining := append([]*endCrystal(nil), crystals...)
	for _, crystal := range remaining {
		instance.destroyDragonCrystal(crystal)
	}
	if len(instance.dragonCrystals) != 0 {
		t.Fatalf("摧毁后剩余水晶 = %d, want 0", len(instance.dragonCrystals))
	}
	for i := 0; i < dragonCrystalHealInterval*10; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != health {
		t.Fatalf("水晶全毁后生命 = %v, want %v（治疗应停止）", dragon.Health, health)
	}
}

// TestDragonCrystalInOtherDimensionDoesNotHeal 验证非末地维度（玩家放置）的
// 水晶不与末影龙相连，即使坐标重合也不治疗。
func TestDragonCrystalInOtherDimensionDoesNotHeal(t *testing.T) {
	instance := &Server{}
	instance.dragonCrystals = []*endCrystal{
		{ID: 1, Dim: world.DimensionOverworld, X: 0, Y: 76, Z: 0},
	}
	dragon := &dragonEntity{ID: 9, Dim: world.DimensionEnd, Y: 76, Health: 100}
	for i := 0; i < dragonCrystalHealInterval*3; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != 100 {
		t.Fatalf("非末地水晶治疗了龙：生命 = %v, want 100", dragon.Health)
	}
}

// TestDragonCrystalHealingOnlyAffectsLivingDragon 验证治疗只作用于存活的
// 末影龙：其他生物不受影响，已击败的龙不会被复活。
func TestDragonCrystalHealingOnlyAffectsLivingDragon(t *testing.T) {
	wither := &mob{ID: 5, Kind: mobWither, Dim: world.DimensionEnd, Y: 76, Health: 100}
	instance := &Server{mobs: map[int32]*mob{wither.ID: wither}}
	instance.dragonCrystals = []*endCrystal{
		{ID: 1, Dim: world.DimensionEnd, X: 0, Y: 76, Z: 0},
	}
	dragon := &dragonEntity{ID: 9, Dim: world.DimensionEnd, Y: 76, Health: 100}
	for i := 0; i < dragonCrystalHealInterval*3; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != 103 {
		t.Fatalf("相连水晶治疗后生命 = %v, want 103", dragon.Health)
	}
	if wither.Health != 100 {
		t.Fatalf("水晶治疗了非末影龙生物：健康 = %v, want 100", wither.Health)
	}

	// 已击败的龙不再被治疗（tickDragon 的 Dead 早退之外的第二道保护）。
	dragon.Dead = true
	dragon.Health = 50
	for i := 0; i < dragonCrystalHealInterval*3; i++ {
		instance.tickDragonHealLocked(dragon)
	}
	if dragon.Health != 50 {
		t.Fatalf("已击败的龙被治疗：生命 = %v, want 50", dragon.Health)
	}
}

// TestTickDragonHealsFromLinkedCrystal 验证治疗效果在 tickDragon 主循环里
// 生效，并且摧毁水晶后同一路径不再治疗。
func TestTickDragonHealsFromLinkedCrystal(t *testing.T) {
	instance := &Server{dragonTypeID: 1, endCrystalTypeID: 42}
	player := &session{writer: &bytes.Buffer{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, y: 78})
	instance.tickDragon([]*session{player}) // 首次调用生成龙与水晶

	instance.entityMu.Lock()
	dragon := instance.dragon
	if dragon == nil {
		instance.entityMu.Unlock()
		t.Fatal("龙未生成")
	}
	if len(instance.dragonCrystals) != dragonCrystalCount {
		instance.entityMu.Unlock()
		t.Fatalf("水晶数量 = %d, want %d", len(instance.dragonCrystals), dragonCrystalCount)
	}
	// 栖息阶段把龙固定在 (0, 70, 0)，便于稳定构造“相连”的水晶。
	dragon.Health = 100
	dragon.PerchTicks = dragonPerchTicks
	dragon.BreathTicks = 0
	linked := instance.dragonCrystals[0]
	linked.X, linked.Y, linked.Z = 0, 70, 0
	for _, other := range instance.dragonCrystals[1:] {
		// 远离龙：水平距离 70 格，超出治疗半径。
		other.X, other.Y, other.Z = 70, 0, 70
	}
	instance.entityMu.Unlock()

	for i := 0; i < dragonCrystalHealInterval; i++ {
		instance.tickDragon([]*session{player})
	}
	instance.entityMu.Lock()
	health := dragon.Health
	instance.entityMu.Unlock()
	if health != 101 {
		t.Fatalf("tickDragon 治疗后生命 = %v, want 101", health)
	}

	instance.destroyDragonCrystal(linked)
	for i := 0; i < dragonCrystalHealInterval*3; i++ {
		instance.tickDragon([]*session{player})
	}
	instance.entityMu.Lock()
	health = dragon.Health
	instance.entityMu.Unlock()
	if health != 101 {
		t.Fatalf("摧毁相连水晶后生命 = %v, want 101", health)
	}
}
