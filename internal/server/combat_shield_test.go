//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
)

// 盾牌 3D 格挡回归测试：伤害来源必须位于玩家视线的 90° 锥形内（水平与垂直
// 夹角都小于 90°，即原版 LivingEntity.isDamageSourceBlocked 的点积判定），
// 背后、头顶与脚下的攻击不能格挡。bypasses_shield、破盾（5 秒禁用）与耐久
// 逻辑沿用既有实现，见 combat_items_test.go。

// newShieldTestPlayer 返回处于格挡状态、主手拿盾牌的离线会话。
func newShieldTestPlayer(t *testing.T) (*Server, *session) {
	t.Helper()
	instance := newHopperTestServer(t)
	player := newOfflineTestSession(t, instance, "Shield3D", 11, nil)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	shieldID := mustItemID(t, "minecraft:shield")
	player.inventory.Set(0, item.Stack{ItemID: shieldID, Count: 1})
	player.blocking.Store(true)
	player.blockSlot.Store(0)
	player.blockItemID.Store(shieldID)
	return instance, player
}

// TestShieldBlock3DViewCone 验证 90° 锥形判定：前方与斜上前方可以格挡；
// 正后方、正上方（头顶）、正下方（脚下）与正侧方的方向点积不大于 0，
// 不能格挡；canBlockDamage 本身不消耗盾牌耐久。
func TestShieldBlock3DViewCone(t *testing.T) {
	instance, player := newShieldTestPlayer(t)
	px, py, pz, _, _ := player.playerPosition()
	cases := []struct {
		name  string
		dx    float64
		dy    float64
		dz    float64
		block bool
	}{
		{name: "front", dz: 3, block: true},
		{name: "front-above", dy: 3, dz: 3, block: true},
		{name: "back", dz: -3},
		{name: "overhead", dy: 3},
		{name: "underfoot", dy: -3},
		{name: "side", dx: 3},
	}
	for _, tc := range cases {
		source := [3]float64{px + tc.dx, py + tc.dy, pz + tc.dz}
		if got := player.canBlockDamage(5, instance.mobAttackDamageTypeID, &source); got != tc.block {
			t.Fatalf("%s: canBlockDamage = %v, want %v", tc.name, got, tc.block)
		}
	}
	if got := player.inventory.Get(0).Damage; got != 0 {
		t.Fatalf("canBlockDamage 不应损耗盾牌耐久：%d", got)
	}
}

// TestShieldOverheadDamageNotBlocked 验证头顶伤害穿透格挡（扣血、不损耗
// 盾牌），而正面伤害仍被完全格挡并按 1+floor(伤害) 损耗耐久。
func TestShieldOverheadDamageNotBlocked(t *testing.T) {
	instance, player := newShieldTestPlayer(t)
	px, py, pz, _, _ := player.playerPosition()

	overhead := [3]float64{px, py + 3, pz}
	if !instance.damagePlayer(player, 5, "Skeleton", 0, instance.mobAttackDamageTypeID, &overhead) {
		t.Fatal("头顶伤害未生效")
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-5 {
		t.Fatalf("头顶受伤后生命 = %v, want %v", health, maxPlayerHealth-5)
	}
	if got := player.inventory.Get(0).Damage; got != 0 {
		t.Fatalf("头顶伤害不应损耗盾牌耐久：%d", got)
	}

	front := [3]float64{px, py, pz + 3}
	if !instance.damagePlayer(player, 5, "Skeleton", 0, instance.mobAttackDamageTypeID, &front) {
		t.Fatal("正面格挡未生效")
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-5 {
		t.Fatalf("正面格挡后生命 = %v, want %v", health, maxPlayerHealth-5)
	}
	// 盾牌耐久：1 + floor(5) = 6。
	if got := player.inventory.Get(0).Damage; got != 6 {
		t.Fatalf("盾牌耐久损耗 = %d, want 6", got)
	}
}
