//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f29MoveSetHealth 重置测试玩家的生命与受伤冷却，避免上一个子用例的无敌帧
// 抑制本次摔落伤害。
func f29MoveSetHealth(player *session, value float32) {
	player.stateMu.Lock()
	player.health = value
	player.dead.Store(false)
	player.lastHurt = time.Time{}
	player.stateMu.Unlock()
}

// f29MoveStartFall 让玩家从 startY 进入腾空并累计落差。直接写会话状态，
// 调用前须用 processBarrier 排空读循环。
func f29MoveStartFall(player *session, w *world.World, x, startY, z float64) {
	player.resetFallState()
	player.setPlayerPosition(x, startY, z, 0, 0)
	player.updateFallState(w, x, startY, z)
}

// f29MoveBlockState 返回方块默认状态；缺失时让测试失败。
func f29MoveBlockState(t *testing.T, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块状态 %s", name)
	}
	return state
}

// TestF29MoveFallDamageResettingTag 验证 #minecraft:fall_damage_resetting
// 的完整标签内容：除可攀爬方块外，蛛网与甜浆果丛也会重置下落距离。
// 原版 1.21.11 BlockTags.FALL_DAMAGE_RESETTING = #minecraft:climbable +
// minecraft:cobweb + minecraft:sweet_berry_bush，Entity.move 在实体所在
// 方块属于该标签时调用 resetFallDistance。
func TestF29MoveFallDamageResettingTag(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F29MoveTag")
	defer conn.Close()
	player := findSession(t, instance, "F29MoveTag")
	processBarrier(t, conn)

	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	px, pz := float64(x)+0.5, float64(z)+0.5
	cases := []struct {
		name string
		// state 是放在脚部方块的“重置下落距离”方块。
		state uint16
	}{
		{name: "cobweb", state: f29MoveBlockState(t, "minecraft:cobweb")},
		{name: "sweet_berry_bush", state: f29MoveBlockState(t, "minecraft:sweet_berry_bush")},
		{name: "ladder", state: f29MoveBlockState(t, "minecraft:ladder")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !registry.BlockTagContains(fallDamageResettingTag, tc.state) {
				t.Fatalf("%s 不在 #minecraft:fall_damage_resetting 标签中", tc.name)
			}
			if !w.SetBlock(x, groundY+1, z, tc.state) {
				t.Fatalf("放置 %s 失败", tc.name)
			}
			f29MoveSetHealth(player, maxPlayerHealth)
			f29MoveStartFall(player, w, px, float64(groundY)+11, pz)
			if !player.isFalling() {
				t.Fatal("起点应进入腾空状态")
			}
			// 脚部进入蛛网/甜浆果丛：下落距离清零，起点贴到当前高度。
			midY := float64(groundY) + 1.5
			player.setPlayerPosition(px, midY, pz, 0, 0)
			player.updateFallState(w, px, midY, pz)
			if player.isFalling() {
				t.Fatalf("%s 内仍保持腾空", tc.name)
			}
			if math.Abs(player.fallStartY-midY) > 1e-9 {
				t.Fatalf("%s 内下落起点 = %v, want %v", tc.name, player.fallStartY, midY)
			}
			// 落到地面（地面方块顶面 = groundY+1）：不应结算摔落伤害。
			landY := float64(groundY) + 1
			player.setPlayerPosition(px, landY, pz, 0, 0)
			player.updateFallState(w, px, landY, pz)
			if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
				t.Fatalf("%s 内下落落地后生命 = %v, want %v", tc.name, health, maxPlayerHealth)
			}
		})
	}
}

// TestF29MoveBubbleColumnResetsFallDamage 验证跌入气泡柱不结算摔落伤害。
// 原版 BubbleColumnBlock.getFluidState 返回水源，实体在气泡柱内属于
// isInWater，落水会清零下落距离；gmcs 的流体判定只认 minecraft:water
// 方块状态，因此需要在摔落路径显式把气泡柱按水处理。
func TestF29MoveBubbleColumnResetsFallDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F29MoveBubble")
	defer conn.Close()
	player := findSession(t, instance, "F29MoveBubble")
	processBarrier(t, conn)

	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	px, pz := float64(x)+0.5, float64(z)+0.5
	bubble := f29MoveBlockState(t, "minecraft:bubble_column")
	for dy := 1; dy <= 4; dy++ {
		if !w.SetBlock(x, groundY+dy, z, bubble) {
			t.Fatal("放置气泡柱失败")
		}
	}

	f29MoveSetHealth(player, maxPlayerHealth)
	f29MoveStartFall(player, w, px, float64(groundY)+11, pz)
	if !player.isFalling() {
		t.Fatal("起点应进入腾空状态")
	}
	// 脚部位于柱体内：下落距离清零。
	midY := float64(groundY) + 3
	player.setPlayerPosition(px, midY, pz, 0, 0)
	player.updateFallState(w, px, midY, pz)
	if player.isFalling() {
		t.Fatal("气泡柱内仍保持腾空")
	}
	// 柱底是地面：落地不应受伤。
	landY := float64(groundY) + 1
	player.setPlayerPosition(px, landY, pz, 0, 0)
	player.updateFallState(w, px, landY, pz)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("气泡柱内落地后生命 = %v, want %v", health, maxPlayerHealth)
	}

	// 对照：移除气泡柱后同样的 10 格落差应造成 ceil(10-3)=7 点伤害，
	// 证明该列的地面/生命复位路径本身有效。
	for dy := 1; dy <= 4; dy++ {
		w.SetBlock(x, groundY+dy, z, world.AirBlock)
	}
	f29MoveSetHealth(player, maxPlayerHealth)
	f29MoveStartFall(player, w, px, float64(groundY)+11, pz)
	player.setPlayerPosition(px, landY, pz, 0, 0)
	player.updateFallState(w, px, landY, pz)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-7 {
		t.Fatalf("无气泡柱时落地生命 = %v, want %v", health, maxPlayerHealth-7)
	}
}

// TestF29MovePowderSnowResetsFallDamage 验证跌入细雪不结算摔落伤害。
// 原版 PowderSnowBlock.entityInside 调用 Entity.makeStuckInBlock，后者
// resetFallDistance；细雪没有碰撞形状，gmcs 的 fallDamageMultipliers 里
// powder_snow 的 0 倍率只有在落点方块本身是细雪时才命中，而 SurfaceBelow
// 看不到无碰撞形状，需要在腾空期间检测碰撞盒与细雪方块立方体是否相交。
func TestF29MovePowderSnowResetsFallDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F29MoveSnow")
	defer conn.Close()
	player := findSession(t, instance, "F29MoveSnow")
	processBarrier(t, conn)

	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	px, pz := float64(x)+0.5, float64(z)+0.5
	powder := f29MoveBlockState(t, "minecraft:powder_snow")
	if !w.SetBlock(x, groundY+1, z, powder) {
		t.Fatal("放置细雪失败")
	}

	f29MoveSetHealth(player, maxPlayerHealth)
	f29MoveStartFall(player, w, px, float64(groundY)+11, pz)
	if !player.isFalling() {
		t.Fatal("起点应进入腾空状态")
	}
	// 脚部进入细雪方块：下落距离清零。
	midY := float64(groundY) + 1.5
	player.setPlayerPosition(px, midY, pz, 0, 0)
	player.updateFallState(w, px, midY, pz)
	if player.isFalling() {
		t.Fatal("细雪内仍保持腾空")
	}
	// 细雪下方的地面：落地不应受伤。
	landY := float64(groundY) + 1
	player.setPlayerPosition(px, landY, pz, 0, 0)
	player.updateFallState(w, px, landY, pz)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("细雪内落地后生命 = %v, want %v", health, maxPlayerHealth)
	}

	// 对照：移除细雪后同样的 10 格落差应造成 7 点伤害。
	w.SetBlock(x, groundY+1, z, world.AirBlock)
	f29MoveSetHealth(player, maxPlayerHealth)
	f29MoveStartFall(player, w, px, float64(groundY)+11, pz)
	player.setPlayerPosition(px, landY, pz, 0, 0)
	player.updateFallState(w, px, landY, pz)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-7 {
		t.Fatalf("无细雪时落地生命 = %v, want %v", health, maxPlayerHealth-7)
	}
}

// TestF29MoveSneakEdgeOnlyOnGround 验证潜行边缘保护只在贴地时生效：
// 原版 Player.maybeBackOffFromEdge 只在 onGround 且未飞行时启用；gmcs
// 之前对空中/水中的潜行移动也做“无支撑即保持原位”的钳制，会把合法的
// 空中平移与潜行游泳回拉成原地不动。
func TestF29MoveSneakEdgeOnlyOnGround(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F29MoveSneak")
	defer conn.Close()
	player := findSession(t, instance, "F29MoveSneak")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnY)), int(math.Floor(spawnZ))
	// 铺 5×5 石台并清空上方 10 格，保证空中/水面移动不会被地形碰撞拒绝。
	clearPlayerArea(instance, baseX, baseY, baseZ, 2, 10)
	processBarrier(t, conn)

	w := instance.testWorld()
	px, pz := spawnX, spawnZ
	player.setPlayerPosition(px, float64(baseY+1), pz, 0, 0)
	player.resetFallState()
	sendPlayerInput(t, conn, protocol.PlayerInputShift)

	// 空中平移：服务器记录为腾空时不应套用边缘钳制。
	airY := float64(baseY) + 6
	player.setPlayerPosition(px, airY, pz, 0, 0)
	player.updateFallState(w, px, airY, pz)
	if !player.isFalling() {
		t.Fatal("空中起点应进入腾空状态")
	}
	sendPlayerPosition(t, conn, px+1, airY, pz, false)
	processBarrier(t, conn)
	if gotX, _, _, _, _ := player.playerPosition(); math.Abs(gotX-(px+1)) > 1e-9 {
		t.Fatalf("潜行空中平移被边缘钳制：x = %v, want %v", gotX, px+1)
	}

	// 水中平移：站在池底且目标列没有地面时，游泳仍是合法移动。
	clearPlayerArea(instance, baseX, baseY, baseZ, 2, 4)
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 1; dy <= 3; dy++ {
				w.SetBlock(baseX+dx, baseY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	// 目标列挖掉地面：边缘钳制若生效会把玩家留在原列。
	w.SetBlock(baseX+1, baseY, baseZ, world.AirBlock)
	player.setPlayerPosition(px, float64(baseY+1), pz, 0, 0)
	player.resetFallState()
	sendPlayerPosition(t, conn, px+1, float64(baseY+1), pz, false)
	processBarrier(t, conn)
	if gotX, _, _, _, _ := player.playerPosition(); math.Abs(gotX-(px+1)) > 1e-9 {
		t.Fatalf("潜行游泳被边缘钳制：x = %v, want %v", gotX, px+1)
	}
}

// TestF29MoveFallDamageMultiplierAllStates 验证摔落伤害减免按方块而非
// 默认状态生效：旋转的干草堆（axis）、任意朝向/part 的床等非默认状态
// 也必须使用同一倍率。原版 HayBlock/HoneyBlock/BedBlock/SlimeBlock/
// PowderSnowBlock 的 fallOn 都是方块级实现。
func TestF29MoveFallDamageMultiplierAllStates(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F29MoveCushion")
	defer conn.Close()
	player := findSession(t, instance, "F29MoveCushion")

	cases := []struct {
		name   string
		factor float32
	}{
		{name: "minecraft:hay_block", factor: 0.2},
		{name: "minecraft:red_bed", factor: 0.5},
		{name: "minecraft:slime_block", factor: 0},
		{name: "minecraft:honey_block", factor: 0.2},
		{name: "minecraft:powder_snow", factor: 0},
	}
	for _, tc := range cases {
		defaultState := f29MoveBlockState(t, tc.name)
		r, ok := registry.BlockStateRangeOf(defaultState)
		if !ok {
			t.Fatalf("%s: 缺少方块状态区间", tc.name)
		}
		for id := int(r.Start); id <= int(r.End); id++ {
			if got := instance.fallDamageMultiplier(uint16(id)); got != tc.factor {
				t.Fatalf("%s 状态 %d 的摔落倍率 = %v, want %v", tc.name, id, got, tc.factor)
			}
		}
	}

	// 行为对照：使用非默认的干草堆 axis 状态落地，仍应减免 80%。
	processBarrier(t, conn)
	x, groundY, z := farmTestSpot(t, instance)
	w := instance.testWorld()
	hay := f29MoveBlockState(t, "minecraft:hay_block")
	r, ok := registry.BlockStateRangeOf(hay)
	if !ok || r.Start == r.End {
		t.Fatal("干草堆应有多个 axis 状态")
	}
	rotated := r.Start
	if rotated == hay {
		rotated = r.End
	}
	if rotated == hay {
		t.Fatalf("无法得到非默认干草堆状态（default=%d range=%v）", hay, r)
	}
	if !w.SetBlock(x, groundY, z, rotated) {
		t.Fatal("放置旋转干草堆失败")
	}
	px, pz := float64(x)+0.5, float64(z)+0.5
	landY, _, ok := w.SurfaceBelow(playerBox(px, float64(groundY)+1, pz), 1.0)
	if !ok {
		t.Fatal("旋转干草堆上没有支撑面")
	}
	f29MoveSetHealth(player, maxPlayerHealth)
	player.resetFallState()
	player.updateFallState(w, px, landY+20, pz)
	player.updateFallState(w, px, landY, pz)
	if health, _, _ := player.healthStatus(); math.Abs(float64(health-(maxPlayerHealth-17*0.2))) > 1e-3 {
		t.Fatalf("旋转干草堆落地生命 = %v, want %v", health, maxPlayerHealth-17*0.2)
	}
}
