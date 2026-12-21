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

// mobMetadataField 是从 Set Entity Data 包中解析出的单个元数据字段。
type mobMetadataField struct {
	index    uint8
	dataType int32
	floatVal float32
}

// mobMetadataFieldsOf 解析所有发往 entityID 的元数据包，返回其字段列表。
// 狼当前只会收到 byte/varint/float/boolean 字段；出现其它类型说明测试
// 解析逻辑需要同步扩展，直接失败而不是静默跳过。
func mobMetadataFieldsOf(t *testing.T, packets [][]byte, entityID int32) []mobMetadataField {
	t.Helper()
	var fields []mobMetadataField
	for _, packet := range packets {
		if len(packet) == 0 {
			continue
		}
		packetID, offset, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
			continue
		}
		id, n, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatalf("解析元数据实体 ID 失败: %v", err)
		}
		offset += n
		if id != entityID {
			continue
		}
		for {
			if offset >= len(packet) {
				t.Fatalf("元数据包缺少结束标记: %x", packet)
			}
			index := packet[offset]
			offset++
			if index == 0xFF {
				break
			}
			dataType, n, err := protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatalf("解析元数据类型失败: %v", err)
			}
			offset += n
			field := mobMetadataField{index: index, dataType: dataType}
			switch dataType {
			case 0, 8: // byte / boolean：1 字节负载
				if offset+1 > len(packet) {
					t.Fatalf("索引 %d 的元数据缺少 1 字节负载", index)
				}
				offset++
			case 1, 21, 22, 23, 24, 25, 26, 27, 30: // varint / 注册表 Holder
				_, n, err := protocol.DecodeVarInt(packet[offset:])
				if err != nil {
					t.Fatalf("解析索引 %d 的 varint 负载失败: %v", index, err)
				}
				offset += n
			case 3: // float
				if offset+4 > len(packet) {
					t.Fatalf("索引 %d 的元数据缺少 float 负载", index)
				}
				field.floatVal = math.Float32frombits(binary.BigEndian.Uint32(packet[offset : offset+4]))
				offset += 4
			default:
				t.Fatalf("索引 %d 的元数据类型 = %d，测试解析器未覆盖", index, dataType)
			}
			fields = append(fields, field)
		}
	}
	return fields
}

// requireWolfMetadataIndexesInRange 断言发往狼的所有元数据索引都落在
// 1.21.11 Wolf 的有效范围 0..wolfMaxMetadataIndex 内。越界索引会让原版
// 客户端 SynchedEntityData 定长数组越界并断线。
func requireWolfMetadataIndexesInRange(t *testing.T, fields []mobMetadataField) {
	t.Helper()
	for _, field := range fields {
		if field.index > wolfMaxMetadataIndex {
			t.Fatalf("狼元数据索引 = %d, 超过 1.21.11 Wolf 的最大索引 %d",
				field.index, wolfMaxMetadataIndex)
		}
	}
}

// TestWolfTailAngleStates 验证 wolfTailAngle 在 1.21.11 Wolf.getTailAngle
// 的各个分支上取到与原版一致的角度。
func TestWolfTailAngleStates(t *testing.T) {
	if angle := wolfTailAngle(nil); angle != 0 {
		t.Fatalf("nil 生物尾巴角度 = %v, want 0", angle)
	}
	if angle := wolfTailAngle(&mob{Kind: mobCat}); angle != 0 {
		t.Fatalf("非狼生物尾巴角度 = %v, want 0", angle)
	}

	// 未驯服：固定 0.2π；愤怒优先于驯服状态。
	untamed := &mob{Kind: mobWolf, Health: wolfUntamedMaxHealth}
	if angle := wolfTailAngle(untamed); math.Abs(float64(angle)-wolfTailAngleDefault) > 1e-5 {
		t.Fatalf("未驯服尾巴角度 = %v, want %v", angle, wolfTailAngleDefault)
	}
	untamed.Angry = true
	if angle := wolfTailAngle(untamed); math.Abs(float64(angle)-wolfTailAngleAngry) > 1e-5 {
		t.Fatalf("愤怒尾巴角度 = %v, want %v", angle, wolfTailAngleAngry)
	}

	// 已驯服：0.55π 起步，按缺失生命比例每 100% 减少 0.4π；愤怒仍优先。
	wolf := &mob{Kind: mobWolf, Tamed: true, Health: wolfTamedMaxHealth}
	want := float32(0.55 * math.Pi)
	if angle := wolfTailAngle(wolf); math.Abs(float64(angle-want)) > 1e-5 {
		t.Fatalf("满血驯服狼尾巴角度 = %v, want %v", angle, want)
	}
	wolf.Health = wolfTamedMaxHealth / 2
	want = float32((0.55 - 0.5*0.4) * math.Pi)
	if angle := wolfTailAngle(wolf); math.Abs(float64(angle-want)) > 1e-5 {
		t.Fatalf("半血驯服狼尾巴角度 = %v, want %v", angle, want)
	}
	wolf.Health = 0
	want = float32((0.55 - 0.4) * math.Pi)
	if angle := wolfTailAngle(wolf); math.Abs(float64(angle-want)) > 1e-5 {
		t.Fatalf("濒死驯服狼尾巴角度 = %v, want %v", angle, want)
	}
	// 生命值为负或超过上限时，缺失比例被夹在 [0,1]，不会算出越界角度。
	wolf.Health = wolfTamedMaxHealth + 5
	want = float32(0.55 * math.Pi)
	if angle := wolfTailAngle(wolf); math.Abs(float64(angle-want)) > 1e-5 {
		t.Fatalf("超过上限生命值的尾巴角度 = %v, want %v", angle, want)
	}
	wolf.Angry = true
	if angle := wolfTailAngle(wolf); math.Abs(float64(angle)-wolfTailAngleAngry) > 1e-5 {
		t.Fatalf("驯服且愤怒的尾巴角度 = %v, want %v", angle, wolfTailAngleAngry)
	}
}

// TestWolfHealthMetadata 验证只对狼生成 LivingEntity health（索引 9、float）
// 元数据包，负载为当前生命值。
func TestWolfHealthMetadata(t *testing.T) {
	wolf := &mob{Kind: mobWolf, ID: 77, Health: 33.5}
	packet := wolfHealthMetadata(wolf)
	if packet == nil {
		t.Fatal("狼应生成 health 元数据包")
	}
	fields := mobMetadataFieldsOf(t, [][]byte{packet}, wolf.ID)
	if len(fields) != 1 {
		t.Fatalf("health 元数据字段数 = %d, want 1", len(fields))
	}
	field := fields[0]
	if field.index != protocol.EntityMetadataLivingHealthIndex {
		t.Fatalf("health 元数据索引 = %d, want %d", field.index, protocol.EntityMetadataLivingHealthIndex)
	}
	if field.index != 9 {
		t.Fatalf("LivingEntity health 索引 = %d, want 9", field.index)
	}
	if field.dataType != 3 {
		t.Fatalf("health 元数据类型 = %d, want 3 (float)", field.dataType)
	}
	if field.floatVal != 33.5 {
		t.Fatalf("health 元数据值 = %v, want 33.5", field.floatVal)
	}
	if packet := wolfHealthMetadata(nil); packet != nil {
		t.Fatal("nil 生物不应生成 health 元数据包")
	}
	if packet := wolfHealthMetadata(&mob{Kind: mobCat, ID: 78, Health: 5}); packet != nil {
		t.Fatal("非狼生物不应生成 health 元数据包")
	}
}

// TestWolfHealthMetadataUpdatesOnHurtAndHeal 验证受伤/治疗都会把新的生命值
// 同步给客户端（原版客户端据此计算尾巴角度），且不会下发任何越界索引。
func TestWolfHealthMetadataUpdatesOnHurtAndHeal(t *testing.T) {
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
	wolf.WolfHealthSynced = wolf.Health
	instance.entityMu.Unlock()

	// 生成/跟踪元数据（mobMetadataPackets）同样不能携带越界索引。
	requireWolfMetadataIndexesInRange(t, mobMetadataFieldsOf(t, mobMetadataPackets(wolf), wolf.ID))

	// 受伤到半血：立即同步索引 9 的 health。
	instance.entityMu.Lock()
	var env mobEnvironment
	hit := instance.damageMob(wolf, 20, instance.mobAttackDamageTypeID, &env)
	halfHealth := wolf.Health
	fields := mobMetadataFieldsOf(t, env.packets, wolf.ID)
	instance.entityMu.Unlock()
	if !hit || halfHealth != 20 {
		t.Fatalf("狼受伤结果 hit=%v health=%v, want true/20", hit, halfHealth)
	}
	requireWolfMetadataIndexesInRange(t, fields)
	healthSeen := false
	for _, field := range fields {
		if field.index == protocol.EntityMetadataLivingHealthIndex {
			healthSeen = true
			if field.dataType != 3 {
				t.Fatalf("受伤 health 元数据类型 = %d, want 3 (float)", field.dataType)
			}
			if field.floatVal != halfHealth {
				t.Fatalf("受伤 health 元数据值 = %v, want %v", field.floatVal, halfHealth)
			}
		}
	}
	if !healthSeen {
		t.Fatal("受伤后没有同步 LivingEntity health")
	}
	halfAngle := float32((0.55 - 0.5*0.4) * math.Pi)
	if angle := wolfTailAngle(wolf); math.Abs(float64(angle-halfAngle)) > 1e-5 {
		t.Fatalf("半血尾巴角度 = %v, want %v", angle, halfAngle)
	}
	// 生命值未变化时不再重复发包。
	instance.entityMu.Lock()
	duplicate := wolfHealthUpdateLocked(wolf)
	instance.entityMu.Unlock()
	if duplicate != nil {
		t.Fatal("生命值未变化时不应重复同步 health")
	}

	// 治疗：瞬间治疗恢复 4 点生命并同步新的 health。
	instance.entityMu.Lock()
	wolf.Health = wolfMaxHealth(wolf) - 4
	env = mobEnvironment{}
	instance.applyPotionToMobLocked(wolf, registry.PotionHealing+1, &env)
	healedHealth := wolf.Health
	fields = mobMetadataFieldsOf(t, env.packets, wolf.ID)
	instance.entityMu.Unlock()
	if healedHealth != wolfMaxHealth(wolf) {
		t.Fatalf("治疗后的生命值 = %v, want %v", healedHealth, wolfMaxHealth(wolf))
	}
	requireWolfMetadataIndexesInRange(t, fields)
	healthSeen = false
	for _, field := range fields {
		if field.index == protocol.EntityMetadataLivingHealthIndex {
			healthSeen = true
			if field.floatVal != healedHealth {
				t.Fatalf("治疗后 health 元数据值 = %v, want %v", field.floatVal, healedHealth)
			}
		}
	}
	if !healthSeen {
		t.Fatal("治疗后没有同步 LivingEntity health")
	}
	fullAngle := float32(0.55 * math.Pi)
	if angle := wolfTailAngle(wolf); math.Abs(float64(angle-fullAngle)) > 1e-5 {
		t.Fatalf("满血治疗后的尾巴角度 = %v, want %v", angle, fullAngle)
	}
}
