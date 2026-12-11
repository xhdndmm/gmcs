//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// 击杀进度触发器测试：条件匹配、错误实体/环境死亡不触发、经验奖励只发
// 一次，以及 requirements 与条件形状处理。

const advancementKillZombieJSON = `{
  "criteria": {
    "kill": {
      "trigger": "minecraft:player_killed_entity",
      "conditions": {"entity": {"type": "minecraft:zombie"}}
    }
  }
}`

const advancementKillSkeletonJSON = `{
  "criteria": {
    "kill": {
      "trigger": "minecraft:player_killed_entity",
      "conditions": {"entity": "minecraft:skeleton"}
    }
  }
}`

const advancementKillAnyJSON = `{
  "criteria": {
    "kill": {"trigger": "minecraft:player_killed_entity"}
  }
}`

// writeAdvancementFilesAndLoad 写入数据包后立即重载进度注册表。
// 玩家创建/移动可能已经触发一次惰性加载（空注册表），不重载会看不到
// 随后写入的测试进度。
func writeAdvancementFilesAndLoad(t *testing.T, instance *Server, files map[string]string) {
	t.Helper()
	writeAdvancementFiles(t, instance.config.WorldDir, files)
	if err := instance.loadAdvancementDatapack(instance.config.WorldDir); err != nil {
		t.Fatalf("加载进度失败: %v", err)
	}
}

// advancementKillTestSetup 在测试场上放置一名玩家与一只指定生物。
func advancementKillTestSetup(t *testing.T, kind mobKind) (*Server, *session, *mob) {
	t.Helper()
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	m := instance.addMob(world.DimensionOverworld, kind, 8.5, float64(groundY+1), 8.5)
	if m == nil {
		t.Fatal("生成测试生物失败")
	}
	return instance, player, m
}

// killAdvancementTestMob 把生物生命设为 1 并通过玩家近战击杀。
func killAdvancementTestMob(t *testing.T, instance *Server, player *session, m *mob) {
	t.Helper()
	instance.entityMu.Lock()
	m.Health = 1
	instance.entityMu.Unlock()
	instance.handleAttack(player, m.ID)
	instance.entityMu.Lock()
	dead := m.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("生物未被玩家近战击杀")
	}
}

// TestAdvancementKillTriggerGrantsMatchingEntity 验证玩家击杀匹配类型的
// 生物会授予对应条件，同时无 conditions 的条件按任意击杀处理。
func TestAdvancementKillTriggerGrantsMatchingEntity(t *testing.T) {
	instance, player, zombie := advancementKillTestSetup(t, mobZombie)
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"trigger/data/test/advancement/kill_zombie.json": advancementKillZombieJSON,
		"trigger/data/test/advancement/kill_any.json":    advancementKillAnyJSON,
	})

	killAdvancementTestMob(t, instance, player, zombie)
	if !instance.advancementCompleted(player, "test:kill_zombie") {
		t.Fatal("击杀僵尸后 zombie 条件应完成")
	}
	if !instance.advancementCompleted(player, "test:kill_any") {
		t.Fatal("无 conditions 的击杀条件应完成")
	}
}

// TestAdvancementKillTriggerIgnoresWrongEntity 验证击杀其他实体不会授予
// 类型不匹配的条件，但同一触发器仍会授予无 conditions 的条件。
func TestAdvancementKillTriggerIgnoresWrongEntity(t *testing.T) {
	instance, player, skeleton := advancementKillTestSetup(t, mobSkeleton)
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"trigger/data/test/advancement/kill_zombie.json":   advancementKillZombieJSON,
		"trigger/data/test/advancement/kill_skeleton.json": advancementKillSkeletonJSON,
		"trigger/data/test/advancement/kill_any.json":      advancementKillAnyJSON,
	})

	killAdvancementTestMob(t, instance, player, skeleton)
	if instance.advancementCompleted(player, "test:kill_zombie") {
		t.Fatal("击杀骷髅不应授予 zombie 条件")
	}
	if !instance.advancementCompleted(player, "test:kill_skeleton") {
		t.Fatal("击杀骷髅应授予 skeleton 条件")
	}
	if !instance.advancementCompleted(player, "test:kill_any") {
		t.Fatal("无 conditions 的击杀条件应完成")
	}
}

// TestAdvancementKillTriggerIgnoresEnvironmentalDeath 验证环境伤害致死不
// 走玩家击杀路径，因此不会授予击杀条件。
func TestAdvancementKillTriggerIgnoresEnvironmentalDeath(t *testing.T) {
	instance, player, zombie := advancementKillTestSetup(t, mobZombie)
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"trigger/data/test/advancement/kill_any.json": advancementKillAnyJSON,
	})
	if _, ok := instance.advancementByID("test:kill_any"); !ok {
		t.Fatal("测试进度未加载")
	}

	instance.entityMu.Lock()
	zombie.Health = 1
	env := mobEnvironment{dim: zombie.Dim, kind: zombie.Kind, x: zombie.X, z: zombie.Z}
	applied := instance.damageMob(zombie, 100, instance.fireDamageTypeID, &env)
	dead := zombie.Dead
	instance.entityMu.Unlock()
	if !applied || !dead {
		t.Fatal("环境伤害应杀死测试生物")
	}
	if instance.advancementCompleted(player, "test:kill_any") {
		t.Fatal("环境死亡不应授予玩家击杀条件")
	}
}

// TestAdvancementKillTriggerGrantsExperienceOnce 验证击杀新完成进度时只
// 发放一次 rewards.experience，重复击杀不重复发奖。
func TestAdvancementKillTriggerGrantsExperienceOnce(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFilesAndLoad(t, server, map[string]string{
		"trigger/data/test/advancement/reward.json": `{
  "criteria": {
    "kill": {
      "trigger": "minecraft:player_killed_entity",
      "conditions": {"entity": {"type": "minecraft:zombie"}}
    }
  },
  "rewards": {"experience": 9}
}`,
	})
	player := &session{}
	advancementTriggerKillEntity(server, player, "minecraft:zombie")
	advancementTriggerKillEntity(server, player, "minecraft:zombie")
	if _, _, total := player.experienceStatus(); total != 9 {
		t.Fatalf("经验奖励 = %d, want 9（只发一次）", total)
	}
	if !server.advancementCompleted(player, "test:reward") {
		t.Fatal("击杀后进度应完成")
	}
}

// TestAdvancementKillTriggerRespectsRequirements 验证只完成部分条件时进度
// 不完成、不发奖；满足全部 requirements 后才完成并发放经验。
func TestAdvancementKillTriggerRespectsRequirements(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFilesAndLoad(t, server, map[string]string{
		"trigger/data/test/advancement/pair.json": `{
  "criteria": {
    "zombie": {
      "trigger": "minecraft:player_killed_entity",
      "conditions": {"entity": {"type": "minecraft:zombie"}}
    },
    "skeleton": {
      "trigger": "minecraft:player_killed_entity",
      "conditions": {"entity": {"type": "minecraft:skeleton"}}
    }
  },
  "requirements": ["zombie", "skeleton"],
  "rewards": {"experience": 5}
}`,
	})
	player := &session{}
	advancementTriggerKillEntity(server, player, "minecraft:zombie")
	if server.advancementCompleted(player, "test:pair") {
		t.Fatal("只完成一个条件时进度不应完成")
	}
	if _, _, total := player.experienceStatus(); total != 0 {
		t.Fatalf("进度未完成时经验 = %d, want 0", total)
	}
	player.stateMu.Lock()
	zombieDone := player.advancementProgress["test:pair"]["zombie"]
	skeletonDone := player.advancementProgress["test:pair"]["skeleton"]
	player.stateMu.Unlock()
	if !zombieDone || skeletonDone {
		t.Fatalf("部分条件状态 = zombie:%v skeleton:%v, want true/false", zombieDone, skeletonDone)
	}

	advancementTriggerKillEntity(server, player, "minecraft:skeleton")
	if !server.advancementCompleted(player, "test:pair") {
		t.Fatal("全部条件完成后进度应完成")
	}
	if _, _, total := player.experienceStatus(); total != 5 {
		t.Fatalf("完成后经验 = %d, want 5", total)
	}
}

// TestAdvancementKillTriggerConditionShapes 验证支持的简单 conditions 形状
// 与保守拒绝未知形状/非击杀触发器。
func TestAdvancementKillTriggerConditionShapes(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFilesAndLoad(t, server, map[string]string{
		"shapes/data/test/advancement/any.json": `{
  "criteria": {"c": {"trigger": "minecraft:player_killed_entity"}}
}`,
		"shapes/data/test/advancement/string.json": `{
  "criteria": {"c": {"trigger": "minecraft:player_killed_entity", "conditions": {"entity": "minecraft:zombie"}}}
}`,
		"shapes/data/test/advancement/type.json": `{
  "criteria": {"c": {"trigger": "minecraft:player_killed_entity", "conditions": {"entity": {"type": "minecraft:zombie"}}}}
}`,
		"shapes/data/test/advancement/tag.json": `{
  "criteria": {"c": {"trigger": "minecraft:player_killed_entity", "conditions": {"entity": {"type": "#minecraft:undead"}}}}
}`,
		"shapes/data/test/advancement/tag_field.json": `{
  "criteria": {"c": {"trigger": "minecraft:player_killed_entity", "conditions": {"entity": {"tag": "minecraft:undead"}}}}
}`,
		"shapes/data/test/advancement/modern.json": `{
  "criteria": {"c": {"trigger": "minecraft:player_killed_entity", "conditions": {"entity": [{"condition": "minecraft:entity_properties", "entity": "this", "predicate": {"type": "minecraft:zombie"}}]}}}
}`,
		"shapes/data/test/advancement/kill_entity.json": `{
  "criteria": {"c": {"trigger": "minecraft:kill_entity", "conditions": {"entity": {"type": "minecraft:zombie"}}}}
}`,
		"shapes/data/test/advancement/unknown.json": `{
  "criteria": {"c": {"trigger": "minecraft:player_killed_entity", "conditions": {"entity": {"type": "minecraft:zombie", "nbt": "{}"}}}}
}`,
		"shapes/data/test/advancement/not_kill.json": `{
  "criteria": {"c": {"trigger": "minecraft:tick"}}
}`,
	})
	player := &session{}
	advancementTriggerKillEntity(server, player, "zombie")

	for _, id := range []string{
		"test:any", "test:string", "test:type", "test:tag", "test:tag_field", "test:modern", "test:kill_entity",
	} {
		if !server.advancementCompleted(player, id) {
			t.Fatalf("进度 %s 应完成", id)
		}
	}
	for _, id := range []string{"test:unknown", "test:not_kill"} {
		if server.advancementCompleted(player, id) {
			t.Fatalf("进度 %s 不应完成", id)
		}
	}
}
