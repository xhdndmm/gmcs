//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// newBeeStingTestServer 启动一台出生点已整平的测试服务器，并返回
// 玩家与玩家正前方 1 格处的蜜蜂（未被激怒）。
func newBeeStingTestServer(t *testing.T, name string) (*Server, *session, *mob) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	clearCorridor(instance, baseX, int(math.Floor(spawnY))-1, baseZ, 1, 4)
	bee := instance.addMob(world.DimensionOverworld, mobBee, spawnX, spawnY, spawnZ+1)
	if bee == nil {
		t.Fatal("生成蜜蜂失败")
	}
	return instance, player, bee
}

// provokeBee 把蜜蜂标记为激怒（原版蜜蜂受击后敌视攻击者）。
func provokeBee(instance *Server, bee *mob) {
	instance.entityMu.Lock()
	bee.Angry = true
	instance.entityMu.Unlock()
}

// TestBeeStingDamagesPoisonsAndKillsBee 验证被激怒的蜜蜂蜇玩家：抬手后造成
// 1 点伤害、施加约 10 秒中毒 I，蜜蜂失去螫针并在约 20 tick 内死亡，
// 死亡动画结束后从生物表移除。
func TestBeeStingDamagesPoisonsAndKillsBee(t *testing.T) {
	instance, player, bee := newBeeStingTestServer(t, "Stung")
	provokeBee(instance, bee)

	// 抬手期间不造成伤害，也不失去螫针。
	instance.tick()
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("抬手期间玩家已受伤：%v", health)
	}
	instance.entityMu.Lock()
	stungDuringWindup := bee.beeState().Stung
	instance.entityMu.Unlock()
	if stungDuringWindup {
		t.Fatal("抬手期间蜜蜂已失去螫针")
	}

	for i := 0; i < mobAttackWindupTicks+2; i++ {
		instance.tick()
	}
	health, _, _ := player.healthStatus()
	if want := float32(maxPlayerHealth - beeStingDamage); health != want {
		t.Fatalf("蜇刺后玩家生命值 = %v, want %v", health, want)
	}
	player.stateMu.Lock()
	poison := player.effects[registry.MobEffectPoison]
	player.stateMu.Unlock()
	// 原版中毒持续约 10 秒（200 tick）、等级 I（amplifier 0）；中毒每 tick
	// 递减，因此只断言剩余时间落在该窗口内。
	if !poison.active || poison.amplifier != 0 || poison.duration > 200 || poison.duration <= 190 {
		t.Fatalf("蜇刺后中毒效果 = %+v, want 约 10 秒中毒 I", poison)
	}

	instance.entityMu.Lock()
	stung, stingTicks, alive := bee.beeState().Stung, bee.beeState().StingTicks, !bee.Dead
	instance.entityMu.Unlock()
	if !stung || !alive {
		t.Fatalf("蜇刺后蜜蜂状态：stung=%v 存活=%v", stung, alive)
	}
	if stingTicks <= 0 || stingTicks > beeStingerDeathTicks {
		t.Fatalf("死亡倒计时 = %d, want 1..%d", stingTicks, beeStingerDeathTicks)
	}

	// 失去螫针后应在 beeStingerDeathTicks 内死亡。
	deadAt := 0
	for tick := 1; tick <= beeStingerDeathTicks+2; tick++ {
		instance.tick()
		instance.entityMu.Lock()
		dead := bee.Dead
		instance.entityMu.Unlock()
		if dead {
			deadAt = tick
			break
		}
	}
	if deadAt == 0 || deadAt > beeStingerDeathTicks {
		t.Fatalf("蜇刺后 %d tick 蜜蜂仍未死亡 (deadAt=%d)", beeStingerDeathTicks+2, deadAt)
	}

	// 死亡动画结束后实体从生物表移除。
	for i := 0; i < mobDeathTicks; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	_, present := instance.mobs[bee.ID]
	instance.entityMu.Unlock()
	if present {
		t.Fatal("死亡动画结束后蜜蜂仍在生物表中")
	}
}

// TestBeeNotAngryDoesNotSting 验证未被激怒的蜜蜂保持中立：即使紧贴玩家
// 也不会攻击，玩家生命值不变，蜜蜂保留螫针。
func TestBeeNotAngryDoesNotSting(t *testing.T) {
	instance, player, bee := newBeeStingTestServer(t, "CalmBee")

	for i := 0; i < 2*(mobAttackWindupTicks+mobAttackCooldown); i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("未激怒的蜜蜂造成了伤害：%v", health)
	}
	player.stateMu.Lock()
	poisoned := player.effects[registry.MobEffectPoison].active
	player.stateMu.Unlock()
	if poisoned {
		t.Fatal("未激怒的蜜蜂施加了中毒")
	}
	instance.entityMu.Lock()
	stung, dead := bee.beeState().Stung, bee.Dead
	instance.entityMu.Unlock()
	if stung || dead {
		t.Fatalf("未激怒的蜜蜂状态：stung=%v dead=%v", stung, dead)
	}
}

// TestBeeStingCreativeImmune 验证创造模式玩家不会被蜇：创造玩家不可被
// 生物索敌（canBeAttacked），因此不受伤、不中毒，蜜蜂也不会失去螫针。
func TestBeeStingCreativeImmune(t *testing.T) {
	instance, player, bee := newBeeStingTestServer(t, "CreativeStung")
	player.setGameMode(uint8(config.GameModeCreative))
	provokeBee(instance, bee)

	for i := 0; i < 2*(mobAttackWindupTicks+mobAttackCooldown); i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("创造模式玩家被蜇：%v", health)
	}
	player.stateMu.Lock()
	poisoned := player.effects[registry.MobEffectPoison].active
	player.stateMu.Unlock()
	if poisoned {
		t.Fatal("创造模式玩家被施加了中毒")
	}
	instance.entityMu.Lock()
	stung, dead := bee.beeState().Stung, bee.Dead
	instance.entityMu.Unlock()
	if stung || dead {
		t.Fatalf("创造模式玩家未受伤时蜜蜂状态：stung=%v dead=%v", stung, dead)
	}
}
