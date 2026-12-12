//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 1.21.11 HappyGhast（反编译 cwk/cgu/cfr）行为回归：
//   - 幼年 Ghastling 使用 AgeableMob Baby 元数据、0.2375 年龄比例和雪球
//     加速成长；
//   - 挽具装备在 EquipmentSlot.BODY（协议槽 6），不是 Saddle；
//   - 四个乘客座位位于 y=4.0 的四个附着点；
//   - 只有成年且装备挽具的快乐恶魂接受骑手 Move Vehicle；
//   - continuousHeal 在云层/雨中每 20 tick、否则每 600 tick 恢复 1 点。

// f24GhastInteract 模拟玩家主手右键目标生物。
func f24GhastInteract(t *testing.T, instance *Server, player *session, targetID int32) {
	t.Helper()
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
}

// f24GhastBoolMetadata 返回 mobMetadataPackets 中指定索引的布尔元数据值。
func f24GhastBoolMetadata(t *testing.T, m *mob, index uint8) (value bool, found bool) {
	t.Helper()
	for _, packet := range mobMetadataPackets(m) {
		if len(packet) == 0 {
			continue
		}
		_, n, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("元数据包 packet id: %v", err)
		}
		offset := n
		if offset >= len(packet) {
			continue
		}
		_, n, err = protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatalf("元数据包 entity id: %v", err)
		}
		offset += n
		if offset+1 > len(packet) || packet[offset] != index {
			continue
		}
		offset++
		dataType, n, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatalf("元数据值类型: %v", err)
		}
		offset += n
		if dataType != 8 || offset >= len(packet) {
			continue
		}
		return packet[offset] != 0, true
	}
	return false, false
}

// f24GhastSpawnAdult 生成一只确定性成年快乐恶魂（addMob 对 ageable 生物
// 有 5% 随机幼年判定）。
func f24GhastSpawnAdult(t *testing.T, instance *Server, x, y, z float64) *mob {
	t.Helper()
	ghast := instance.addMob(world.DimensionOverworld, mobHappyGhast, x, y, z)
	if ghast == nil {
		t.Fatal("无法生成快乐恶魂")
	}
	instance.entityMu.Lock()
	ghast.Baby = false
	ghast.AgeTicks = 0
	instance.entityMu.Unlock()
	return ghast
}

// f24GhastSetHarness 直接给成年快乐恶魂的 body 槽写入挽具。
func f24GhastSetHarness(t *testing.T, instance *Server, m *mob) item.Stack {
	t.Helper()
	harness := testStack(t, "minecraft:red_harness", 1)
	instance.entityMu.Lock()
	m.Saddle = false
	m.Equipment[protocol.EquipmentBody] = harness
	instance.entityMu.Unlock()
	return harness
}

// f24GhastAssertSeat 断言玩家位于指定世界坐标（1e-9 容差）。
func f24GhastAssertSeat(t *testing.T, player *session, x, y, z float64) {
	t.Helper()
	px, py, pz, _, _ := player.playerPosition()
	if math.Abs(px-x) > 1e-9 || math.Abs(py-y) > 1e-9 || math.Abs(pz-z) > 1e-9 {
		t.Fatalf("座位 = (%v,%v,%v), want (%v,%v,%v)", px, py, pz, x, y, z)
	}
}

// TestF24GhastBabyAgeableMetadataAndGrowth 验证 Ghastling：
//   - mob 类型标记为 ageable，Baby 元数据索引 16 为 true；
//   - 幼年座位比例是 HappyGhast.getAgeScale 的 0.2375；
//   - 喂雪球按 AgeableMob 每次减少 10% 剩余成长；
//   - AgeTicks 归零后转为成年并清除 Baby 元数据；
//   - 成年 HappyGhast.canFallInLove=false，喂雪球不会进入求偶。
func TestF24GhastBabyAgeableMetadataAndGrowth(t *testing.T) {
	instance := newHopperTestServer(t)
	if !mobKinds[mobHappyGhast].ageable {
		t.Fatal("happy ghast 未标记为 ageable")
	}
	baby := instance.addBabyMob(world.DimensionOverworld, mobHappyGhast, 8.5, 64, 8.5)
	if baby == nil {
		t.Fatal("无法生成幼年快乐恶魂")
	}
	instance.entityMu.Lock()
	isBaby := baby.Baby
	ageTicks := baby.AgeTicks
	instance.entityMu.Unlock()
	if !isBaby || ageTicks != mobBabyGrowTicks {
		t.Fatalf("Ghastling Baby/AgeTicks = %v/%d, want true/%d", isBaby, ageTicks, mobBabyGrowTicks)
	}
	if got := mobSeatScale(baby); got != f24GhastBabyScale {
		t.Fatalf("Ghastling 年龄比例 = %v, want %v", got, f24GhastBabyScale)
	}
	if value, found := f24GhastBoolMetadata(t, baby, protocol.EntityMetadataAgeableBabyIndex); !found || !value {
		t.Fatalf("Ghastling Baby 元数据 = (%v,%v), want (true,true)", value, found)
	}
	if !mobAcceptsFood(mobHappyGhast, testStack(t, "minecraft:snowball", 1)) {
		t.Fatal("雪球不在 happy_ghast_food 标签中")
	}

	feeder := newEntityTestSession(t, instance, "F24GhastFeeder", 701)
	feeder.setPlayerPosition(8.5, 64, 8.5, 0, 0)
	slot := feeder.selectedHotbarSlot()
	feeder.inventory.Set(slot, testStack(t, "minecraft:snowball", 2))
	f24GhastInteract(t, instance, feeder, baby.ID)
	instance.entityMu.Lock()
	fedAge := baby.AgeTicks
	instance.entityMu.Unlock()
	if want := mobBabyGrowTicks - max(1, mobBabyGrowTicks/10); fedAge != want {
		t.Fatalf("喂雪球后 AgeTicks = %d, want %d", fedAge, want)
	}
	if got := feeder.inventory.Get(slot); got.Count != 1 {
		t.Fatalf("喂食后雪球数量 = %d, want 1", got.Count)
	}

	instance.entityMu.Lock()
	baby.AgeTicks = 1
	instance.entityMu.Unlock()
	runTicks(instance, 1)
	instance.entityMu.Lock()
	grown := !baby.Baby
	instance.entityMu.Unlock()
	if !grown {
		t.Fatal("AgeTicks 归零后 Ghastling 未成长")
	}

	adult := f24GhastSpawnAdult(t, instance, 8.5, 64, 8.5)
	adultFeeder := newEntityTestSession(t, instance, "F24GhastAdultFeeder", 702)
	adultFeeder.setPlayerPosition(8.5, 64, 8.5, 0, 0)
	adultSlot := adultFeeder.selectedHotbarSlot()
	adultFeeder.inventory.Set(adultSlot, testStack(t, "minecraft:snowball", 1))
	f24GhastInteract(t, instance, adultFeeder, adult.ID)
	instance.entityMu.Lock()
	loveTicks := adult.LoveTicks
	instance.entityMu.Unlock()
	if loveTicks != 0 {
		t.Fatalf("成年快乐恶魂不应进入求偶，LoveTicks = %d", loveTicks)
	}
	if got := adultFeeder.inventory.Get(adultSlot); got.Count != 1 {
		t.Fatalf("成年快乐恶魂吃掉了雪球：剩余 %d", got.Count)
	}
}

// TestF24GhastHarnessBodyEquipment 验证挽具装备：
//   - 挽具写入 body 槽（协议槽 6）并发送完整 Set Equipment；
//   - 不再使用 Saddle/错误的元数据索引 17（该索引是 DATA_IS_LEASH_HOLDER）；
//   - 幼年 Ghastling 拒绝挽具；
//   - 未装挽具的成年个体不能骑乘，装好后可以。
func TestF24GhastHarnessBodyEquipment(t *testing.T) {
	instance := newHopperTestServer(t)
	ghast := f24GhastSpawnAdult(t, instance, 12.5, 64, 12.5)
	player := newEntityTestSession(t, instance, "F24GhastHarness", 711)
	player.setPlayerPosition(12.5, 64, 12.5, 0, 0)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:red_harness", 1))
	f24GhastInteract(t, instance, player, ghast.ID)

	instance.entityMu.Lock()
	body := ghast.Equipment[protocol.EquipmentBody]
	saddled := ghast.Saddle
	packet := mobEquipmentPacket(ghast)
	wantPacket := encodeEquipmentPacket(ghast.ID, &ghast.Equipment)
	instance.entityMu.Unlock()
	if name, _ := registry.ItemName(body.ItemID); name != "minecraft:red_harness" || body.Count != 1 {
		t.Fatalf("body 槽 = %q × %d, want red_harness × 1", name, body.Count)
	}
	if saddled {
		t.Fatal("快乐恶魂挽具不应写入 Saddle")
	}
	if packet == nil || !bytes.Equal(packet, wantPacket) {
		t.Fatal("挽具 Set Equipment 缺少 body 槽")
	}
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("装备挽具后手中仍有 %d 个物品", got.Count)
	}
	foundEquipment := false
	for _, late := range mobMetadataPackets(ghast) {
		if bytes.Equal(late, wantPacket) {
			foundEquipment = true
			break
		}
	}
	if !foundEquipment {
		t.Fatal("迟到跟踪的元数据缺少挽具装备")
	}

	if !instance.tryPigInteraction(player, ghast.ID) {
		t.Fatal("空手右键已装备挽具的快乐恶魂应进入骑乘")
	}
	instance.entityMu.Lock()
	mounted := ghast.Passenger == player
	instance.entityMu.Unlock()
	if !mounted || player.mountedVehicle.Load() != ghast.ID {
		t.Fatalf("骑乘状态错误：passenger=%v mounted=%d", mounted, player.mountedVehicle.Load())
	}

	unharnessed := f24GhastSpawnAdult(t, instance, 12.5, 64, 12.5)
	rider := newEntityTestSession(t, instance, "F24GhastNoHarness", 712)
	rider.setPlayerPosition(12.5, 64, 12.5, 0, 0)
	if instance.tryPigInteraction(rider, unharnessed.ID) {
		t.Fatal("未装挽具的快乐恶魂不应接受骑乘")
	}

	baby := instance.addBabyMob(world.DimensionOverworld, mobHappyGhast, 12.5, 64, 12.5)
	if baby == nil {
		t.Fatal("无法生成 Ghastling")
	}
	babyFeeder := newEntityTestSession(t, instance, "F24GhastBabyHarness", 713)
	babyFeeder.setPlayerPosition(12.5, 64, 12.5, 0, 0)
	babySlot := babyFeeder.selectedHotbarSlot()
	babyFeeder.inventory.Set(babySlot, testStack(t, "minecraft:red_harness", 1))
	f24GhastInteract(t, instance, babyFeeder, baby.ID)
	instance.entityMu.Lock()
	babyBody := baby.Equipment[protocol.EquipmentBody]
	instance.entityMu.Unlock()
	if !babyBody.IsEmpty() {
		t.Fatal("幼年 Ghastling 不应装备挽具")
	}
	if got := babyFeeder.inventory.Get(babySlot); got.Count != 1 {
		t.Fatalf("幼年 Ghastling 消耗了挽具：剩余 %d", got.Count)
	}
}

// TestF24GhastFourPassengerSeats 验证快乐恶魂的四个乘客座位：
//   - 最多 4 名乘客，第 5 名被拒绝；
//   - 座位是 EntityType.happy_ghast 的 (0,4,1.7)/(-1.7,4,0)/
//     (0,4,-1.7)/(1.7,4,0) 四个附着点；
//   - 下坐骑后乘客列表前移，仍在座上的乘客移动到新座位。
func TestF24GhastFourPassengerSeats(t *testing.T) {
	instance := newHopperTestServer(t)
	if got := mobMaxPassengers(mobHappyGhast); got != 4 {
		t.Fatalf("快乐恶魂乘客上限 = %d, want 4", got)
	}
	ghast := f24GhastSpawnAdult(t, instance, 20.5, 64, 20.5)
	f24GhastSetHarness(t, instance, ghast)

	riders := make([]*session, 5)
	for i := range riders {
		riders[i] = newEntityTestSession(t, instance, "F24GhastSeat", int32(721+i))
		riders[i].setPlayerPosition(20.5, 64, 20.5, 0, 0)
	}
	for i := 0; i < 4; i++ {
		if !instance.tryPigInteraction(riders[i], ghast.ID) {
			t.Fatalf("第 %d 名乘客未能上坐骑", i+1)
		}
	}
	if instance.tryPigInteraction(riders[4], ghast.ID) {
		t.Fatal("快乐恶魂不应接受第 5 名乘客")
	}

	instance.entityMu.Lock()
	slots := mobPassengerSlots(ghast)
	ids := mobPassengerIDs(ghast)
	instance.entityMu.Unlock()
	want := [][2]float64{{0, 1.7}, {-1.7, 0}, {0, -1.7}, {1.7, 0}}
	for i := range want {
		if slots[i] != riders[i] {
			t.Fatalf("第 %d 个座位乘客错误", i)
		}
		f24GhastAssertSeat(t, riders[i], 20.5+want[i][0], 68, 20.5+want[i][1])
	}
	if len(ids) != 4 {
		t.Fatalf("Set Passengers 数量 = %d, want 4", len(ids))
	}
	for i := range ids {
		if ids[i] != riders[i].entityID {
			t.Fatalf("Set Passengers[%d] = %d, want %d", i, ids[i], riders[i].entityID)
		}
	}

	// 主骑手下坐骑：后三名乘客依次前移一格并重新定位。
	instance.dismountVehicle(riders[0])
	instance.entityMu.Lock()
	slots = mobPassengerSlots(ghast)
	instance.entityMu.Unlock()
	if slots[0] != riders[1] || slots[1] != riders[2] || slots[2] != riders[3] || slots[3] != nil {
		t.Fatal("下坐骑后乘客列表未前移")
	}
	f24GhastAssertSeat(t, riders[1], 20.5, 68, 22.2)
	f24GhastAssertSeat(t, riders[2], 18.8, 68, 20.5)
	f24GhastAssertSeat(t, riders[3], 20.5, 68, 18.8)

	for _, rider := range riders[1:4] {
		instance.dismountVehicle(rider)
	}
	instance.entityMu.Lock()
	count := ghast.passengerCount()
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("全部下坐骑后仍有 %d 名乘客", count)
	}
	for _, rider := range riders[1:4] {
		if rider.mountedVehicle.Load() != 0 {
			t.Fatalf("下坐骑后 mountedVehicle = %d", rider.mountedVehicle.Load())
		}
	}
}

// TestF24GhastMoveVehicleControlsFlight 验证快乐恶魂的骑手 Move Vehicle：
//   - 成年且装备挽具时接受主骑手包，并同步全部四个乘客座位；
//   - 只有第一乘客（getControllingPassenger）能控制；
//   - 未装备挽具或幼年个体即使有残留乘客也不接受飞行控制。
func TestF24GhastMoveVehicleControlsFlight(t *testing.T) {
	instance := newHopperTestServer(t)
	ghast := f24GhastSpawnAdult(t, instance, 30.5, 80, 30.5)
	f24GhastSetHarness(t, instance, ghast)
	first := newEntityTestSession(t, instance, "F24GhastPilot", 731)
	second := newEntityTestSession(t, instance, "F24GhastCopilot", 732)
	for _, player := range []*session{first, second} {
		player.setPlayerPosition(30.5, 80, 30.5, 0, 0)
		if !instance.tryPigInteraction(player, ghast.ID) {
			t.Fatal("乘客未能上坐骑")
		}
	}

	instance.handleMoveVehicle(first, protocol.MoveVehicle{
		X: 32.5, Y: 81, Z: 33.5, Yaw: 90, Pitch: 10, OnGround: false,
	})
	instance.entityMu.Lock()
	movedX, movedY, movedZ := ghast.X, ghast.Y, ghast.Z
	yaw, pitch := ghast.Yaw, ghast.Pitch
	instance.entityMu.Unlock()
	if movedX != 32.5 || movedY != 81 || movedZ != 33.5 || yaw != 90 || pitch != 10 {
		t.Fatalf("快乐恶魂未接受 Move Vehicle：pos=(%v,%v,%v) yaw/pitch=%v/%v",
			movedX, movedY, movedZ, yaw, pitch)
	}
	// yaw=90°：本地 +Z 旋转到 -X，本地 -X 旋转到 -Z。
	f24GhastAssertSeat(t, first, 30.8, 85, 33.5)
	f24GhastAssertSeat(t, second, 32.5, 85, 31.8)

	// 第二乘客不是 controlling passenger，不能移动快乐恶魂。
	instance.handleMoveVehicle(second, protocol.MoveVehicle{
		X: 40, Y: 90, Z: 40, Yaw: 0, Pitch: 0, OnGround: false,
	})
	instance.entityMu.Lock()
	unchanged := ghast.X == 32.5 && ghast.Z == 33.5
	instance.entityMu.Unlock()
	if !unchanged {
		t.Fatal("非主骑手的 Move Vehicle 改变了快乐恶魂位置")
	}

	unharnessed := f24GhastSpawnAdult(t, instance, 50.5, 80, 50.5)
	stowaway := newEntityTestSession(t, instance, "F24GhastStowaway", 733)
	stowaway.setPlayerPosition(50.5, 80, 50.5, 0, 0)
	instance.entityMu.Lock()
	unharnessed.Passenger = stowaway
	instance.entityMu.Unlock()
	stowaway.mountedVehicle.Store(unharnessed.ID)
	instance.handleMoveVehicle(stowaway, protocol.MoveVehicle{
		X: 60, Y: 90, Z: 60, Yaw: 0, Pitch: 0, OnGround: false,
	})
	instance.entityMu.Lock()
	still := unharnessed.X == 50.5 && unharnessed.Z == 50.5
	instance.entityMu.Unlock()
	if !still {
		t.Fatal("未装挽具的快乐恶魂接受了 Move Vehicle")
	}

	baby := instance.addBabyMob(world.DimensionOverworld, mobHappyGhast, 70.5, 80, 70.5)
	if baby == nil {
		t.Fatal("无法生成 Ghastling")
	}
	f24GhastSetHarness(t, instance, baby)
	babyRider := newEntityTestSession(t, instance, "F24GhastBabyPilot", 734)
	babyRider.setPlayerPosition(70.5, 80, 70.5, 0, 0)
	instance.entityMu.Lock()
	baby.Passenger = babyRider
	instance.entityMu.Unlock()
	babyRider.mountedVehicle.Store(baby.ID)
	instance.handleMoveVehicle(babyRider, protocol.MoveVehicle{
		X: 80, Y: 90, Z: 80, Yaw: 0, Pitch: 0, OnGround: false,
	})
	instance.entityMu.Lock()
	babyStill := baby.X == 70.5 && baby.Z == 70.5
	instance.entityMu.Unlock()
	if !babyStill {
		t.Fatal("幼年 Ghastling 接受了 Move Vehicle")
	}
}

// TestF24GhastContinuousHealing 验证 HappyGhast.continuousHeal：
//   - 普通环境每 600 tick 恢复 1 点；
//   - 云层（脚部 y+4 进入 192 层）每 20 tick 恢复 1 点；
//   - 降雨中每 20 tick 恢复 1 点；
//   - 受击无敌帧或生命已满时不恢复。
func TestF24GhastContinuousHealing(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 6, 6, 4)
	ghast := f24GhastSpawnAdult(t, instance, 6.5, float64(groundY+1), 6.5)

	t.Run("普通环境 600 tick", func(t *testing.T) {
		instance.entityMu.Lock()
		ghast.Health = 10
		ghast.HappyGhastHealTicks = 0
		ghast.HurtCooldown = 0
		instance.entityMu.Unlock()
		for i := 0; i < f24GhastSlowHealingTicks-1; i++ {
			if instance.f24GhastTickHealing(ghast) {
				t.Fatalf("第 %d tick 提前治疗", i+1)
			}
		}
		instance.entityMu.Lock()
		before := ghast.Health
		instance.entityMu.Unlock()
		if before != 10 {
			t.Fatalf("600 tick 前生命 = %v, want 10", before)
		}
		if !instance.f24GhastTickHealing(ghast) {
			t.Fatal("第 600 tick 未治疗")
		}
		instance.entityMu.Lock()
		after := ghast.Health
		instance.entityMu.Unlock()
		if after != 11 {
			t.Fatalf("第 600 tick 后生命 = %v, want 11", after)
		}
	})

	t.Run("云层 20 tick", func(t *testing.T) {
		instance.entityMu.Lock()
		ghast.Health = 10
		ghast.Y = f24GhastCloudMinY - f24GhastHeight // 包围盒顶部正好进入云层
		ghast.HappyGhastHealTicks = 0
		ghast.HurtCooldown = 0
		instance.entityMu.Unlock()
		if !f24GhastInClouds(ghast) {
			t.Fatal("测试位置未判定为云层")
		}
		for i := 0; i < f24GhastFastHealingTicks-1; i++ {
			if instance.f24GhastTickHealing(ghast) {
				t.Fatalf("第 %d tick 提前治疗", i+1)
			}
		}
		if !instance.f24GhastTickHealing(ghast) {
			t.Fatal("云层中第 20 tick 未治疗")
		}
		instance.entityMu.Lock()
		health := ghast.Health
		instance.entityMu.Unlock()
		if health != 11 {
			t.Fatalf("云层治疗后生命 = %v, want 11", health)
		}
	})

	t.Run("降雨 20 tick", func(t *testing.T) {
		instance.entityMu.Lock()
		ghast.Health = 10
		ghast.Y = float64(groundY + 5)
		ghast.HappyGhastHealTicks = 0
		ghast.HurtCooldown = 0
		instance.entityMu.Unlock()
		instance.setWeatherParameters(0, 6000, true, false)
		defer instance.setWeatherParameters(0, 6000, false, false)
		if !instance.isRainingAt(world.DimensionOverworld, 6, groundY+5, 6) {
			t.Fatal("测试位置未判定为降雨")
		}
		for i := 0; i < f24GhastFastHealingTicks-1; i++ {
			if instance.f24GhastTickHealing(ghast) {
				t.Fatalf("第 %d tick 提前治疗", i+1)
			}
		}
		if !instance.f24GhastTickHealing(ghast) {
			t.Fatal("降雨中第 20 tick 未治疗")
		}
		instance.entityMu.Lock()
		health := ghast.Health
		instance.entityMu.Unlock()
		if health != 11 {
			t.Fatalf("降雨治疗后生命 = %v, want 11", health)
		}
	})

	t.Run("受伤与满血不治疗", func(t *testing.T) {
		instance.entityMu.Lock()
		ghast.Health = 10
		ghast.Y = f24GhastCloudMinY - f24GhastHeight
		ghast.HappyGhastHealTicks = 0
		ghast.HurtCooldown = f24GhastFastHealingTicks
		instance.entityMu.Unlock()
		for i := 0; i < f24GhastFastHealingTicks; i++ {
			if instance.f24GhastTickHealing(ghast) {
				t.Fatal("受击无敌帧期间不应治疗")
			}
		}
		instance.entityMu.Lock()
		ghast.HurtCooldown = 0
		ghast.Health = mobKinds[mobHappyGhast].health
		ghast.HappyGhastHealTicks = 0
		instance.entityMu.Unlock()
		for i := 0; i < f24GhastFastHealingTicks; i++ {
			if instance.f24GhastTickHealing(ghast) {
				t.Fatal("满血时不应治疗")
			}
		}
	})
}
