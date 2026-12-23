//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// expectResyncPosition 读取一个 Synchronize Player Position 包并返回其中的坐标
// （服务器用于拒绝非法移动的回拉包）。
func expectResyncPosition(t *testing.T, conn net.Conn) (float64, float64, float64) {
	t.Helper()
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	_, offset, err := protocol.DecodeVarInt(payload) // 包 ID
	if err != nil {
		t.Fatal(err)
	}
	teleportID, size, err := protocol.DecodeVarInt(payload[offset:]) // 传送 ID（相对偏移需累加）
	if err != nil {
		t.Fatal(err)
	}
	offset += size
	// 模拟正常客户端：收到同步位置后立即回传 Confirm Teleportation，避免
	// 后续移动包因“等待传送确认”被忽略。
	confirm := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDConfirmTeleportation)
	confirm = protocol.AppendVarInt(confirm, teleportID)
	if err := protocol.WritePacketWithCompression(conn, confirm, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	x, offset, err := protocol.DecodeFloat64(payload, offset)
	if err != nil {
		t.Fatal(err)
	}
	y, offset, err := protocol.DecodeFloat64(payload, offset)
	if err != nil {
		t.Fatal(err)
	}
	z, _, err := protocol.DecodeFloat64(payload, offset)
	if err != nil {
		t.Fatal(err)
	}
	return x, y, z
}

// TestMoveDistanceValidation 验证服务器拒绝单包位移超过 100 格的位置包：
// 玩家坐标保持在上一次合法位置，并收到回拉包；正常幅度移动照常生效。
func TestMoveDistanceValidation(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Runner")
	player := findSession(t, instance, "Runner")
	x, y, z, _, _ := player.playerPosition()

	// 正常移动（1 格）被接受：随后发送的超距移动会被回拉到这个位置。
	if err := protocol.WritePacketWithCompression(conn,
		encodePlayerPosition(x+1, y, z, true), compressionThreshold); err != nil {
		t.Fatal(err)
	}
	far := x + maxMoveDistance + 50
	if err := protocol.WritePacketWithCompression(conn,
		encodePlayerPosition(far, y, z, true), compressionThreshold); err != nil {
		t.Fatal(err)
	}
	rx, ry, rz := expectResyncPosition(t, conn)
	if rx != x+1 || ry != y || rz != z {
		t.Fatalf("回拉位置 = (%.3f, %.3f, %.3f)，want (%.3f, %.3f, %.3f)", rx, ry, rz, x+1, y, z)
	}
	px, py, pz, _, _ := player.playerPosition()
	if math.Abs(px-(x+1)) > 1e-9 || math.Abs(py-y) > 1e-9 || math.Abs(pz-z) > 1e-9 {
		t.Fatalf("服务器坐标 = (%.3f, %.3f, %.3f)，want (%.3f, %.3f, %.3f)", px, py, pz, x+1, y, z)
	}

	// 垂直方向的超距位移同样被拒绝。
	if err := protocol.WritePacketWithCompression(conn,
		encodePlayerPosition(x+1, y+maxMoveDistance+50, z, true), compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectResyncPosition(t, conn)
	if _, py, _, _, _ = player.playerPosition(); math.Abs(py-y) > 1e-9 {
		t.Fatalf("垂直超距位移后 y = %.3f，want %.3f", py, y)
	}
}

// encodePlayerPosition 编码客户端 Player Position 包。
func encodePlayerPosition(x, y, z float64, onGround bool) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerPosition)
	packet = protocol.AppendFloat64(packet, x)
	packet = protocol.AppendFloat64(packet, y)
	packet = protocol.AppendFloat64(packet, z)
	var flags byte
	if onGround {
		flags = 0x01
	}
	return append(packet, flags)
}

// TestMoveSpeedLimit 验证逐 tick 速度上限：单包位移在 100 格硬上限内、
// 但超过 10 格/tick 的移动会被拒绝并回拉；正常速度的移动不受影响。
func TestMoveSpeedLimit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Sprinter")
	player := findSession(t, instance, "Sprinter")
	x, y, z, _, _ := player.playerPosition()

	// 20 格/包（< 100 硬上限，> 10 格/tick）：拒绝。
	if err := protocol.WritePacketWithCompression(conn,
		encodePlayerPosition(x+20, y, z, true), compressionThreshold); err != nil {
		t.Fatal(err)
	}
	rx, _, _ := expectResyncPosition(t, conn)
	if math.Abs(rx-x) > 1e-9 {
		t.Fatalf("超速移动后回拉位置 x = %.3f, want %.3f", rx, x)
	}

	// 8 格/包（< 10 格/tick）：接受（贴合地面的合法位置）。
	sendGroundMove(t, conn, instance, x+8, z)
	waitFor(t, func() bool {
		px, _, _, _, _ := player.playerPosition()
		return math.Abs(px-(x+8)) < 1e-9
	}, "正常速度移动应被接受")
}

// TestMoveIntoBlockRejected 验证穿墙检测：终点嵌在固体方块中的移动被拒绝。
func TestMoveIntoBlockRejected(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "Clipper")
	player := findSession(t, instance, "Clipper")
	x, y, z, _, _ := player.playerPosition()

	// 在玩家东侧堆两格方块（与身体同高），形成一个“墙”。
	wallX := int(math.Floor(x)) + 1
	baseY := int(math.Floor(y))
	for _, dy := range []int{0, 1} {
		if !instance.testWorld().SetBlock(wallX, baseY+dy, int(math.Floor(z)), world.StoneBlock) {
			t.Fatal("无法设置测试方块")
		}
	}

	// 发送一个“嵌进墙里”的位置：终点位于墙方块内部。
	if err := protocol.WritePacketWithCompression(conn,
		encodePlayerPosition(float64(wallX)+0.5, y, z, true), compressionThreshold); err != nil {
		t.Fatal(err)
	}
	rx, _, _ := expectResyncPosition(t, conn)
	if math.Abs(rx-x) > 1e-9 {
		t.Fatalf("穿墙移动后回拉位置 x = %.3f, want %.3f", rx, x)
	}
}

// TestFallDamageFromServerPhysics 验证摔落伤害改由服务器端地面检测驱动：
// 即使客户端始终上报“未着地”，服务器也会在落到地面时结算伤害；
// 落入水中则不结算（水域中断下落）。
func TestFallDamageFromServerPhysics(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Diver")
	player := findSession(t, instance, "Diver")
	x, y, z, _, _ := player.playerPosition()

	// 从 5 格高处“下落”，客户端始终上报 onGround=false。
	// 起点高度直接写入服务器状态（正常客户端无法一包上升 5 格，
	// 会被悬空上升限制拒绝）。/list 往返作为屏障，避免与读循环并发。
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	player.setPlayerPosition(x, y+5, z, 0, 0)
	player.updateFallState(player.playerWorld(), x, y+5, z)
	for _, height := range []float64{4, 3, 2, 1, 0} {
		if err := protocol.WritePacketWithCompression(conn,
			encodePlayerPosition(x, y+height, z, false), compressionThreshold); err != nil {
			t.Fatal(err)
		}
	}
	// 落地（高度 0）时服务器应结算摔落伤害：ceil(5-3) = 2 点。
	healthPacket := expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)
	_, offset, err := protocol.DecodeVarInt(healthPacket)
	if err != nil {
		t.Fatal(err)
	}
	health, _, err := protocol.DecodeFloat32(healthPacket, offset)
	if err != nil || health != maxPlayerHealth-2 {
		t.Fatalf("摔落伤害后生命 = %v (err=%v), want %v", health, err, maxPlayerHealth-2)
	}
}

// TestSneakEdgeProtection 验证潜行边缘保护：潜行时不会走出支撑面边缘
// （完全无支撑时保持原位；部分无支撑时沿边缘滑动）。
func TestSneakEdgeProtection(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Sneaker")
	player := findSession(t, instance, "Sneaker")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnY)), int(math.Floor(spawnZ))

	// 铺平 3×3 石平台（Y=baseY），玩家站在平台中央顶面（baseY+1）。
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			instance.testWorld().SetBlock(baseX+dx, baseY, baseZ+dz, world.StoneBlock)
			for dy := 1; dy <= 2; dy++ {
				instance.testWorld().SetBlock(baseX+dx, baseY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	// /list 往返作为屏障：排空读循环后再直接写会话状态。
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	player.setPlayerPosition(spawnX, float64(baseY+1), spawnZ, 0, 0)
	player.resetFallState()
	sendPlayerInput(t, conn, protocol.PlayerInputShift)
	// 向平台外直线移动：完全无支撑，应保持原位。
	sendPlayerPosition(t, conn, spawnX+2, float64(baseY+1), spawnZ, true)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	gotX, gotY, gotZ, _, _ := player.playerPosition()
	if math.Abs(gotX-spawnX) > 1e-9 || math.Abs(gotZ-spawnZ) > 1e-9 || math.Abs(gotY-float64(baseY+1)) > 1e-9 {
		t.Fatalf("潜行走出平台：(%v,%v,%v), want (%v,%v,%v)", gotX, gotY, gotZ, spawnX, baseY+1, spawnZ)
	}

	// 对角移动：只保留有支撑的分量（沿边缘滑动）。
	sendPlayerPosition(t, conn, spawnX+2, float64(baseY+1), spawnZ+0.5, true)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	gotX, _, gotZ, _, _ = player.playerPosition()
	if math.Abs(gotX-spawnX) > 1e-9 {
		t.Fatalf("潜行滑出平台（x）：%v, want %v", gotX, spawnX)
	}
	if math.Abs(gotZ-(spawnZ+0.5)) > 1e-9 {
		t.Fatalf("潜行沿边缘滑动被拒：%v, want %v", gotZ, spawnZ+0.5)
	}
}

// TestJumpRiseLimit 验证悬空上升限制（防飞行）：一次腾空累计上升超过
// maxJumpRise 后被拒绝并回拉；正常跳跃弧不受影响。
func TestJumpRiseLimit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Flyer")
	player := findSession(t, instance, "Flyer")
	x, y, z, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	// 清空起跳通道上方的装饰/树木，保证上升路径无碰撞。
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 1; dy <= 3; dy++ {
				instance.testWorld().SetBlock(baseX+dx, baseY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}

	// 原版跳跃弧（初速度 0.42、重力 0.08、阻力 0.98）的累计上升：
	// 0.42 → 0.7532 → 1.0013 → 1.1661 → 1.2492 → 1.2522（弧顶）。
	// 全程都必须被接受：旧上限 1.2 会拒绝弧顶附近的位置包并回拉。
	apex := 0.0
	for _, dy := range []float64{0.42, 0.7532, 1.001336, 1.166109, 1.249187, 1.252223} {
		sendPlayerPosition(t, conn, x, y+dy, z, false)
		apex = dy
	}
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	if _, gotY, _, _, _ := player.playerPosition(); math.Abs(gotY-(y+apex)) > 1e-9 {
		t.Fatalf("原版跳跃弧被拒绝：%v, want %v", gotY, y+apex)
	}

	// 超过预算的持续上升（悬停作弊）：被拒绝并回拉。
	sendPlayerPosition(t, conn, x, y+apex+0.3, z, false)
	expectResyncPosition(t, conn)
	_, gotY, _, _, _ := player.playerPosition()
	if gotY > y+maxJumpRise+1e-9 {
		t.Fatalf("飞行上升未被限制：%v", gotY)
	}
}

// TestSwimUpwardInWater 验证水中游泳：入水时悬空上升预算清零，
// 连续每包 1 格的持续上游全部被接受（不触发防飞行回拉）。
func TestSwimUpwardInWater(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Swimmer")
	player := findSession(t, instance, "Swimmer")

	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	// 石头底面 + 7 格深的水柱（3×3）。
	clearPlayerArea(instance, bx, by-1, bz, 1, 8)
	for dy := 0; dy <= 6; dy++ {
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				instance.testWorld().SetBlock(bx+dx, by+dy, bz+dz, world.WaterBlock)
			}
		}
	}
	for i := 0; i <= 5; i++ {
		sendPlayerPosition(t, conn, x, float64(by+i), z, false)
	}
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	if _, gotY, _, _, _ := player.playerPosition(); math.Abs(gotY-float64(by+5)) > 1e-9 {
		t.Fatalf("水中连续上游后 y = %v, want %d（悬空上升限制未在水里清零）", gotY, by+5)
	}
}

// TestStepUpOntoSlab 验证走上半砖（0.5 格台阶）被接受：落点脚部位于半砖
// 顶面时得到支撑，不触发回拉（支撑面检测按碰撞形状顶面计算）。
func TestStepUpOntoSlab(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Stepper")
	player := findSession(t, instance, "Stepper")

	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	clearPlayerArea(instance, bx, by-1, bz, 1, 4)
	slab, ok := registry.BlockStateIDs["minecraft:oak_slab"]
	if !ok {
		t.Fatal("缺少 oak_slab 方块状态")
	}
	// 东侧一格放置半砖（默认状态为下半砖，顶面高 0.5 格）。
	if !instance.testWorld().SetBlock(bx+1, by, bz, slab) {
		t.Fatal("无法放置半砖")
	}
	sendPlayerPosition(t, conn, x, float64(by), z, true)
	sendPlayerPosition(t, conn, x+1, float64(by)+0.5, z, true)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	gotX, gotY, _, _, _ := player.playerPosition()
	if math.Abs(gotX-(x+1)) > 1e-9 || math.Abs(gotY-(float64(by)+0.5)) > 1e-9 {
		t.Fatalf("走上半砖后位置 = (%.3f, %.3f), want (%.3f, %.3f)", gotX, gotY, x+1, float64(by)+0.5)
	}
}

// TestMoveOnOneLayerSnowAndNoCollisionBlocks 验证 1 层雪无碰撞时玩家仍能站在
// 地面、正常跳跃，并能直接穿过压力板与成熟甜浆果丛而不触发穿墙回拉。
func TestMoveOnOneLayerSnowAndNoCollisionBlocks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "SnowWalker")
	player := findSession(t, instance, "SnowWalker")

	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	// 出生点附近铺石地板并清空上方，避免树木/装饰干扰移动校验。
	clearPlayerArea(instance, bx, by-1, bz, 3, 5)
	snow1, ok := registry.BlockStateWithProps("minecraft:snow", map[string]string{"layers": "1"})
	if !ok {
		t.Fatal("缺少 1 层雪状态")
	}
	plate, ok := registry.BlockStateIDs["minecraft:stone_pressure_plate"]
	if !ok {
		t.Fatal("缺少石压力板状态")
	}
	berryBase, ok := registry.BlockStateIDs["minecraft:sweet_berry_bush"]
	if !ok {
		t.Fatal("缺少甜浆果丛状态")
	}
	w := instance.testWorld()
	// 雪/压力板/甜浆果丛都放在玩家脚部所在层：无碰撞时应能直接站在其方块内。
	if !w.SetBlock(bx+1, by, bz, snow1) ||
		!w.SetBlock(bx+2, by, bz, plate) ||
		!w.SetBlock(bx+3, by, bz, berryBase+3) {
		t.Fatal("无法放置测试方块")
	}

	baseX, baseY, baseZ := float64(bx)+0.5, float64(by), float64(bz)+0.5
	assertAt := func(wantX, wantY, wantZ float64, label string) {
		t.Helper()
		processBarrier(t, conn)
		gotX, gotY, gotZ, _, _ := player.playerPosition()
		if math.Abs(gotX-wantX) > 1e-9 || math.Abs(gotY-wantY) > 1e-9 || math.Abs(gotZ-wantZ) > 1e-9 {
			t.Fatalf("%s 后位置 = (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)",
				label, gotX, gotY, gotZ, wantX, wantY, wantZ)
		}
	}

	sendPlayerPosition(t, conn, baseX, baseY, baseZ, true)
	assertAt(baseX, baseY, baseZ, "回到地面")

	// 进入 1 层雪：雪无碰撞，脚底仍由下方石头支撑。
	snowX := float64(bx+1) + 0.5
	sendPlayerPosition(t, conn, snowX, baseY, baseZ, true)
	assertAt(snowX, baseY, baseZ, "走进 1 层雪")

	// 原版跳跃弧的前两个位置（仍在无碰撞雪的方块内），不能因雪层触发回拉。
	jumpY := baseY + 0.7532
	sendPlayerPosition(t, conn, snowX, baseY+0.42, baseZ, false)
	sendPlayerPosition(t, conn, snowX, jumpY, baseZ, false)
	assertAt(snowX, jumpY, baseZ, "在 1 层雪上跳跃")
	sendPlayerPosition(t, conn, snowX, baseY, baseZ, true)
	assertAt(snowX, baseY, baseZ, "落回 1 层雪地面")

	// 穿过压力板：压力板无碰撞。
	plateX := float64(bx+2) + 0.5
	sendPlayerPosition(t, conn, plateX, baseY, baseZ, true)
	assertAt(plateX, baseY, baseZ, "穿过压力板")

	// 穿过成熟甜浆果丛：全部 age 均无碰撞。
	berryX := float64(bx+3) + 0.5
	sendPlayerPosition(t, conn, berryX, baseY, baseZ, true)
	assertAt(berryX, baseY, baseZ, "穿过成熟甜浆果丛")
}
