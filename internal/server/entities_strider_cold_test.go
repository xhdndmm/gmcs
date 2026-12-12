//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestStriderColdStateAndSpeed 验证炽足兽在主世界离开岩浆后进入寒冷状态、
// 同步 DATA_SUFFOCATING（索引 18）并把服务端行走速度降到 0.66 倍；在岩浆中
// 与下界恢复正常。
func TestStriderColdStateAndSpeed(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	gameWorld := instance.testWorld()
	strider := instance.addMob(world.DimensionOverworld, mobStrider, 8.5, float64(groundY+1), 8.5)
	if strider == nil {
		t.Fatal("生成炽足兽失败")
	}

	instance.entityMu.Lock()
	env, changed := instance.tickStriderCold(gameWorld, strider)
	cold := strider.StriderCold
	coldSpeed := striderWalkSpeed(strider)
	instance.entityMu.Unlock()
	if !changed || !cold {
		t.Fatalf("主世界陆地上的炽足兽寒冷状态 = %v (changed=%v), want true", cold, changed)
	}
	wantPacket := protocol.EncodeEntityMetadataBool(strider.ID, protocol.EntityMetadataStriderSuffocatingIndex, true)
	if len(env.packets) != 1 || !bytes.Equal(env.packets[0], wantPacket) {
		t.Fatalf("寒冷状态元数据包 = %x, want %x", env.packets, wantPacket)
	}
	wantSpeed := mobKinds[mobStrider].walkSpeed * striderColdSpeedMultiplier
	if coldSpeed != wantSpeed {
		t.Fatalf("寒冷时行走速度 = %v, want %v", coldSpeed, wantSpeed)
	}

	// 状态未变化时不重复发包。
	instance.entityMu.Lock()
	env, changed = instance.tickStriderCold(gameWorld, strider)
	instance.entityMu.Unlock()
	if changed || len(env.packets) != 0 {
		t.Fatal("寒冷状态未变化时不应重复广播元数据")
	}

	// 脚部处于岩浆方块内：恢复正常速度并广播 false。
	placeBlockAt(t, instance, 8, groundY+1, 8, "minecraft:lava")
	instance.entityMu.Lock()
	env, changed = instance.tickStriderCold(gameWorld, strider)
	cold = strider.StriderCold
	speed := striderWalkSpeed(strider)
	instance.entityMu.Unlock()
	if !changed || cold {
		t.Fatalf("岩浆中的炽足兽寒冷状态 = %v (changed=%v), want false", cold, changed)
	}
	wantPacket = protocol.EncodeEntityMetadataBool(strider.ID, protocol.EntityMetadataStriderSuffocatingIndex, false)
	if len(env.packets) != 1 || !bytes.Equal(env.packets[0], wantPacket) {
		t.Fatalf("岩浆中元数据包 = %x, want %x", env.packets, wantPacket)
	}
	if speed != mobKinds[mobStrider].walkSpeed {
		t.Fatalf("岩浆中行走速度 = %v, want %v", speed, mobKinds[mobStrider].walkSpeed)
	}

	// 下界即使不在岩浆中也不进入本实现的寒冷状态。
	netherWorld := instance.worldFor(world.DimensionNether)
	if netherWorld == nil {
		t.Skip("下界维度未初始化")
	}
	netherStrider := instance.addMob(world.DimensionNether, mobStrider, 8.5, 64, 8.5)
	if netherStrider == nil {
		t.Fatal("生成下界炽足兽失败")
	}
	netherStrider.StriderCold = true // 预置错误状态，验证 tick 会纠正为 false
	instance.entityMu.Lock()
	env, changed = instance.tickStriderCold(netherWorld, netherStrider)
	cold = netherStrider.StriderCold
	instance.entityMu.Unlock()
	if !changed || cold {
		t.Fatalf("下界炽足兽寒冷状态 = %v (changed=%v), want false", cold, changed)
	}
	wantPacket = protocol.EncodeEntityMetadataBool(netherStrider.ID, protocol.EntityMetadataStriderSuffocatingIndex, false)
	if len(env.packets) != 1 || !bytes.Equal(env.packets[0], wantPacket) {
		t.Fatalf("下界元数据包 = %x, want %x", env.packets, wantPacket)
	}
}
