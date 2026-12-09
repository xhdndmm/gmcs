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

// TestBoggedArrowPoisonTicks 验证沼骸毒箭的效果时长/等级来源：
// 原版沼骸的箭在命中时施加 4 秒中毒 I（Minecraft Wiki・Bogged），
// 普通骷髅/流浪者的箭不附带中毒。
func TestBoggedArrowPoisonTicks(t *testing.T) {
	if boggedPoisonTicks != 4*20 {
		t.Fatalf("boggedPoisonTicks = %d, want %d", boggedPoisonTicks, 4*20)
	}
	// 4 秒 = 80 tick，按 25 tick/次的周期结算 3 次伤害，与原版备注
	// “dealing 3 damage total” 一致。
	if got := boggedPoisonTicks / effectPoisonInterval; got != 3 {
		t.Fatalf("沼骸毒箭的中毒伤害次数 = %d, want 3", got)
	}
	if got := strayArrowPoisonTicks(mobBogged); got != boggedPoisonTicks {
		t.Fatalf("沼骸中毒时长 = %d, want %d", got, boggedPoisonTicks)
	}
	for _, kind := range []mobKind{mobSkeleton, mobStray, mobPillager} {
		if got := strayArrowPoisonTicks(kind); got != 0 {
			t.Fatalf("%s 中毒时长 = %d, want 0", mobKinds[kind].name, got)
		}
	}
	// 毒药水本体持续 900 tick（45 秒）：沼骸毒箭必须覆盖成 4 秒而不是沿用。
	effects := registry.PotionEffectList(registry.PotionPoison)
	if len(effects) != 1 || effects[0].ID != registry.MobEffectPoison || effects[0].Duration != 900 {
		t.Fatalf("毒药水效果 = %+v, want 1 条 Poison 900 tick", effects)
	}
}

// TestBoggedArrowPoisonsPlayer 验证沼骸射出的箭命中玩家后施加 4 秒中毒 I：
// 箭矢同时携带毒药水 ID（用于物品/元数据）与固定的 4 秒中毒时长。
func TestBoggedArrowPoisonsPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BoggedPlayer")
	// 固定为夜晚：白天阳光下亡灵会持续被点燃（原版行为），
	// 避免日光燃烧干扰本用例的断言。
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "BoggedPlayer")
	if !instance.arrowsEnabled {
		t.Fatal("arrows disabled: registry data missing")
	}

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1, int(math.Floor(spawnZ)), 1, 8)
	bogged := instance.addMob(world.DimensionOverworld, mobBogged, spawnX, spawnY, spawnZ+6)
	if bogged == nil {
		t.Fatal("沼骸生成失败")
	}
	instance.entityMu.Lock()
	bogged.ShootCooldown = 0
	instance.entityMu.Unlock()
	instance.tick()

	instance.entityMu.Lock()
	count := len(instance.arrows)
	var fired *arrowEntity
	for _, arrow := range instance.arrows {
		fired = arrow
	}
	var potionID, poisonTicks int32
	if fired != nil {
		potionID, poisonTicks = fired.PotionID, fired.PoisonTicks
	}
	instance.entityMu.Unlock()
	if count != 1 || fired == nil {
		t.Fatalf("沼骸射出的箭 = %d, want 1", count)
	}
	if potionID != registry.PotionPoison+1 || poisonTicks != boggedPoisonTicks {
		t.Fatalf("沼骸毒箭 PotionID = %d, PoisonTicks = %d, want %d/%d",
			potionID, poisonTicks, registry.PotionPoison+1, boggedPoisonTicks)
	}

	poisoned := false
	for i := 0; i < 40; i++ {
		instance.tick()
		player.stateMu.Lock()
		poisoned = player.effects[registry.MobEffectPoison].active
		player.stateMu.Unlock()
		if poisoned {
			break
		}
	}
	if !poisoned {
		t.Fatal("沼骸毒箭命中后玩家没有中毒")
	}
	player.stateMu.Lock()
	poison := player.effects[registry.MobEffectPoison]
	player.stateMu.Unlock()
	// 效果在本帧 tickArrows 施加，玩家效果推进在此前执行，因此时长未被扣减。
	if poison.amplifier != 0 || poison.duration != boggedPoisonTicks {
		t.Fatalf("玩家中毒 = {等级 %d, 时长 %d}, want {0, %d}",
			poison.amplifier, poison.duration, boggedPoisonTicks)
	}
}

// TestBoggedArrowPoisonsMob 验证沼骸毒箭命中生物时同样施加 4 秒中毒 I。
// 沼骸只对玩家射击，因此直接生成一支携带相同字段的箭验证命中结算。
func TestBoggedArrowPoisonsMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BoggedMob")
	player := findSession(t, instance, "BoggedMob")
	if !instance.arrowsEnabled {
		t.Fatal("arrows disabled: registry data missing")
	}

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1, int(math.Floor(spawnZ)), 1, 6)
	pig := instance.addMob(world.DimensionOverworld, mobPig, spawnX, spawnY, spawnZ+2)
	if pig == nil {
		t.Fatal("猪生成失败")
	}
	arrow := instance.spawnProjectile(world.DimensionOverworld, spawnX, spawnY+0.8, spawnZ,
		0, 0, 3, 2, player.entityID, 0, false, registry.PotionPoison+1, 0, 0, "")
	if arrow == nil {
		t.Fatal("spawnProjectile 返回 nil")
	}
	instance.entityMu.Lock()
	arrow.PoisonTicks = boggedPoisonTicks
	instance.entityMu.Unlock()
	instance.tick()

	instance.entityMu.Lock()
	poison := pig.Effects[registry.MobEffectPoison]
	health := pig.Health
	instance.entityMu.Unlock()
	if !poison.active {
		t.Fatal("沼骸毒箭命中后生物没有中毒")
	}
	if poison.amplifier != 0 || poison.duration != boggedPoisonTicks {
		t.Fatalf("生物中毒 = {等级 %d, 时长 %d}, want {0, %d}",
			poison.amplifier, poison.duration, boggedPoisonTicks)
	}
	if health >= mobKinds[mobPig].health {
		t.Fatalf("箭矢未命中生物：health = %v, want < %v", health, mobKinds[mobPig].health)
	}
}

// TestSkeletonArrowAppliesNoPoison 是沼骸毒箭的对照组：普通骷髅箭命中玩家
// 造成伤害，但不施加中毒。
func TestSkeletonArrowAppliesNoPoison(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PlainArrow")
	player := findSession(t, instance, "PlainArrow")
	if !instance.arrowsEnabled {
		t.Fatal("arrows disabled: registry data missing")
	}

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1, int(math.Floor(spawnZ)), 1, 4)
	arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ+3,
		0, 0, -3, skeletonArrowDamage, 0, 0, false, 0)
	if arrow == nil {
		t.Fatal("spawnArrow 返回 nil")
	}
	if arrow.PotionID != 0 || arrow.PoisonTicks != 0 {
		t.Fatalf("普通骷髅箭 PotionID = %d, PoisonTicks = %d, want 0/0", arrow.PotionID, arrow.PoisonTicks)
	}
	instance.tick()

	health, _, _ := player.healthStatus()
	if health >= maxPlayerHealth {
		t.Fatalf("普通骷髅箭未命中玩家：health = %v", health)
	}
	player.stateMu.Lock()
	poison := player.effects[registry.MobEffectPoison]
	player.stateMu.Unlock()
	if poison.active {
		t.Fatalf("普通骷髅箭不应施加中毒：%+v", poison)
	}
}
