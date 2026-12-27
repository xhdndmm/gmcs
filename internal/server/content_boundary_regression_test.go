//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestPlayerAbsorptionMetadataSync 验证吸收生命值变化时立即向玩家自身与
// 附近观察者同步 Player Absorption Metadata，并在值未变时不重复发包。
func TestPlayerAbsorptionMetadataSync(t *testing.T) {
	instance := newHopperTestServer(t)
	var buf bytes.Buffer
	player := newOfflineTestSession(t, instance, "AbsorbSync", 0x91, &buf)
	player.playerBaseMetadataPackets()
	buf.Reset()
	if packet := player.applyEffect(registry.MobEffectAbsorption, 200, 0, false); packet == nil {
		t.Fatal("吸收效果包为空")
	}
	if buf.Len() == 0 {
		t.Fatal("获得吸收效果后没有同步 Absorption metadata")
	}
	if got := player.absorptionStatus(); got != 4 {
		t.Fatalf("吸收值 = %v, want 4", got)
	}
	before := buf.Len()
	instance.syncPlayerAbsorption(player)
	if buf.Len() != before {
		t.Fatal("吸收值未变化时不应重复发送 metadata")
	}
	// 吸收值被伤害消耗后必须同步；同步后值归零也要再次下发。
	player.stateMu.Lock()
	player.absorption = 2
	player.stateMu.Unlock()
	instance.syncPlayerAbsorption(player)
	if buf.Len() == before {
		t.Fatal("吸收值变化后没有发送 metadata")
	}
	before = buf.Len()
	player.removeEffect(registry.MobEffectAbsorption)
	if buf.Len() == before {
		t.Fatal("移除吸收效果后没有同步归零 metadata")
	}
}

// TestConsumeVibrationTriggersSculkSensor 验证玩家进食/饮用会发出 eat/drink
// 振动并激活监听范围内的幽匿传感器。
func TestConsumeVibrationTriggersSculkSensor(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	w := instance.testWorld()
	sensorState, ok := registry.BlockStateIDs[sculkSensorBlockName]
	if !ok || !w.SetBlock(8, groundY+1, 8, sensorState) {
		t.Fatal("无法放置 sculk_sensor")
	}
	var buf bytes.Buffer
	player := newOfflineTestSession(t, instance, "EatVibration", 0x92, &buf)
	player.setPlayerPosition(9.5, float64(groundY+1), 8.5, 0, 0)
	player.emitConsumeVibration("minecraft:bread")
	if got := instance.sculkSensorSignal(world.DimensionOverworld, [3]int{8, groundY + 1, 8}); got <= 0 {
		t.Fatalf("进食振动后传感器输出 = %d, want > 0", got)
	}
	// 喝水同样触发频率 8 的 drink 振动。
	player.emitConsumeVibration("minecraft:potion")
	if got := vibrationFrequency(vibrationDrink); got != vibrationFrequencyDrink {
		t.Fatalf("drink 频率 = %d", got)
	}
}

// TestLightBlockLevelEmitsLightAndUpdate 验证 minecraft:light[level=7]
// 命令状态可解析、能产生 7 级方块光并生成 Light Update 包。
func TestLightBlockLevelEmitsLightAndUpdate(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 6, 6, 6)
	w := instance.testWorld()
	state, err := parseBlockStateSpec("minecraft:light[level=7]")
	if err != nil {
		t.Fatalf("解析 light[level=7] 失败: %v", err)
	}
	if !w.SetBlock(6, groundY+1, 6, state) {
		t.Fatal("放置 light 方块失败")
	}
	if got := w.LightAt(6, groundY+1, 6, false); got != 7 {
		t.Fatalf("light block 发光等级 = %d, want 7", got)
	}
	if packets := w.EncodeLightUpdatesAround(6, 6); len(packets) == 0 {
		t.Fatal("放置 light 方块后没有生成 Light Update 包")
	}
}

// TestDragonKilledByPlayerDropsDragonHead 验证玩家击杀末影龙时生成
// minecraft:dragon_head 战利品堆栈。
func TestDragonKilledByPlayerDropsDragonHead(t *testing.T) {
	instance := newHopperTestServer(t)
	end := instance.worldFor(world.DimensionEnd)
	if end == nil {
		t.Fatal("末地世界不可用")
	}
	t.Cleanup(func() { _ = end.Close() })
	instance.itemsEnabled = true
	instance.items = make(map[int32]*itemEntity)
	dragon := &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd,
		X: 1, Y: 70, Z: 1, Health: dragonMaxHealth,
		Phase: dragonPhaseHoldingPattern,
	}
	dragon.ensureDragonNodes(nil)
	instance.dragon = dragon
	player, _ := f20DragonJoinedPlayer(instance, world.DimensionEnd, 0, 70, 0)
	instance.damageDragon(player, dragon, dragonMaxHealth)
	found := false
	for _, entity := range instance.items {
		if name, ok := registry.ItemName(entity.Stack.ItemID); ok && name == "minecraft:dragon_head" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("击杀末影龙未掉落 dragon_head，items=%d", len(instance.items))
	}
}

// TestVanillaPlayerDataDatAttributesAndAbsorption 验证 playerdata 镜像保留
// 属性基础值、修饰符与吸收生命值。
func TestVanillaPlayerDataDatAttributesAndAbsorption(t *testing.T) {
	worldDir := t.TempDir()
	absorption := float32(6)
	record := playerRecord{
		UUID:       "00000000000000000000000000000001",
		Name:       "AttrMirror",
		Dimension:  "overworld",
		Health:     20,
		Food:       20,
		Saturation: 5,
		Absorption: &absorption,
		Attributes: []storedAttribute{{
			ID:   "max_health",
			Base: 24,
			Modifiers: []storedAttributeModifier{{
				ID: "test:bonus_health", Name: "bonus", Amount: 2.5, Operation: "add",
			}},
		}},
	}
	uuid, _ := parseMobUUID(record.UUID)
	if err := writeVanillaPlayerDat(worldDir, record); err != nil {
		t.Fatal(err)
	}
	loaded, err := readVanillaPlayerDat(worldDir, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Absorption == nil || *loaded.Absorption != absorption {
		t.Fatalf("Absorption = %v, want %v", loaded.Absorption, absorption)
	}
	if len(loaded.Attributes) != 1 || loaded.Attributes[0].ID != "max_health" ||
		loaded.Attributes[0].Base != 24 || len(loaded.Attributes[0].Modifiers) != 1 {
		t.Fatalf("Attributes roundtrip = %+v", loaded.Attributes)
	}
	mod := loaded.Attributes[0].Modifiers[0]
	if mod.ID != "test:bonus_health" || mod.Amount != 2.5 || mod.Operation != "add" {
		t.Fatalf("modifier roundtrip = %+v", mod)
	}
}
