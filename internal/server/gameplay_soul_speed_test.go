//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// soulSpeedTestServer 返回一个不联网的服务器实例与玩家会话（网络写入丢弃），
// 用于验证灵魂疾行的方块判定、移动上限与靴子耐久消耗。
func soulSpeedTestServer(t *testing.T) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	return instance, &session{server: instance, name: "SoulRunner", writer: io.Discard}
}

// soulSpeedBoots 返回指定附魔等级的钻石靴子（等级可超出原版上限，用于验证钳制）。
func soulSpeedBoots(t *testing.T, level int32) item.Stack {
	t.Helper()
	id, ok := registry.EnchantmentID("minecraft:soul_speed")
	if !ok {
		t.Fatal("缺少灵魂疾行附魔")
	}
	return item.Stack{ItemID: mustItemID(t, "minecraft:diamond_boots"), Count: 1,
		Enchantments: []item.EnchantmentEntry{{ID: id, Level: level}}}
}

// TestSoulSpeedMovementMultiplier 验证每级 10.5% 的速度乘数与 III 级上限。
func TestSoulSpeedMovementMultiplier(t *testing.T) {
	soulSpeedID, ok := registry.EnchantmentID("minecraft:soul_speed")
	if !ok {
		t.Fatal("缺少灵魂疾行附魔")
	}
	maxLevel, ok := registry.EnchantmentMaxLevel(soulSpeedID)
	if !ok || maxLevel != 3 {
		t.Fatalf("灵魂疾行最大等级 = %d（ok=%v），want 3", maxLevel, ok)
	}
	for _, tc := range []struct {
		level int32
		want  float64
	}{
		{0, 1},
		{1, 1.105},
		{2, 1.21},
		{3, 1.315},
	} {
		if got := soulSpeedMovementMultiplier(tc.level); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("灵魂疾行 %d 级速度乘数 = %v，want %v", tc.level, got, tc.want)
		}
	}
	// 等级上限：超出 max_level 的异常组件按 3 级生效，速度不会被继续抬高。
	if got := soulSpeedLevel(soulSpeedBoots(t, 5)); got != maxLevel {
		t.Errorf("5 级靴子生效等级 = %d，want %d", got, maxLevel)
	}
	if got := soulSpeedMovementMultiplier(soulSpeedLevel(soulSpeedBoots(t, 5))); math.Abs(got-1.315) > 1e-9 {
		t.Errorf("5 级靴子速度乘数 = %v，want 1.315（按 III 级钳制）", got)
	}
	if got := soulSpeedLevel(item.Empty()); got != 0 {
		t.Errorf("空槽位生效等级 = %d，want 0", got)
	}
}

// TestSoulSpeedActivatesOnSoulBlocks 验证速度加成只在灵魂沙/灵魂土上生效，
// 普通方块与悬空状态不生效。
func TestSoulSpeedActivatesOnSoulBlocks(t *testing.T) {
	instance, player := soulSpeedTestServer(t)
	w := instance.testWorld()
	const x, groundY, z = 5, 99, 5
	feet := float64(groundY + 1)
	soulFeet := float64(groundY) + 0.875 // 灵魂沙/灵魂土碰撞高度 14/16
	soulSand, ok := registry.BlockStateIDs["minecraft:soul_sand"]
	if !ok {
		t.Fatal("缺少灵魂沙方块状态")
	}
	soulSoil, ok := registry.BlockStateIDs["minecraft:soul_soil"]
	if !ok {
		t.Fatal("缺少灵魂土方块状态")
	}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	player.inventory.Set(item.SlotFeet, soulSpeedBoots(t, 3))

	for _, tc := range []struct {
		name  string
		state uint16
	}{
		{"灵魂沙", soulSand},
		{"灵魂土", soulSoil},
	} {
		if !w.SetBlock(x, groundY, z, tc.state) {
			t.Fatalf("放置%s失败", tc.name)
		}
		testFeet := feet
		if tc.state == soulSand {
			testFeet = soulFeet // 灵魂沙碰撞高度 14/16；灵魂土为完整方块
		}
		got := player.soulSpeedMovementMultiplierAt(w, x+0.5, testFeet, z+0.5)
		if math.Abs(got-1.315) > 1e-9 {
			t.Errorf("%s上 III 级速度乘数 = %v，want 1.315", tc.name, got)
		}
	}

	// 普通方块对照：石头地面上没有加成。
	if !w.SetBlock(x, groundY, z, stone) {
		t.Fatal("放置石头失败")
	}
	if got := player.soulSpeedMovementMultiplierAt(w, x+0.5, feet, z+0.5); got != 1 {
		t.Errorf("石头地面上速度乘数 = %v，want 1", got)
	}

	// 悬空（脚底 0.1 格内没有支撑面）：没有加成。
	if !w.SetBlock(x, groundY, z, world.AirBlock) {
		t.Fatal("移除支撑方块失败")
	}
	if got := player.soulSpeedMovementMultiplierAt(w, x+0.5, feet, z+0.5); got != 1 {
		t.Errorf("悬空速度乘数 = %v，want 1", got)
	}

	// 未附魔靴子站在灵魂沙上：没有加成。
	if !w.SetBlock(x, groundY, z, soulSand) {
		t.Fatal("放置灵魂沙失败")
	}
	player.inventory.Set(item.SlotFeet, item.Stack{ItemID: mustItemID(t, "minecraft:diamond_boots"), Count: 1})
	if got := player.soulSpeedMovementMultiplierAt(w, x+0.5, soulFeet, z+0.5); got != 1 {
		t.Errorf("未附魔靴子速度乘数 = %v，want 1", got)
	}
}

// TestSoulSpeedRaisesMoveAllowance 验证速度加成确实接入了移动包的速度校验：
// 10.5 格/包的移动在石头地面上超速，在灵魂沙上（III 级）放行，但仍有上限。
func TestSoulSpeedRaisesMoveAllowance(t *testing.T) {
	instance, player := soulSpeedTestServer(t)
	w := instance.testWorld()
	const x, groundY, z = 5, 99, 5
	feet := float64(groundY + 1)
	soulFeet := float64(groundY) + 0.875 // 灵魂沙/灵魂土碰撞高度 14/16
	soulSand, ok := registry.BlockStateIDs["minecraft:soul_sand"]
	if !ok {
		t.Fatal("缺少灵魂沙方块状态")
	}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	player.inventory.Set(item.SlotFeet, soulSpeedBoots(t, 3))
	// 上一次位置 x=15.5：目标 x=5 的位移为 10.5 格（> 10 格/tick 基数）。
	player.setPlayerPosition(15.5, feet, z+0.5, 0, 0)

	if !w.SetBlock(x, groundY, z, stone) {
		t.Fatal("放置石头失败")
	}
	if player.acceptMove(float64(x), feet, z+0.5, time.Now()) {
		t.Fatal("石头地面上 10.5 格/包的移动应判为超速")
	}

	// 灵魂疾行 III：允许上限 10×1.315 = 13.15 格/tick。
	if !w.SetBlock(x, groundY, z, soulSand) {
		t.Fatal("放置灵魂沙失败")
	}
	player.setPlayerPosition(15.5, soulFeet, z+0.5, 0, 0)
	if !player.acceptMove(float64(x), soulFeet, z+0.5, time.Now()) {
		t.Fatal("灵魂沙上 10.5 格/包的移动应被放行")
	}
	if player.acceptMove(x-3.5, soulFeet, z+0.5, time.Now()) {
		t.Fatal("14 格/包的移动超出灵魂疾行上限，应被拒绝")
	}
}

// TestSoulSpeedWearsBoots 验证灵魂疾行在灵魂沙/灵魂土上按位移消耗靴子耐久，
// 普通方块、未附魔与创造模式不消耗。
func TestSoulSpeedWearsBoots(t *testing.T) {
	// 耐久消耗概率模型（近似：每 4 格 1 点，单次位移不超过 1 点）。
	for _, tc := range []struct{ distance, want float64 }{
		{0, 0},
		{-1, 0},
		{0.4, 0.1},
		{2, 0.5},
		{4, 1},
		{16, 1},
	} {
		if got := soulSpeedWearChance(tc.distance); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("位移 %v 格耐久消耗概率 = %v，want %v", tc.distance, got, tc.want)
		}
	}

	instance, player := soulSpeedTestServer(t)
	w := instance.testWorld()
	const x, groundY, z = 5, 99, 5
	feet := float64(groundY + 1)
	soulFeet := float64(groundY) + 0.875 // 灵魂沙/灵魂土碰撞高度 14/16
	soulSand, ok := registry.BlockStateIDs["minecraft:soul_sand"]
	if !ok {
		t.Fatal("缺少灵魂沙方块状态")
	}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	if !w.SetBlock(x, groundY, z, soulSand) {
		t.Fatal("放置灵魂沙失败")
	}
	player.inventory.Set(item.SlotFeet, soulSpeedBoots(t, 2))

	// 原地不动（位移 0）不消耗耐久。
	player.applySoulSpeedWear(w, 0, 0, x+0.5, soulFeet, z+0.5)
	if got := player.inventory.Get(item.SlotFeet).Damage; got != 0 {
		t.Fatalf("原地不动的耐久损耗 = %d，want 0", got)
	}

	// 200 次 0.5 格移动 = 100 格 → 期望 25 点耐久（近似模型 1 点/4 格）。
	for i := 0; i < 200; i++ {
		player.applySoulSpeedWear(w, 0.5, 0, x+0.5, soulFeet, z+0.5)
	}
	worn := player.inventory.Get(item.SlotFeet).Damage
	if worn < 10 || worn > 45 {
		t.Fatalf("100 格灵魂沙移动的耐久损耗 = %d，期望约 25", worn)
	}

	// 普通方块对照：石头地面上不再消耗。
	if !w.SetBlock(x, groundY, z, stone) {
		t.Fatal("放置石头失败")
	}
	for i := 0; i < 100; i++ {
		player.applySoulSpeedWear(w, 0.5, 0, x+0.5, feet, z+0.5)
	}
	if got := player.inventory.Get(item.SlotFeet).Damage; got != worn {
		t.Fatalf("石头地面上耐久损耗 = %d，want %d（不消耗）", got, worn)
	}

	// 未附魔靴子站在灵魂沙上：不消耗。
	if !w.SetBlock(x, groundY, z, soulSand) {
		t.Fatal("放置灵魂沙失败")
	}
	player.inventory.Set(item.SlotFeet, item.Stack{ItemID: mustItemID(t, "minecraft:diamond_boots"), Count: 1})
	for i := 0; i < 100; i++ {
		player.applySoulSpeedWear(w, 0.5, 0, x+0.5, soulFeet, z+0.5)
	}
	if got := player.inventory.Get(item.SlotFeet).Damage; got != 0 {
		t.Fatalf("未附魔靴子耐久损耗 = %d，want 0", got)
	}

	// 创造模式：不消耗耐久（与弓/三叉戟等耐久路径一致）。
	player.inventory.Set(item.SlotFeet, soulSpeedBoots(t, 2))
	player.setGameMode(uint8(config.GameModeCreative))
	for i := 0; i < 100; i++ {
		player.applySoulSpeedWear(w, 0.5, 0, x+0.5, soulFeet, z+0.5)
	}
	if got := player.inventory.Get(item.SlotFeet).Damage; got != 0 {
		t.Fatalf("创造模式耐久损耗 = %d，want 0", got)
	}
}
