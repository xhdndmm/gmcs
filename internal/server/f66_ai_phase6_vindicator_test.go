//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

func TestPhase6VindicatorGoalRegistered(t *testing.T) {
	spec := mobAISpecs[mobVindicator]
	if spec.tick == nil || len(spec.goals) != 1 || len(spec.targetGoals) != 0 {
		t.Fatalf("Vindicator Goal 注册异常: goals=%d targets=%d", len(spec.goals), len(spec.targetGoals))
	}
	if flags := spec.goals[0].goal.Flags(); flags&(goalMove|goalLook|goalJump) != goalMove|goalLook|goalJump {
		t.Fatalf("Vindicator Goal flags = %#x", flags)
	}
}

func TestPhase6VindicatorFightAndIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Vindicator")
	defer conn.Close()
	player := findSession(t, instance, "Phase6Vindicator")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 8)
	v := instance.addMob(world.DimensionOverworld, mobVindicator, px+2, py, pz)
	if v == nil {
		t.Fatal("生成卫道士失败")
	}
	instance.entityMu.Lock()
	v.AttackCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	goalRunning := v.AI.goalRunning != 0
	instance.entityMu.Unlock()
	if !goalRunning {
		t.Fatal("Vindicator 未运行 Goal")
	}
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: px, y: py, z: pz})
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	moved := v.WanderTicks != 0 || v.WasInRange == false
	instance.entityMu.Unlock()
	if !moved {
		t.Fatal("Vindicator 无目标时未回到游荡")
	}
}

func TestPhase6VindicatorAxeDisablesShield(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:shield*1"}
	instance, conn := joinServer(t, cfg, "Phase6AxeShield")
	defer conn.Close()
	player := findSession(t, instance, "Phase6AxeShield")
	px, py, pz, _, _ := player.playerPosition()
	player.setPlayerPosition(px, py, pz, 0, 0)
	// 确保主手/副手装备盾牌并进入格挡。
	shieldID := mustItemID(t, "minecraft:shield")
	player.inventory.Set(0, item.Stack{ItemID: shieldID, Count: 1})
	player.blocking.Store(true)
	player.blockSlot.Store(0)
	player.blockItemID.Store(shieldID)
	// 正面攻击（玩家视线沿 +Z）。
	instance.performMobAttack(pendingAttack{
		player: player, damage: 5, name: "Vindicator", kind: mobVindicator,
		x: px, y: py - 1, z: pz + 3, disablesShield: true,
	})
	if player.blocking.Load() {
		t.Fatal("卫道士斧头命中盾牌后未禁用格挡")
	}
	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatalf("破盾后玩家未受伤: health=%v", health)
	}
}
