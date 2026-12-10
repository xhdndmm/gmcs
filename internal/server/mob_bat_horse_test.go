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
	"gmcs/internal/world"
)

// batTestServer 启动测试服务器并在出生点附近生成一只蝙蝠；返回的世界
// 可直接用于设置蝙蝠头顶的支撑方块。
func batTestServer(t *testing.T, name string) (*Server, *mob, *world.World, net.Conn) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	processBarrier(t, conn)

	x, _, z, _, _ := player.playerPosition()
	w := instance.testWorld()
	groundY := float64(w.SurfaceY(int(math.Floor(x)), int(math.Floor(z))) + 1)
	bat := instance.addMob(world.DimensionOverworld, mobBat, x+6, groundY+2, z)
	if bat == nil {
		conn.Close()
		t.Fatal("无法生成蝙蝠")
	}
	return instance, bat, w, conn
}

// batMetadataValue 报告 packets 中是否包含指定实体/索引/值的 Set Entity Data 包。
func batMetadataValue(t *testing.T, packets [][]byte, entityID int32, index, value int32) bool {
	t.Helper()
	for _, packet := range packets {
		if packetField(t, packet, 1) == protocol.PlayPacketIDEntityMetadata &&
			packetField(t, packet, 2) == entityID &&
			packetField(t, packet, 3) == index &&
			packetField(t, packet, 5) == value {
			return true
		}
	}
	return false
}

// batWorldEvent 报告 packets 中是否包含指定 World Event。
func batWorldEvent(t *testing.T, packets [][]byte, effectID int32) bool {
	t.Helper()
	for _, packet := range packets {
		packetID, offset, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDWorldEvent {
			continue
		}
		// World Event 的 effectID 是固定 4 字节 int32，不是 VarInt。
		got, _, err := protocol.DecodeInt32(packet, offset)
		if err != nil {
			t.Fatalf("解码 World Event effectID: %v", err)
		}
		if got == effectID {
			return true
		}
	}
	return false
}

// TestBatRestsUnderCeiling 验证蝙蝠在头顶为实心方块时按 1/100 概率进入
// 倒挂状态：DATA_IDLE bit0 置位，Y 吸附到 floor(Y)+1-0.9。
func TestBatRestsUnderCeiling(t *testing.T) {
	instance, bat, w, conn := batTestServer(t, "BatRest")
	defer conn.Close()

	bx, by, bz := int(math.Floor(bat.X)), int(math.Floor(bat.Y)), int(math.Floor(bat.Z))
	if !w.SetBlock(bx, by+1, bz, world.StoneBlock) {
		t.Fatal("无法设置蝙蝠头顶方块")
	}
	var triggering [][]byte
	for i := 0; i < 5000 && !bat.BatResting; i++ {
		var packets [][]byte
		instance.entityMu.Lock()
		instance.tickBat(bat, w, math.MaxFloat64, &packets)
		instance.entityMu.Unlock()
		if bat.BatResting {
			triggering = packets
		}
	}
	if !bat.BatResting {
		t.Fatal("蝙蝠在有天花板的 5000 tick 内没有进入倒挂状态")
	}
	wantY := float64(by) + 1 - batHeight
	if math.Abs(bat.Y-wantY) > 1e-9 {
		t.Fatalf("倒挂 Y = %v, want %v", bat.Y, wantY)
	}
	if !batMetadataValue(t, triggering, bat.ID, protocol.EntityMetadataBatFlagsIndex, protocol.EntityMetadataBatFlagResting) {
		t.Fatal("倒挂状态没有广播 Bat.DATA_IDLE 元数据")
	}
}

// TestBatWakesOnNearbyPlayerDamageAndCeilingLoss 验证蝙蝠的三种唤醒条件：
// 4 格内玩家、受伤（生命值下降）与头顶方块消失；唤醒广播 bit0=0 与
// LevelEvent 1025（entity.bat.takeoff）。
func TestBatWakesOnNearbyPlayerDamageAndCeilingLoss(t *testing.T) {
	instance, bat, w, conn := batTestServer(t, "BatWake")
	defer conn.Close()

	bx, by, bz := int(math.Floor(bat.X)), int(math.Floor(bat.Y)), int(math.Floor(bat.Z))
	if !w.SetBlock(bx, by+1, bz, world.StoneBlock) {
		t.Fatal("无法设置蝙蝠头顶方块")
	}
	bat.BatResting = true

	var packets [][]byte
	instance.entityMu.Lock()
	instance.tickBat(bat, w, batWakeRange*batWakeRange, &packets)
	instance.entityMu.Unlock()
	if bat.BatResting {
		t.Fatal("4 格内有玩家时蝙蝠仍在倒挂")
	}
	if !batMetadataValue(t, packets, bat.ID, protocol.EntityMetadataBatFlagsIndex, 0) {
		t.Fatal("玩家唤醒没有广播倒挂清除元数据")
	}
	if !batWorldEvent(t, packets, batWakeWorldEvent) {
		t.Fatal("玩家唤醒没有广播 LevelEvent 1025")
	}

	bat.BatResting = true
	bat.Health -= 1
	packets = nil
	instance.entityMu.Lock()
	instance.tickBat(bat, w, math.MaxFloat64, &packets)
	instance.entityMu.Unlock()
	if bat.BatResting {
		t.Fatal("受伤后蝙蝠仍在倒挂")
	}
	if !batMetadataValue(t, packets, bat.ID, protocol.EntityMetadataBatFlagsIndex, 0) {
		t.Fatal("受伤唤醒没有广播倒挂清除元数据")
	}
	if batWorldEvent(t, packets, batWakeWorldEvent) {
		t.Fatal("受伤唤醒不应播放 LevelEvent 1025（原版 Bat.hurt 只清除倒挂）")
	}

	bat.BatResting = true
	if !w.SetBlock(bx, by+1, bz, world.AirBlock) {
		t.Fatal("无法移除蝙蝠头顶方块")
	}
	packets = nil
	instance.entityMu.Lock()
	instance.tickBat(bat, w, math.MaxFloat64, &packets)
	instance.entityMu.Unlock()
	if bat.BatResting {
		t.Fatal("头顶方块消失后蝙蝠仍在倒挂")
	}
	if !batWorldEvent(t, packets, batWakeWorldEvent) {
		t.Fatal("天花板消失唤醒没有广播 LevelEvent 1025")
	}
}

// horseJumpTestServer 启动测试服务器并生成/骑乘一匹已上鞍马；跳跃力度
// 固定为 1.0，便于断言公式。
func horseJumpTestServer(t *testing.T, name string) (*Server, *session, *mob, net.Conn) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	processBarrier(t, conn)

	x, _, z, _, _ := player.playerPosition()
	groundY := float64(instance.testWorld().SurfaceY(int(math.Floor(x)), int(math.Floor(z))) + 1)
	horse := instance.addMob(world.DimensionOverworld, mobHorse, x, groundY, z)
	if horse == nil {
		conn.Close()
		t.Fatal("无法生成马")
	}
	horse.Baby = false
	horse.HorseJumpStrength = 1
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:saddle", 1))
	if !instance.tryPigInteraction(player, horse.ID) {
		conn.Close()
		t.Fatal("给马上鞍失败")
	}
	if !instance.tryPigInteraction(player, horse.ID) {
		conn.Close()
		t.Fatal("骑乘马失败")
	}
	return instance, player, horse, conn
}

// readHorseJumpBroadcasts 从连接读取直到看到马跳跃音效与 DATA_ID_FLAGS
// bit5 置位。马跳跃音效是注册表 ID 825（minecraft:entity.horse.jump）。
func readHorseJumpBroadcasts(t *testing.T, conn net.Conn, horseID int32) {
	t.Helper()
	const horseJumpSoundID = int32(825)
	wantSound, wantMeta := true, true
	deadline := time.Now().Add(playPacketTimeout)
	for wantSound || wantMeta {
		if time.Now().After(deadline) {
			t.Fatal("未收到马跳跃音效或抬身元数据")
		}
		id, payload := readCompressedPacket(t, conn)
		switch id {
		case protocol.PlayPacketIDSoundEffect:
			if int32(packetField(t, payload, 2)-1) == horseJumpSoundID &&
				packetField(t, payload, 3) == protocol.SoundCategoryNeutral {
				wantSound = false
			}
		case protocol.PlayPacketIDEntityMetadata:
			if packetField(t, payload, 2) == horseID &&
				packetField(t, payload, 3) == protocol.EntityMetadataAbstractHorseFlagsIndex &&
				packetField(t, payload, 5) == protocol.EntityMetadataAbstractHorseFlagStanding {
				wantMeta = false
			}
		}
	}
}

// TestHorseJumpStartRidingJump 验证 START_RIDING_JUMP 触发 AbstractHorse
// 跳跃：抬身元数据/跳跃音效、20 tick 抬身窗口与按 jump_strength × scale
// 计算的竖直初速度，并确认骑手随服务端跳跃位置同步。
func TestHorseJumpStartRidingJump(t *testing.T) {
	instance, player, horse, conn := horseJumpTestServer(t, "HorseJump")
	defer conn.Close()

	startY := horse.Y
	instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 45)

	instance.entityMu.Lock()
	jumping := horse.HorseJumping
	standing := horse.HorseStanding
	standingTicks := horse.HorseStandingTicks
	velY := horse.HorseJumpVelY
	instance.entityMu.Unlock()
	// scale(raw=45) = 0.4 + 0.4*45/90 = 0.6；jump_strength=1，无跳跃提升。
	if !jumping || !standing || standingTicks != horseStandingTicks {
		t.Fatalf("跳跃状态 = jumping:%v standing:%v ticks:%d, want true/true/%d",
			jumping, standing, standingTicks, horseStandingTicks)
	}
	if math.Abs(velY-0.6) > 1e-9 {
		t.Fatalf("跳跃竖直初速度 = %v, want 0.6", velY)
	}
	readHorseJumpBroadcasts(t, conn, horse.ID)

	instance.tick()
	instance.entityMu.Lock()
	movedY := horse.Y
	instance.entityMu.Unlock()
	if movedY <= startY {
		t.Fatalf("马跳跃后 Y = %v, want > %v", movedY, startY)
	}
	riderX, riderY, riderZ, _, _ := player.playerPosition()
	if math.Abs(riderY-(movedY+mountedMobSeatHeightFor(mobHorse))) > 1e-9 ||
		math.Abs(riderX-horse.X) > 1e-9 || math.Abs(riderZ-horse.Z) > 1e-9 {
		t.Fatalf("骑手未跟随马跳跃：rider=(%v,%v,%v) horse=(%v,%v,%v)",
			riderX, riderY, riderZ, horse.X, movedY, horse.Z)
	}

	runTicks(instance, horseStandingTicks)
	instance.entityMu.Lock()
	standing = horse.HorseStanding
	standingTicks = horse.HorseStandingTicks
	instance.entityMu.Unlock()
	if standing || standingTicks != 0 {
		t.Fatalf("抬身窗口结束后状态 = standing:%v ticks:%d, want false/0", standing, standingTicks)
	}
}

// TestHorseJumpNoCooldownRetrigger 验证原版 AbstractHorse 没有跳跃冷却
// （PlayerRideableJumping.getJumpCooldown 默认 0）：抬身窗口内再次接收
// START_RIDING_JUMP 会按新的蓄力值重置竖直速度与抬身计时。
func TestHorseJumpNoCooldownRetrigger(t *testing.T) {
	instance, player, horse, conn := horseJumpTestServer(t, "HorseRetrig")
	defer conn.Close()

	instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 30)
	instance.entityMu.Lock()
	firstVel := horse.HorseJumpVelY
	instance.entityMu.Unlock()
	instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 100)

	instance.entityMu.Lock()
	jumping := horse.HorseJumping
	standingTicks := horse.HorseStandingTicks
	velY := horse.HorseJumpVelY
	instance.entityMu.Unlock()
	if !jumping || standingTicks != horseStandingTicks {
		t.Fatalf("重触发状态 = jumping:%v ticks:%d, want true/%d", jumping, standingTicks, horseStandingTicks)
	}
	if math.Abs(firstVel-0.4-0.4*30.0/90.0) > 1e-9 {
		t.Fatalf("首次跳跃速度 = %v, want %v", firstVel, 0.4+0.4*30.0/90.0)
	}
	if math.Abs(velY-1) > 1e-9 {
		t.Fatalf("重新蓄满后的跳跃速度 = %v, want 1", velY)
	}
}

// TestHorseJumpRequiresSaddleAndRider 验证未上鞍的马不会响应
// START_RIDING_JUMP（原版 PlayerRideableJumping.canJump 要求已装备鞍）。
func TestHorseJumpRequiresSaddleAndRider(t *testing.T) {
	instance, player, horse, conn := horseJumpTestServer(t, "HorseNoSaddle")
	defer conn.Close()

	instance.entityMu.Lock()
	horse.Saddle = false
	instance.entityMu.Unlock()
	instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 100)

	instance.entityMu.Lock()
	jumping := horse.HorseJumping
	standing := horse.HorseStanding
	instance.entityMu.Unlock()
	if jumping || standing {
		t.Fatalf("未上鞍的马被触发跳跃：jumping=%v standing=%v", jumping, standing)
	}
}
