//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 营火方块内效果与打火石重新点燃的回归测试。

// campfireTopY 返回营火方块顶面高度（营火碰撞高度 7/16）。
func campfireTopY(blockY int) float64 {
	return float64(blockY) + 7.0/16.0
}

// TestPlayerStandingOnCampfireTakesDamage 验证玩家站在点燃营火上每次受伤
// 普通营火 1 点、灵魂营火 2 点，熄灭后不受伤。
func TestPlayerStandingOnCampfireTakesDamage(t *testing.T) {
	for _, tc := range []struct {
		name  string
		block string
		want  float32
	}{
		{name: "Campfire", block: campfireBlockName, want: 1},
		{name: "SoulCampfire", block: soulCampfireBlockName, want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := newCampfireTestSpec(t)
			x, y, z := buildSpotNearSpawn(t, spec.server)
			state := placeBlockAt(t, spec.server, x, y, z, tc.block)
			player := spec.player
			player.health = maxPlayerHealth
			player.food = maxPlayerFood
			player.setPlayerPosition(float64(x)+0.5, campfireTopY(y), float64(z)+0.5, 0, 0)

			player.tickEnvironment(spec.server, []*session{player})
			health, _, _ := player.healthStatus()
			if got := maxPlayerHealth - health; got != tc.want {
				t.Fatalf("站在 %s 上首次伤害 = %v, want %v", tc.block, got, tc.want)
			}

			// 清除无敌帧后再次结算，确认持续站在营火上会继续受伤。
			player.lastHurt = time.Time{}
			player.tickEnvironment(spec.server, []*session{player})
			health, _, _ = player.healthStatus()
			if got := maxPlayerHealth - health; got != tc.want*2 {
				t.Fatalf("站在 %s 上第二次伤害累计 = %v, want %v", tc.block, got, tc.want*2)
			}

			// 熄灭后不再造成伤害。
			unlit, ok := campfireLitState(state, false)
			if !ok || !spec.server.testWorld().SetBlock(x, y, z, unlit) {
				t.Fatal("无法熄灭营火")
			}
			player.lastHurt = time.Time{}
			player.tickEnvironment(spec.server, []*session{player})
			health, _, _ = player.healthStatus()
			if got := maxPlayerHealth - health; got != tc.want*2 {
				t.Fatalf("熄灭的 %s 仍造成伤害：累计 %v", tc.block, got)
			}
		})
	}
}

// TestMobStandingOnCampfireTakesDamage 验证生物站在点燃营火上同样受到
// 1/2 点伤害，且受击无敌帧阻止同 tick 重复结算。
func TestMobStandingOnCampfireTakesDamage(t *testing.T) {
	for _, tc := range []struct {
		name  string
		block string
		want  float32
	}{
		{name: "MobCampfire", block: campfireBlockName, want: 1},
		{name: "MobSoulCampfire", block: soulCampfireBlockName, want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := newCampfireTestSpec(t)
			x, y, z := buildSpotNearSpawn(t, spec.server)
			placeBlockAt(t, spec.server, x, y, z, tc.block)
			m := spec.server.addMob(world.DimensionOverworld, mobPig,
				float64(x)+0.5, campfireTopY(y), float64(z)+0.5)
			if m == nil {
				t.Fatal("生成生物失败")
			}
			m.Health = 10
			w := spec.server.testWorld()

			spec.server.entityMu.Lock()
			_, _ = spec.server.tickMobEnvironment(w, m)
			spec.server.entityMu.Unlock()
			if got := 10 - m.Health; got != tc.want {
				t.Fatalf("生物站在 %s 上伤害 = %v, want %v", tc.block, got, tc.want)
			}

			// 同一次受击冷却内不重复扣血。
			m.HurtCooldown = mobHurtCooldownTicks
			spec.server.entityMu.Lock()
			_, _ = spec.server.tickMobEnvironment(w, m)
			spec.server.entityMu.Unlock()
			if got := 10 - m.Health; got != tc.want {
				t.Fatalf("受击冷却内 %s 重复伤害 = %v", tc.block, got)
			}
		})
	}
}

// TestFlintAndSteelRelightsCampfire 验证打火石把熄灭的普通/灵魂营火重新点亮，
// 并保留 waterlogged 等其余属性。
func TestFlintAndSteelRelightsCampfire(t *testing.T) {
	for _, block := range []string{campfireBlockName, soulCampfireBlockName} {
		t.Run(block, func(t *testing.T) {
			spec := newCampfireTestSpec(t)
			x, y, z := buildSpotNearSpawn(t, spec.server)
			lit := placeBlockAt(t, spec.server, x, y, z, block)
			unlit, ok := campfireLitState(lit, false)
			if !ok || !spec.server.testWorld().SetBlock(x, y, z, unlit) {
				t.Fatal("无法熄灭营火")
			}
			flint, err := item.FromName("minecraft:flint_and_steel", 1)
			if err != nil {
				t.Fatal(err)
			}
			spec.player.inventory.Set(spec.player.selectedHotbarSlot(), flint)
			use := protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}
			if !spec.server.tryUseFlintAndSteelFire(spec.player, spec.server.testWorld(), use, unlit) {
				t.Fatal("打火石未处理熄灭的营火")
			}
			if got := spec.server.testWorld().BlockAt(x, y, z); !campfireLitOf(got) {
				t.Fatalf("营火未被重新点亮：state=%d", got)
			}
		})
	}
}
