//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 疣猪兽 → 僵尸疣猪兽转化：疣猪兽在主世界停留 300 tick 后转化为僵尸疣猪兽，
// 转化时广播转化音效（原版 entity.hoglin.converted_to_zombified），保留位置
// 与维度；已经转化出的僵尸疣猪兽不会再次转化。

// hoglinConversionZoglin 返回实体表中唯一存活的僵尸疣猪兽（没有时返回 nil）。
func hoglinConversionZoglin(instance *Server) *mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, m := range instance.mobs {
		if m.Kind == mobZoglin && !m.Dead {
			return m
		}
	}
	return nil
}

// TestHoglinConversionBroadcastsSoundAtOriginalPosition 验证转化发生在原位置与
// 原维度、广播一次转化音效，且转化后的僵尸疣猪兽不会重复转化。
func TestHoglinConversionBroadcastsSoundAtOriginalPosition(t *testing.T) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", hoglinConversionSound)
	if !ok {
		t.Skip("注册表缺少疣猪兽转化音效")
	}
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	hoglin := instance.addMob(world.DimensionOverworld, mobHoglin, 8.5, float64(groundY+1), 8.5)
	if hoglin == nil {
		t.Skip("注册表缺少疣猪兽实体类型")
	}
	instance.entityMu.Lock()
	hoglin.NoAI = true // 固定位置：转化位置断言不应受游走影响
	hoglinX, hoglinY, hoglinZ := hoglin.X, hoglin.Y, hoglin.Z
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 8.5)
	// 创造模式：转化后的僵尸疣猪兽不会把测试玩家当作攻击目标，用例只关注
	// 转化本身（音效广播不受可攻击性影响）。
	player.setGameMode(uint8(config.GameModeCreative))
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}

	// 未满阈值前仍是疣猪兽，也没有音效。
	for i := 0; i < hoglinZoglinConversionTicks-1; i++ {
		instance.tickMobs([]*session{player})
	}
	if got := striderHoglinFoxCountKind(instance, mobHoglin); got != 1 {
		t.Fatalf("未满阈值时疣猪兽数量 = %d, want 1", got)
	}
	if got := striderHoglinFoxCountKind(instance, mobZoglin); got != 0 {
		t.Fatalf("未满阈值时僵尸疣猪兽数量 = %d, want 0", got)
	}

	sound := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryHostile, hoglinX, hoglinY, hoglinZ, 1, 1, 0)
	if got := bytes.Count(buffer.Bytes(), sound); got != 0 {
		t.Fatalf("转化前广播了 %d 次转化音效，want 0", got)
	}

	// 达到阈值：疣猪兽被移除、僵尸疣猪兽在原位置生成，音效只广播一次。
	instance.tickMobs([]*session{player})
	if got := striderHoglinFoxCountKind(instance, mobHoglin); got != 0 {
		t.Fatalf("转化后疣猪兽数量 = %d, want 0", got)
	}
	zoglin := hoglinConversionZoglin(instance)
	if zoglin == nil {
		t.Fatal("转化后没有生成僵尸疣猪兽")
	}
	if zoglin.X != hoglinX || zoglin.Y != hoglinY || zoglin.Z != hoglinZ {
		t.Fatalf("僵尸疣猪兽位置 = (%v, %v, %v), want (%v, %v, %v)",
			zoglin.X, zoglin.Y, zoglin.Z, hoglinX, hoglinY, hoglinZ)
	}
	if zoglin.Dim != world.DimensionOverworld {
		t.Fatalf("僵尸疣猪兽维度 = %d, want 主世界", zoglin.Dim)
	}
	if got := bytes.Count(buffer.Bytes(), sound); got != 1 {
		t.Fatalf("转化音效广播次数 = %d, want 1", got)
	}

	// 已转化实体不再重复转化：继续 tick 不会产生第二只僵尸疣猪兽或额外音效。
	buffer.Reset()
	for i := 0; i < hoglinZoglinConversionTicks; i++ {
		instance.tickMobs([]*session{player})
	}
	if got := striderHoglinFoxCountKind(instance, mobZoglin); got != 1 {
		t.Fatalf("继续 tick 后僵尸疣猪兽数量 = %d, want 1（不应重复转化）", got)
	}
	if got := striderHoglinFoxCountKind(instance, mobHoglin); got != 0 {
		t.Fatalf("继续 tick 后出现 %d 只疣猪兽，want 0", got)
	}
	if got := bytes.Count(buffer.Bytes(), sound); got != 0 {
		t.Fatalf("继续 tick 后重复广播了 %d 次转化音效，want 0", got)
	}
}
