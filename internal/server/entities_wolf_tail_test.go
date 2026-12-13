//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// wolfTailAngleFromMetadataPacket 解析 gmcs 扩展的狼尾巴角度元数据包，
// 返回索引与 float 值。
func wolfTailAngleFromMetadataPacket(t *testing.T, packet []byte) (uint8, float32) {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatalf("解析元数据包 ID 失败: %v", err)
	}
	_, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析实体 ID 失败: %v", err)
	}
	offset += n
	if offset >= len(packet) {
		t.Fatal("元数据包缺少索引")
	}
	index := packet[offset]
	offset++
	dataType, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析元数据类型失败: %v", err)
	}
	offset += n
	if dataType != 3 {
		t.Fatalf("狼尾巴角度元数据类型 = %d, want 3 (float)", dataType)
	}
	if offset+4 > len(packet) {
		t.Fatal("狼尾巴角度元数据缺少 float 负载")
	}
	value := math.Float32frombits(binary.BigEndian.Uint32(packet[offset : offset+4]))
	return index, value
}

// TestWolfTailAngleFollowsHealth 验证驯服狼的尾巴角度按生命值比例变化，
// 受伤/治疗各同步一次；未驯服与愤怒状态使用原版固定角度。
func TestWolfTailAngleFollowsHealth(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	wolf := instance.addMob(world.DimensionOverworld, mobWolf, 8.5, float64(groundY+1), 8.5)
	if wolf == nil {
		t.Fatal("生成狼失败")
	}
	instance.entityMu.Lock()
	wolf.Tamed = true
	wolf.Health = wolfMaxHealth(wolf)
	wolf.WolfTailAngleSynced = 0
	packet := wolfTailAngleUpdateLocked(wolf)
	instance.entityMu.Unlock()
	if packet == nil {
		t.Fatal("满血驯服狼应生成尾巴角度元数据")
	}
	index, angle := wolfTailAngleFromMetadataPacket(t, packet)
	if index != wolfTailAngleMetadataIndex {
		t.Fatalf("尾巴角度元数据索引 = %d, want %d", index, wolfTailAngleMetadataIndex)
	}
	want := float32(0.55 * math.Pi)
	if math.Abs(float64(angle-want)) > 1e-5 {
		t.Fatalf("满血尾巴角度 = %v, want %v", angle, want)
	}

	// 受伤到半血：更新一次，之后相同生命值不再发包。
	instance.entityMu.Lock()
	var env mobEnvironment
	hit := instance.damageMob(wolf, 20, instance.mobAttackDamageTypeID, &env)
	halfHealth := wolf.Health
	tailPacket := findWolfTailAnglePacket(t, env.packets)
	instance.entityMu.Unlock()
	if !hit || halfHealth != 20 {
		t.Fatalf("狼受伤结果 hit=%v health=%v, want true/20", hit, halfHealth)
	}
	if tailPacket == nil {
		t.Fatal("受伤后没有同步尾巴角度")
	}
	_, angle = wolfTailAngleFromMetadataPacket(t, tailPacket)
	want = float32((0.55 - 0.5*0.4) * math.Pi)
	if math.Abs(float64(angle-want)) > 1e-5 {
		t.Fatalf("半血尾巴角度 = %v, want %v", angle, want)
	}
	instance.entityMu.Lock()
	duplicate := wolfTailAngleUpdateLocked(wolf)
	instance.entityMu.Unlock()
	if duplicate != nil {
		t.Fatal("生命值未变化时不应重复同步尾巴角度")
	}

	// 治疗：瞬间治疗恢复 4 点生命并同步回满血角度。
	instance.entityMu.Lock()
	wolf.Health = wolfMaxHealth(wolf) - 4
	env = mobEnvironment{}
	instance.applyPotionToMobLocked(wolf, registry.PotionHealing+1, &env)
	healedHealth := wolf.Health
	tailPacket = findWolfTailAnglePacket(t, env.packets)
	instance.entityMu.Unlock()
	if healedHealth != wolfMaxHealth(wolf) {
		t.Fatalf("治疗后的生命值 = %v, want %v", healedHealth, wolfMaxHealth(wolf))
	}
	if tailPacket == nil {
		t.Fatal("治疗后没有同步尾巴角度")
	}
	_, angle = wolfTailAngleFromMetadataPacket(t, tailPacket)
	want = float32(0.55 * math.Pi)
	if math.Abs(float64(angle-want)) > 1e-5 {
		t.Fatalf("满血治疗后的尾巴角度 = %v, want %v", angle, want)
	}

	// 未驯服与愤怒的固定角度。
	instance.entityMu.Lock()
	wolf.Tamed = false
	wolf.Angry = false
	angle = wolfTailAngle(wolf)
	wolf.Angry = true
	angryAngle := wolfTailAngle(wolf)
	instance.entityMu.Unlock()
	if math.Abs(float64(angle)-wolfTailAngleDefault) > 1e-5 {
		t.Fatalf("未驯服尾巴角度 = %v, want %v", angle, wolfTailAngleDefault)
	}
	if math.Abs(float64(angryAngle)-wolfTailAngleAngry) > 1e-5 {
		t.Fatalf("愤怒尾巴角度 = %v, want %v", angryAngle, wolfTailAngleAngry)
	}
}

// findWolfTailAnglePacket 在元数据包列表中查找狼尾巴角度字段。
func findWolfTailAnglePacket(t *testing.T, packets [][]byte) []byte {
	t.Helper()
	for _, packet := range packets {
		if len(packet) == 0 {
			continue
		}
		packetID, offset, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
			continue
		}
		if _, n, err := protocol.DecodeVarInt(packet[offset:]); err != nil {
			continue
		} else {
			offset += n
		}
		if offset >= len(packet) || packet[offset] != wolfTailAngleMetadataIndex {
			continue
		}
		wolfTailAngleFromMetadataPacket(t, packet)
		return packet
	}
	return nil
}
