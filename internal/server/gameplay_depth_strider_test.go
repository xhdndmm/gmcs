//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// depthStriderTestEpsilon 是附魔模型浮点比较容差：模型常量取自
// 1.21.11 数据包（0.33333334/0.54600006），推导值没有解析形式。
const depthStriderTestEpsilon = 1e-6

// TestDepthStriderWaterHorizontalSpeed 验证水中水平终端速度按等级提升。
// 原版 1.21.11 LivingEntity.travelInWater：水平速度 = accel/(1-friction)，
// friction 从 0.8 被 water_movement_efficiency 插值到 0.54600006，accel 从
// 0.02 插值到 movement_speed 属性值；无附魔对照是 0.02/(1-0.8)=0.1 格/tick。
func TestDepthStriderWaterHorizontalSpeed(t *testing.T) {
	cases := []struct {
		level int32
		want  float64
	}{
		{0, 0.1},         // 无附魔对照
		{1, 0.163934439}, // eff 1/3
		{2, 0.198555979}, // eff 2/3
		{3, 0.220264346}, // eff 1（III 级上限）
	}
	for _, tc := range cases {
		got := waterHorizontalSpeedPerTick(tc.level, playerBaseMovementSpeed, false, true)
		if math.Abs(got-tc.want) > depthStriderTestEpsilon {
			t.Errorf("等级 %d 水中水平速度 = %v, want %v", tc.level, got, tc.want)
		}
	}
	// III 级的观感：水中水平速度应与陆地步行相当（0.2203 vs 0.21585）。
	waterIII := waterHorizontalSpeedPerTick(3, playerBaseMovementSpeed, false, true)
	if land := landHorizontalSpeedPerTick(playerBaseMovementSpeed, false); math.Abs(waterIII-land) > 0.01 {
		t.Errorf("III 级水中水平速度 %v 与陆地步行 %v 差距过大", waterIII, land)
	}
	// 游泳（不在支撑面上）时原版把 water_movement_efficiency 减半：收益仍然
	// 存在但小于站在支撑面上的情形。
	airIII := waterHorizontalSpeedPerTick(3, playerBaseMovementSpeed, false, false)
	if airIII <= 0.1 || airIII >= waterIII {
		t.Errorf("游泳状态 III 级速度 = %v, want 介于 0.1 与 %v 之间", airIII, waterIII)
	}
}

// TestDepthStriderReducesWaterSlowdownByOneThirdPerLevel 验证“每级降低水中
// 移动减速 1/3”：水中阻尼从 0.8 线性插值到 0.54600006，III 级完全替换。
func TestDepthStriderReducesWaterSlowdownByOneThirdPerLevel(t *testing.T) {
	for level := int32(1); level <= maxDepthStriderLevel; level++ {
		want := waterSlowDown - (waterSlowDown-waterFrictionAtFullEfficiency)*float64(level)/float64(maxDepthStriderLevel)
		got := waterFriction(false, depthStriderEfficiency(level))
		if math.Abs(got-want) > depthStriderTestEpsilon {
			t.Errorf("等级 %d 水中阻尼 = %v, want %v", level, got, want)
		}
	}
	if got := waterFriction(false, depthStriderEfficiency(3)); math.Abs(got-waterFrictionAtFullEfficiency) > depthStriderTestEpsilon {
		t.Errorf("III 级水中阻尼 = %v, want %v", got, waterFrictionAtFullEfficiency)
	}
	// 无附魔对照必须保持原版 0.8（疾跑 0.9）。
	if got := waterFriction(false, 0); got != waterSlowDown {
		t.Errorf("无附魔水中阻尼 = %v, want %v", got, waterSlowDown)
	}
	if got := waterFriction(true, 0); got != waterSprintSlowDown {
		t.Errorf("无附魔疾跑阻尼 = %v, want %v", got, waterSprintSlowDown)
	}
}

// TestDepthStriderLevelCap 验证等级上限 III：超出 max_level 的等级与 III 级
// 完全相同，且上限与注册表生成的附魔最大等级一致。
func TestDepthStriderLevelCap(t *testing.T) {
	id, ok := registry.EnchantmentID("minecraft:depth_strider")
	if !ok {
		t.Fatal("缺少深海探索者附魔")
	}
	if max := registry.EnchantmentMaxLevels[id]; max != maxDepthStriderLevel {
		t.Fatalf("注册表最大等级 = %d, want %d", max, maxDepthStriderLevel)
	}
	if got := depthStriderEfficiency(3); math.Abs(got-maxWaterMovementEfficiency) > depthStriderTestEpsilon {
		t.Errorf("III 级 efficiency = %v, want %v", got, maxWaterMovementEfficiency)
	}
	for _, level := range []int32{4, 5, 100} {
		if got, want := depthStriderEfficiency(level), depthStriderEfficiency(3); got != want {
			t.Errorf("等级 %d efficiency = %v, want 与 III 级相同 %v", level, got, want)
		}
		got := waterHorizontalSpeedPerTick(level, playerBaseMovementSpeed, false, true)
		if want := waterHorizontalSpeedPerTick(3, playerBaseMovementSpeed, false, true); got != want {
			t.Errorf("等级 %d 水中水平速度 = %v, want 与 III 级相同 %v", level, got, want)
		}
	}
}

// TestDepthStriderDoesNotAffectLandSpeed 验证陆地速度与附魔无关：
// 按介质分派的入口在非水中直接返回步行速度模型。
func TestDepthStriderDoesNotAffectLandSpeed(t *testing.T) {
	walk := landHorizontalSpeedPerTick(playerBaseMovementSpeed, false)
	sprint := landHorizontalSpeedPerTick(playerBaseMovementSpeed, true)
	if math.Abs(walk-landWalkSpeedPerTick) > depthStriderTestEpsilon {
		t.Fatalf("陆地步行速度 = %v, want %v", walk, landWalkSpeedPerTick)
	}
	for level := int32(0); level <= 4; level++ {
		if got := playerHorizontalSpeedPerTick(false, level, playerBaseMovementSpeed, false); got != walk {
			t.Errorf("等级 %d 陆地步行速度 = %v, want %v", level, got, walk)
		}
		if got := playerHorizontalSpeedPerTick(false, level, playerBaseMovementSpeed, true); got != sprint {
			t.Errorf("等级 %d 陆地疾跑速度 = %v, want %v", level, got, sprint)
		}
	}
}

// depthStriderTestServer 返回已完成加入流程的服务器与实际主世界生成点附近的
// 站位；测试自行在脚部放置水（或清除水）以切换介质。
func depthStriderTestServer(t *testing.T, playerName string) (instance *Server, player *session, bx, by, bz int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, playerName)
	t.Cleanup(func() { _ = conn.Close() })
	player = findSession(t, instance, playerName)
	x, y, z, _, _ := player.playerPosition()
	bx, by, bz = int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	player.setPlayerPosition(float64(bx)+0.5, float64(by), float64(bz)+0.5, 0, 0)
	return instance, player, bx, by, bz
}

// depthStriderBoots 给玩家穿上指定等级的深海探索者靴子（level 0 表示不穿）。
func depthStriderBoots(t *testing.T, player *session, level int32) {
	t.Helper()
	if level <= 0 {
		player.inventory.Set(item.SlotFeet, item.Empty())
		return
	}
	id, ok := registry.EnchantmentID("minecraft:depth_strider")
	if !ok {
		t.Fatal("缺少深海探索者附魔")
	}
	player.inventory.Set(item.SlotFeet, item.Stack{
		ItemID:       mustItemID(t, "minecraft:diamond_boots"),
		Count:        1,
		Enchantments: []item.EnchantmentEntry{{ID: id, Level: level}},
	})
}

// TestAcceptMoveWaterSpeedUsesDepthStrider 验证服务端 anti-cheat 的水中水平
// 允许位移按深海探索者等级缩放：无附魔 6 格/tick 被拒，III 级被接受；
// 垂直位移与陆地水平位移不受附魔影响。
func TestAcceptMoveWaterSpeedUsesDepthStrider(t *testing.T) {
	instance, player, bx, by, bz := depthStriderTestServer(t, "DepthStriderMove")
	w := instance.testWorld()
	if !w.SetBlock(bx, by, bz, world.WaterBlock) {
		t.Fatal("无法设置水方块")
	}
	now := time.Now()
	x, y, z, _, _ := player.playerPosition()

	depthStriderBoots(t, player, 0)
	if player.acceptMove(x+6, y, z, now) {
		t.Fatal("无附魔时水中 6 格/tick 水平位移应被拒")
	}
	if !player.acceptMove(x, y+6, z, now) {
		t.Fatal("无附魔时水中垂直位移不应受附魔模型限制")
	}
	depthStriderBoots(t, player, 3)
	if !player.acceptMove(x+6, y, z, now) {
		t.Fatal("III 级时水中 6 格/tick 水平位移应被接受")
	}
	if !player.acceptMove(x, y+6, z, now) {
		t.Fatal("III 级时垂直允许量应与无附魔一致")
	}
	// 陆地对照：离开水后水平允许量回到 moveSpeedPerTick 基准，与附魔无关。
	if !w.SetBlock(bx, by, bz, world.AirBlock) {
		t.Fatal("无法清除水方块")
	}
	depthStriderBoots(t, player, 0)
	if !player.acceptMove(x+6, y, z, now) {
		t.Fatal("陆地上无附魔时 6 格/tick 水平位移应被接受")
	}
	if factor, ok := player.waterSpeedFactorAt(x, y, z); ok || factor != 0 {
		t.Fatalf("离开水后 waterSpeedFactorAt = %v/%v, want 未命中", factor, ok)
	}
}

// TestWaterSpeedFactorScalesWithDepthStrider 验证水中缩放因子本身：无附魔
// 步行约 0.463，III 级步行约 1.020（相对陆地步行），并且只会放宽到与
// 原版水中速度上界一致。
func TestWaterSpeedFactorScalesWithDepthStrider(t *testing.T) {
	instance, player, bx, by, bz := depthStriderTestServer(t, "DepthStriderFac")
	w := instance.testWorld()
	if !w.SetBlock(bx, by, bz, world.WaterBlock) {
		t.Fatal("无法设置水方块")
	}
	x, y, z, _, _ := player.playerPosition()
	want := map[int32]float64{0: 0.463284688, 3: 1.020450990}
	for level, expected := range want {
		depthStriderBoots(t, player, level)
		factor, ok := player.waterSpeedFactorAt(x, y, z)
		if !ok {
			t.Fatalf("等级 %d 在 水中应命中 waterSpeedFactorAt", level)
		}
		if math.Abs(factor-expected) > depthStriderTestEpsilon {
			t.Errorf("等级 %d 水中速度因子 = %v, want %v", level, factor, expected)
		}
	}
}

// TestAcceptMoveAllowsNormalSwimming 验证正常游泳（含 20 tick 位置包滞后）
// 不会因水中缩放因子被拒：0.3 格/tick 与 5.8 格/20 tick 的位移在无附魔与
// III 级下都被接受。
func TestAcceptMoveAllowsNormalSwimming(t *testing.T) {
	instance, player, bx, by, bz := depthStriderTestServer(t, "DepthStriderNrm")
	w := instance.testWorld()
	if !w.SetBlock(bx, by, bz, world.WaterBlock) {
		t.Fatal("无法设置水方块")
	}
	x, y, z, _, _ := player.playerPosition()
	now := time.Now()
	for _, level := range []int32{0, 3} {
		depthStriderBoots(t, player, level)
		if !player.acceptMove(x+0.3, y, z, now) {
			t.Fatalf("等级 %d：0.3 格/tick 的正常游泳被拒", level)
		}
		player.lastMoveTime = now.Add(-time.Second) // 20 tick 的位置包滞后
		if !player.acceptMove(x+5.8, y, z, now) {
			t.Fatalf("等级 %d：20 tick 滞后后的 5.8 格位移被拒", level)
		}
		player.lastMoveTime = time.Time{}
	}
}

// TestSwimDepthStriderPacketsAccepted 验证真实位置包路径：在水中按 0.2 格/tick
// 连续推进 5 个包，服务器全部接受（无附魔与 III 级都不回拉），并且 III 级不会
// 让正常游泳被拒。
func TestSwimDepthStriderPacketsAccepted(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "DepthStriderSwim")
	defer conn.Close()
	player := findSession(t, instance, "DepthStriderSwim")

	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	clearPlayerArea(instance, bx, by-1, bz, 2, 6)
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if !instance.testWorld().SetBlock(bx+dx, by, bz+dz, world.WaterBlock) {
				t.Fatal("无法设置水方块")
			}
		}
	}
	player.setPlayerPosition(float64(bx)+0.5, float64(by), float64(bz)+0.5, 0, 0)
	processBarrier(t, conn)

	for _, level := range []int32{0, 3} {
		depthStriderBoots(t, player, level)
		startX := float64(bx) + 0.5
		player.setPlayerPosition(startX, float64(by), float64(bz)+0.5, 0, 0)
		lastX := startX
		for i := 1; i <= 5; i++ {
			lastX = startX + 0.2*float64(i)
			sendPlayerPosition(t, conn, lastX, float64(by), float64(bz)+0.5, false)
		}
		// 位置包按顺序处理，一个屏障即可确认整批已被接受（多个屏障会
		// 超出服务端聊天命令令牌桶）。
		processBarrier(t, conn)
		if gotX, _, _, _, _ := player.playerPosition(); math.Abs(gotX-lastX) > 1e-6 {
			t.Fatalf("等级 %d：连续游泳后 x = %v, want %v（位置包被拒）", level, gotX, lastX)
		}
	}
}
