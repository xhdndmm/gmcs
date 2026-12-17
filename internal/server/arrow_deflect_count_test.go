//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestArrowDeflectedByShield 验证盾牌格挡箭矢后按原版 ProjectileDeflection
// REVERSE 偏转并继续飞行：箭实体保留、速度反射并衰减、不造成伤害/附加效果、
// 不递增插箭数，且离开碰撞盒前不会对同一格挡者重复结算。
func TestArrowDeflectedByShield(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 10, 10, 6)
	target, _ := f22CombatNewShieldTarget(t, instance, "ShieldDeflect", 101)
	target.setPlayerPosition(10.5, float64(floor+1), 10.5, 0, 0)
	// 重新放盾牌（f22CombatNewShieldTarget 已在槽 0 放置盾牌，这里不改动）。
	arrow := instance.spawnArrow(world.DimensionOverworld,
		10.5, float64(floor+1)+playerEyeHeight, 12.5,
		0, 0, -1, 6, 0, 0, true, 0)
	if arrow == nil {
		t.Skip("箭矢注册表数据缺失")
	}
	instance.entityMu.Lock()
	spawnYaw := arrow.Yaw
	instance.entityMu.Unlock()

	for i := 0; i < 10; i++ {
		instance.tickArrows([]*session{target})
		instance.entityMu.Lock()
		deflected := arrow.DeflectedPlayerID != 0 || arrow.Stuck
		instance.entityMu.Unlock()
		if deflected {
			break
		}
	}
	instance.entityMu.Lock()
	count := len(instance.arrows)
	deflectedID := arrow.DeflectedPlayerID
	velX, velY, velZ := arrow.VelX, arrow.VelY, arrow.VelZ
	yaw := arrow.Yaw
	instance.entityMu.Unlock()
	if count != 1 || deflectedID != target.entityID {
		t.Fatalf("盾牌未偏转保留箭矢：arrows=%d deflectedID=%d want=%d", count, deflectedID, target.entityID)
	}
	if velZ <= 0 || velY <= 0 || math.Abs(velX) > 1e-6 {
		t.Fatalf("偏转后速度方向异常：vel=(%v,%v,%v)", velX, velY, velZ)
	}
	if velZ > 0.2 { // 原速度约 -1，反射衰减后约 +0.1
		t.Fatalf("偏转后速度衰减异常：velZ=%v", velZ)
	}
	yawDelta := float64(yaw - spawnYaw)
	if yawDelta < 165 || yawDelta > 195 {
		t.Fatalf("偏转 yaw 增量 = %v，want 170..190（允许浮点误差）", yawDelta)
	}
	if health, _, _ := target.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("格挡后生命 = %v，want %v", health, maxPlayerHealth)
	}
	if got := target.inventory.Get(0).Damage; got != 7 {
		t.Fatalf("盾牌耐久损耗 = %d，want 7", got)
	}
	if got := target.arrowCount.Load(); got != 0 {
		t.Fatalf("格挡偏转不应递增箭计数：%d", got)
	}
	if got := target.fireTicks.Load(); got != 0 {
		t.Fatalf("格挡偏转不应点燃火矢：%d", got)
	}
	// 继续推进数 tick：箭离开玩家碰撞盒前不能再次触发格挡/伤害。
	for i := 0; i < 6; i++ {
		instance.tickArrows([]*session{target})
	}
	if health, _, _ := target.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("偏转后重复命中造成伤害：health=%v", health)
	}
	if got := target.inventory.Get(0).Damage; got != 7 {
		t.Fatalf("偏转后重复扣盾牌耐久：%d，want 7", got)
	}
	if got := target.arrowCount.Load(); got != 0 {
		t.Fatalf("偏转后重复递增箭计数：%d", got)
	}
}

// TestArrowHitMobIncrementsArrowCount 验证非穿透箭命中生物后递增
// DATA_ARROW_COUNT_ID（索引 12）、同步元数据包，且迟到跟踪包携带当前值。
func TestArrowHitMobIncrementsArrowCount(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 30, 30, 6)
	mob := instance.addMob(world.DimensionOverworld, mobZombie,
		30.5, float64(floor+1), 30.5)
	if mob == nil {
		t.Fatal("无法生成测试生物")
	}
	arrow := instance.spawnArrow(world.DimensionOverworld,
		30.5, float64(floor+1)+1.0, 32.5,
		0, 0, -2, 4, 0, 0, false, 0)
	if arrow == nil {
		t.Skip("箭矢注册表数据缺失")
	}
	for i := 0; i < 8; i++ {
		instance.tickArrows(nil)
		instance.entityMu.Lock()
		got := mob.ArrowCount
		instance.entityMu.Unlock()
		if got > 0 {
			break
		}
	}
	instance.entityMu.Lock()
	health, count := mob.Health, mob.ArrowCount
	arrows := len(instance.arrows)
	packets := mobMetadataPackets(mob)
	instance.entityMu.Unlock()
	if health >= mobKinds[mobZombie].health {
		t.Fatal("箭矢没有命中生物")
	}
	if count != 1 {
		t.Fatalf("生物插箭数 = %d，want 1", count)
	}
	if arrows != 0 {
		t.Fatalf("非穿透箭命中后应移除，当前 %d 支", arrows)
	}
	metaType, value, ok := metadataVarIntEntry(t, packets, mob.ID, protocol.EntityMetadataArrowCountIndex)
	if !ok || metaType != 1 || value != 1 {
		t.Fatalf("迟到跟踪元数据缺少插箭数：ok=%v type=%d value=%d", ok, metaType, value)
	}
}

// TestMobArrowCountDecaysOnTickInterval 验证生物插箭数按 20 tick 节拍递减
// 并同步 DATA_ARROW_COUNT_ID=0。
func TestMobArrowCountDecaysOnTickInterval(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 6)
	mob := instance.addMob(world.DimensionOverworld, mobCow,
		40.5, float64(floor+1), 40.5)
	if mob == nil {
		t.Fatal("无法生成测试生物")
	}
	instance.entityMu.Lock()
	mob.NoAI = true
	mob.ArrowCount = 1
	instance.entityMu.Unlock()

	var buf bytes.Buffer
	observer := newOfflineTestSession(t, instance, "ArrowCountObserver", 102, &buf)
	observer.setPlayerPosition(40.5, float64(floor+1), 42.5, 0, 0)

	instance.worldAge.Store(19)
	instance.tickMobs([]*session{observer})
	instance.entityMu.Lock()
	if got := mob.ArrowCount; got != 1 {
		instance.entityMu.Unlock()
		t.Fatalf("未到 20 tick 就递减：count=%d", got)
	}
	// 迟到跟踪/当前元数据仍携带 1。
	packets := mobMetadataPackets(mob)
	instance.entityMu.Unlock()
	if metaType, value, ok := metadataVarIntEntry(t, packets, mob.ID, protocol.EntityMetadataArrowCountIndex); !ok || metaType != 1 || value != 1 {
		t.Fatalf("衰减前元数据缺少插箭数 1：ok=%v type=%d value=%d", ok, metaType, value)
	}

	buf.Reset()
	instance.worldAge.Store(20)
	instance.tickMobs([]*session{observer})
	instance.entityMu.Lock()
	after := mob.ArrowCount
	afterPackets := mobMetadataPackets(mob)
	instance.entityMu.Unlock()
	if after != 0 {
		t.Fatalf("20 tick 后插箭数未递减：count=%d", after)
	}
	if _, _, ok := metadataVarIntEntry(t, afterPackets, mob.ID, protocol.EntityMetadataArrowCountIndex); ok {
		t.Fatal("插箭数归零后 mobMetadataPackets 不应再发送非零值")
	}
	received := f22CombatReadPackets(t, &buf)
	metaType, value, ok := metadataVarIntEntry(t, received, mob.ID, protocol.EntityMetadataArrowCountIndex)
	if !ok || metaType != 1 || value != 0 {
		t.Fatalf("递减后未广播插箭数 0：ok=%v type=%d value=%d", ok, metaType, value)
	}
}
