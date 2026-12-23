//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// matrixSync 用 Ping/Pong 做会话级屏障：服务器按顺序处理读循环中的包，
// 收到同值 Pong 说明此前所有输入序列均已处理完，且不受聊天命令限流影响。
func matrixSync(t *testing.T, conn net.Conn) {
	t.Helper()
	value := time.Now().UnixNano()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPingRequest)
	packet = protocol.AppendInt64(packet, value)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	var resyncID int32
	var sawResync bool
	expectPlayPacketObserved(t, conn, protocol.PlayPacketIDPongResponse, func(id int32, payload []byte) {
		if id != protocol.PlayPacketIDSynchronizePlayerPos || sawResync {
			return
		}
		_, offset, err := protocol.DecodeVarInt(payload)
		if err != nil {
			return
		}
		resyncID, _, err = protocol.DecodeVarInt(payload[offset:])
		if err == nil {
			sawResync = true
		}
	})
	if sawResync {
		confirm := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDConfirmTeleportation)
		confirm = protocol.AppendVarInt(confirm, resyncID)
		if err := protocol.WritePacketWithCompression(conn, confirm, compressionThreshold); err != nil {
			t.Fatal(err)
		}
	}
}

// sendMatrixReleaseUse 发送 Player Action(RELEASE_USE_ITEM=5) 释放使用键。
func sendMatrixReleaseUse(t *testing.T, conn interface{ Write([]byte) (int, error) }) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerAction)
	packet = protocol.AppendVarInt(packet, 5)
	packet = protocol.AppendInt64(packet, 0)
	packet = append(packet, 0)
	packet = protocol.AppendVarInt(packet, 0)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// TestMovementAntiCheatNetworkSequenceMatrix 用真实网络包与固定输入序列覆盖
// 移动/战斗反作弊的关键合法与非法路径：
//
//	正常跳跃、疾跑跳、落地、击退、鞘翅滑翔、水面、气泡柱、蛛网、细雪、
//	漂浮、骑乘，以及拉弓/进食/格挡时超速移动被拒绝并回拉。
//
// 每个场景使用独立场地，先发同步屏障确认上一序列全部处理完，再重置玩家
// 状态，最后逐包校验服务器位置/回拉结果。
func TestMovementAntiCheatNetworkSequenceMatrix(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Matrix")
	defer conn.Close()
	player := findSession(t, instance, "Matrix")
	w := instance.testWorld()
	spawnX, spawnY, spawnZ, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnY)), int(math.Floor(spawnZ))
	flattenTestArea(instance, baseX, baseY, baseZ, 14)

	prepare := func(offX, offZ int) (float64, float64, float64) {
		t.Helper()
		matrixSync(t, conn)
		if player.mountedVehicle.Load() != 0 {
			instance.dismountVehicle(player)
		}
		player.cancelUseItem()
		player.clearEffects()
		player.elytraGliding.Store(false)
		player.flying.Store(false)
		player.setSprinting(false)
		player.sneaking = false
		player.airRise = 0
		player.airHoverTicks = 0
		player.slimeBounceRise = 0
		player.moveSpeedStreak = 0
		player.moveExcessBudget = 0
		player.lastMoveTime = time.Time{}
		player.inventory.Set(player.selectedHotbarSlot(), item.Empty())
		player.inventory.Set(item.SlotChest, item.Empty())
		player.stateMu.Lock()
		player.health = maxPlayerHealth
		player.food = maxPlayerFood
		player.saturation = playerSaturation
		player.dead.Store(false)
		player.lastHurt = time.Time{}
		player.stateMu.Unlock()
		x := float64(baseX+offX) + 0.5
		z := float64(baseZ+offZ) + 0.5
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				w.SetBlock(baseX+offX+dx, baseY-1, baseZ+offZ+dz, world.StoneBlock)
				for dy := 0; dy <= 10; dy++ {
					w.SetBlock(baseX+offX+dx, baseY+dy, baseZ+offZ+dz, world.AirBlock)
				}
			}
		}
		player.setPlayerPosition(x, float64(baseY), z, 0, 0)
		player.resetFallState()
		return x, float64(baseY), z
	}
	assertAt := func(x, y, z float64, label string) {
		t.Helper()
		matrixSync(t, conn)
		gx, gy, gz, _, _ := player.playerPosition()
		if math.Abs(gx-x) > 1e-6 || math.Abs(gy-y) > 1e-6 || math.Abs(gz-z) > 1e-6 {
			t.Fatalf("%s 后位置 = (%.4f, %.4f, %.4f), want (%.4f, %.4f, %.4f)", label, gx, gy, gz, x, y, z)
		}
	}

	t.Run("normal_jump_and_landing", func(t *testing.T) {
		x, y, z := prepare(-8, -8)
		arc := []float64{0.42, 0.7532, 1.001336, 1.166109, 1.249187, 1.252223}
		for _, dy := range arc {
			sendPlayerPosition(t, conn, x, y+dy, z, false)
		}
		sendPlayerPosition(t, conn, x, y, z, true)
		assertAt(x, y, z, "正常跳跃并落地")
	})

	t.Run("sprint_jump", func(t *testing.T) {
		x, y, z := prepare(0, -8)
		sendPlayerInput(t, conn, protocol.PlayerInputSprint|protocol.PlayerInputJump)
		matrixSync(t, conn)
		if !player.sprintingStatus() {
			t.Fatal("Player Input 未进入疾跑")
		}
		arc := []float64{0.42, 0.7532, 1.001336, 1.166109, 1.249187}
		for i, dy := range arc {
			sendPlayerPosition(t, conn, x+0.28*float64(i+1), y+dy, z, false)
		}
		endX := x + 0.28*float64(len(arc)+1)
		sendPlayerPosition(t, conn, endX, y, z, true)
		sendPlayerInput(t, conn, 0)
		assertAt(endX, y, z, "疾跑跳落地")
	})

	t.Run("knockback", func(t *testing.T) {
		x, y, z := prepare(-8, -4)
		if !instance.damagePlayer(player, 3, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
			t.Fatal("击退前受伤未生效")
		}
		// 原版击退弧：水平 0.4/tick，竖直 0.36 衰减到落地。
		seq := []struct {
			dx, dy float64
			ground bool
		}{
			{0.4, 0.36, false},
			{0.72, 0.68, false},
			{1.02, 0.86, false},
			{1.24, 0.90, false},
			{1.40, 0.0, true},
		}
		for _, step := range seq {
			sendPlayerPosition(t, conn, x+step.dx, y+step.dy, z, step.ground)
		}
		assertAt(x+1.40, y, z, "击退位移序列")
		if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
			t.Fatalf("击退受伤后生命 = %v, want < %v", health, maxPlayerHealth)
		}
	})

	t.Run("elytra_glide", func(t *testing.T) {
		x, y, z := prepare(0, -4)
		elytra, err := item.FromName("minecraft:elytra", 1)
		if err != nil {
			t.Fatal(err)
		}
		player.inventory.Set(item.SlotChest, elytra)
		sendPlayerInput(t, conn, 0)
		waitFor(t, func() bool { return player.wearingElytra() }, "鞘翅装备快照未刷新")
		// 先通过正常腾空位置包进入 airborne，再发跳跃位启动滑翔。
		sendPlayerPosition(t, conn, x, y+0.5, z, false)
		sendPlayerPosition(t, conn, x, y+1.0, z, false)
		sendPlayerInput(t, conn, protocol.PlayerInputJump)
		matrixSync(t, conn)
		if !player.elytraGliding.Load() {
			t.Fatal("网络跳跃输入未启动鞘翅滑翔")
		}
		// 连续爬升超过普通跳跃 1.3 格预算，滑翔豁免必须接受。
		for i := 1; i <= 4; i++ {
			sendPlayerPosition(t, conn, x+0.5*float64(i), y+1.0+0.5*float64(i), z, false)
		}
		assertAt(x+2.0, y+3.0, z, "鞘翅滑翔爬升")
	})

	t.Run("water_ascend", func(t *testing.T) {
		x, y, z := prepare(8, -4)
		bx, bz := int(math.Floor(x)), int(math.Floor(z))
		for dy := 0; dy <= 5; dy++ {
			for dx := -1; dx <= 1; dx++ {
				for dz := -1; dz <= 1; dz++ {
					w.SetBlock(bx+dx, baseY+dy, bz+dz, world.WaterBlock)
				}
			}
		}
		for i := 1; i <= 4; i++ {
			sendPlayerPosition(t, conn, x, y+float64(i), z, false)
		}
		assertAt(x, y+4, z, "水中连续上游")
	})

	t.Run("bubble_column", func(t *testing.T) {
		x, y, z := prepare(-8, 0)
		bx, bz := int(math.Floor(x)), int(math.Floor(z))
		soul, ok := registry.BlockStateIDs["minecraft:soul_sand"]
		if !ok {
			t.Fatal("缺少灵魂沙")
		}
		bubble, ok := registry.BlockStateIDs["minecraft:bubble_column"]
		if !ok {
			t.Fatal("缺少气泡柱")
		}
		w.SetBlock(bx, baseY-1, bz, soul)
		for dy := 0; dy <= 5; dy++ {
			w.SetBlock(bx, baseY+dy, bz, bubble)
		}
		for i := 1; i <= 4; i++ {
			sendPlayerPosition(t, conn, x, y+float64(i), z, false)
		}
		assertAt(x, y+4, z, "气泡柱上升")
	})

	t.Run("cobweb", func(t *testing.T) {
		x, y, z := prepare(0, 0)
		cobweb, ok := registry.BlockStateIDs["minecraft:cobweb"]
		if !ok {
			t.Fatal("缺少蛛网")
		}
		bx, bz := int(math.Floor(x)), int(math.Floor(z))
		w.SetBlock(bx, baseY, bz, cobweb)
		w.SetBlock(bx, baseY+1, bz, cobweb)
		// 蛛网内原版几乎无速度：连续近零位移/缓慢上升不应触发悬停回拉。
		for i := 1; i <= 12; i++ {
			sendPlayerPosition(t, conn, x, y+0.05*float64(i), z, false)
		}
		assertAt(x, y+0.6, z, "蛛网缓慢移动")
	})

	t.Run("powder_snow", func(t *testing.T) {
		x, y, z := prepare(8, 0)
		powder, ok := registry.BlockStateIDs["minecraft:powder_snow"]
		if !ok {
			t.Fatal("缺少细雪")
		}
		bx, bz := int(math.Floor(x)), int(math.Floor(z))
		w.SetBlock(bx, baseY, bz, powder)
		w.SetBlock(bx, baseY+1, bz, powder)
		// 细雪无碰撞且重置下落/上升预算：缓慢下沉序列应被接受。
		for i := 1; i <= 8; i++ {
			sendPlayerPosition(t, conn, x, y+1.8-0.1*float64(i), z, false)
		}
		assertAt(x, y+1.0, z, "细雪缓降")
	})

	t.Run("levitation", func(t *testing.T) {
		x, y, z := prepare(-8, 4)
		player.applyEffect(registry.MobEffectLevitation, 200, 0, false)
		sendPlayerPosition(t, conn, x, y, z, true)
		for i := 1; i <= 5; i++ {
			sendPlayerPosition(t, conn, x, y+0.5*float64(i), z, false)
		}
		assertAt(x, y+2.5, z, "漂浮上升")
	})

	t.Run("riding", func(t *testing.T) {
		x, y, z := prepare(0, 4)
		boat := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, x, y, z)
		if !instance.tryMountVehicle(player, boat.ID) {
			t.Fatal("上船失败")
		}
		matrixSync(t, conn)
		rx, ry, rz, _, _ := player.playerPosition()
		// 骑乘时普通 Player Position 必须被忽略，不应把玩家从座位拉走。
		sendPlayerPosition(t, conn, rx+8, ry, rz+8, true)
		assertAt(rx, ry, rz, "骑乘时忽略普通位置包")
		// Move Vehicle 才是坐骑位置输入：合法包同步船与骑手座位。
		sendServerboundMoveVehicle(t, conn, x+2, y, z+1, 90, 0, true)
		matrixSync(t, conn)
		instance.entityMu.Lock()
		bx, by, bz := boat.X, boat.Y, boat.Z
		instance.entityMu.Unlock()
		if math.Abs(bx-(x+2)) > 1e-9 || math.Abs(by-y) > 1e-9 || math.Abs(bz-(z+1)) > 1e-9 {
			t.Fatalf("Move Vehicle 后船位置 = (%.3f, %.3f, %.3f)", bx, by, bz)
		}
		rx, ry, rz, _, _ = player.playerPosition()
		assertAt(bx, by+vehicleSeatHeight, bz, "Move Vehicle 同步骑手")
	})

	usingItemRejected := func(t *testing.T, label string, setup func(x, y, z float64)) {
		t.Helper()
		x, y, z := prepare(0, 8)
		setup(x, y, z)
		sendUseItem(t, conn)
		matrixSync(t, conn)
		// 使用物品时移动速度上限 20%：3 格单包 > 10×0.2=2 格，必须回拉。
		sendPlayerPosition(t, conn, x+3, y, z, true)
		rx, ry, rz := expectResyncPosition(t, conn)
		if math.Abs(rx-x) > 1e-6 || math.Abs(ry-y) > 1e-6 || math.Abs(rz-z) > 1e-6 {
			t.Fatalf("%s 被拒后回拉位置 = (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)", label, rx, ry, rz, x, y, z)
		}
		sendMatrixReleaseUse(t, conn)
		matrixSync(t, conn)
	}

	t.Run("bow_draw_rejects_speed", func(t *testing.T) {
		usingItemRejected(t, "拉弓", func(x, y, z float64) {
			bow, err := item.FromName("minecraft:bow", 1)
			if err != nil {
				t.Fatal(err)
			}
			player.inventory.Set(player.selectedHotbarSlot(), bow)
		})
		if player.bowCharging {
			t.Fatal("释放使用键后仍处于拉弓状态")
		}
	})

	t.Run("eating_rejects_speed", func(t *testing.T) {
		x, y, z := prepare(-8, 8)
		bread, err := item.FromName("minecraft:bread", 1)
		if err != nil {
			t.Fatal(err)
		}
		player.inventory.Set(player.selectedHotbarSlot(), bread)
		player.stateMu.Lock()
		player.health = maxPlayerHealth - 4
		player.food = 10
		player.saturation = 0
		player.stateMu.Unlock()
		sendUseItem(t, conn)
		matrixSync(t, conn)
		if !player.isEating() {
			t.Fatal("Use Item 未开始进食")
		}
		sendPlayerPosition(t, conn, x+3, y, z, true)
		rx, ry, rz := expectResyncPosition(t, conn)
		if math.Abs(rx-x) > 1e-6 || math.Abs(ry-y) > 1e-6 || math.Abs(rz-z) > 1e-6 {
			t.Fatalf("进食被拒后回拉位置 = (%.3f, %.3f, %.3f)", rx, ry, rz)
		}
		sendMatrixReleaseUse(t, conn)
		matrixSync(t, conn)
		if player.isEating() {
			t.Fatal("释放使用键后仍在进食")
		}
	})

	t.Run("shield_blocking_rejects_speed", func(t *testing.T) {
		x, y, z := prepare(8, 8)
		shield, err := item.FromName("minecraft:shield", 1)
		if err != nil {
			t.Fatal(err)
		}
		player.inventory.Set(player.selectedHotbarSlot(), shield)
		sendUseItem(t, conn)
		matrixSync(t, conn)
		if !player.blocking.Load() {
			t.Fatal("Use Item 未进入盾牌格挡")
		}
		sendPlayerPosition(t, conn, x+3, y, z, true)
		rx, ry, rz := expectResyncPosition(t, conn)
		if math.Abs(rx-x) > 1e-6 || math.Abs(ry-y) > 1e-6 || math.Abs(rz-z) > 1e-6 {
			t.Fatalf("格挡被拒后回拉位置 = (%.3f, %.3f, %.3f)", rx, ry, rz)
		}
		sendMatrixReleaseUse(t, conn)
		matrixSync(t, conn)
		if player.blocking.Load() {
			t.Fatal("释放使用键后仍在格挡")
		}
	})
}
