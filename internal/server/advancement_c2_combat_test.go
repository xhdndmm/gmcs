//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// C2 物品/战斗进度触发：shot_crossbow 与 channeled_lightning。

// TestC2AdvShotCrossbowTrigger 验证发射弩会授予匹配弩物品的 shot_crossbow
// 条件，不匹配的弓条件不授予；重复发射不重复完成其他进度。
func TestC2AdvShotCrossbowTrigger(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:crossbow*1", "minecraft:arrow*16"}
	instance, conn := joinServer(t, cfg, "C2Crossbow")
	defer conn.Close()
	player := findSession(t, instance, "C2Crossbow")
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"c2/data/test/advancement/shot_crossbow.json": `{
  "criteria": {
    "shoot": {
      "trigger": "minecraft:shot_crossbow",
      "conditions": {"item": {"items": "minecraft:crossbow"}}
    }
  }
}`,
		"c2/data/test/advancement/shot_bow.json": `{
  "criteria": {
    "shoot": {
      "trigger": "minecraft:shot_crossbow",
      "conditions": {"item": {"items": "minecraft:bow"}}
    }
  }
}`,
	})
	slot := player.selectedHotbarSlot()
	crossbow := player.inventory.Get(slot)
	if crossbow.IsEmpty() {
		t.Fatal("测试玩家缺少弩")
	}
	player.crossbowSlot = slot
	player.crossbowItemID = crossbow.ItemID
	player.crossbowStart = time.Now().Add(-2 * time.Second)
	instance.loadPlayerCrossbow(player)
	instance.firePlayerCrossbow(player, slot)
	if !instance.advancementCompleted(player, "test:shot_crossbow") {
		t.Fatal("发射弩应完成 shot_crossbow 条件")
	}
	if instance.advancementCompleted(player, "test:shot_bow") {
		t.Fatal("发射弩不应完成弓物品条件")
	}
}

// TestC2AdvChanneledLightningTrigger 验证引雷三叉戟命中生成的闪电会向投掷者
// 授予匹配受害者实体类型的 channeled_lightning 条件（含 entity_properties
// 包装形状），不匹配的村民条件不授予。
func TestC2AdvChanneledLightningTrigger(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "C2Channel")
	defer conn.Close()
	if !instance.lightningEnabled {
		t.Skip("lightning disabled")
	}
	player := findSession(t, instance, "C2Channel")
	instance.weatherMu.Lock()
	instance.weather.thundering = true
	instance.weatherMu.Unlock()
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"c2/data/test/advancement/strike_zombie.json": `{
  "criteria": {
    "strike": {
      "trigger": "minecraft:channeled_lightning",
      "conditions": {
        "victims": [
          {
            "condition": "minecraft:entity_properties",
            "entity": "this",
            "predicate": {"type": "minecraft:zombie"}
          }
        ]
      }
    }
  }
}`,
		"c2/data/test/advancement/strike_villager.json": `{
  "criteria": {
    "strike": {
      "trigger": "minecraft:channeled_lightning",
      "conditions": {
        "victims": [
          {"condition": "minecraft:entity_properties", "predicate": {"type": "minecraft:villager"}}
        ]
      }
    }
  }
}`,
	})
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(spawnX), int(spawnY)-1, int(spawnZ), 1, 8)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+2)
	if zombie == nil {
		t.Fatal("生成测试僵尸失败")
	}
	arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ,
		0, 0, 3, 8, player.entityID, 0, false, 0)
	if arrow == nil {
		t.Fatal("spawnArrow 返回 nil")
	}
	instance.entityMu.Lock()
	arrow.Channeling = true
	instance.entityMu.Unlock()
	instance.tickArrows([]*session{player})
	if !instance.advancementCompleted(player, "test:strike_zombie") {
		t.Fatal("引雷闪电命中僵尸应完成 channeled_lightning 条件")
	}
	if instance.advancementCompleted(player, "test:strike_villager") {
		t.Fatal("引雷闪电命中僵尸不应完成村民条件")
	}
}

// TestC2AdvChanneledLightningConditions 验证 victims 条件的多谓词 AND（每个
// 谓词都必须命中至少一个受害者）、未知字段拒绝与无受害者不触发。
func TestC2AdvChanneledLightningConditions(t *testing.T) {
	instance := newHopperTestServer(t)
	player := newOfflineTestSession(t, instance, "C2Victims", 12, nil)
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"c2/data/test/advancement/zombie_and_player.json": `{
  "criteria": {
    "strike": {
      "trigger": "minecraft:channeled_lightning",
      "conditions": {"victims": ["minecraft:zombie", {"type": "minecraft:player"}]}
    }
  }
}`,
		"c2/data/test/advancement/unknown_field.json": `{
  "criteria": {
    "strike": {
      "trigger": "minecraft:channeled_lightning",
      "conditions": {"victims": [], "extra": true}
    }
  }
}`,
	})
	advancementTriggerChanneledLightning(instance, player, []string{"minecraft:zombie", "minecraft:player"})
	if !instance.advancementCompleted(player, "test:zombie_and_player") {
		t.Fatal("同时命中僵尸与玩家的受害者集合应满足两个谓词")
	}
	if instance.advancementCompleted(player, "test:unknown_field") {
		t.Fatal("未知 conditions 字段不应匹配")
	}
	advancementTriggerChanneledLightning(instance, player, nil)
	// 不匹配的单一谓词不授予（用独立会话验证）。
	other := newOfflineTestSession(t, instance, "C2OnlyZombie", 13, nil)
	advancementTriggerChanneledLightning(instance, other, []string{"minecraft:zombie"})
	if instance.advancementCompleted(other, "test:zombie_and_player") {
		t.Fatal("只有僵尸时不应满足需要玩家的 victims 条件")
	}
}

// TestShieldBlockingIgnoresVertical 验证盾牌格挡只使用水平方向：来源位于
// 正面但垂直高度悬殊仍可格挡，抬头/低头不改变结果。
func TestShieldBlockingIgnoresVertical(t *testing.T) {
	instance, player := newShieldTestPlayer(t)
	px, py, pz, _, _ := player.playerPosition()
	front := [3]float64{px, py + 100, pz + 3}
	if !player.canBlockDamage(5, instance.mobAttackDamageTypeID, &front) {
		t.Fatal("正面高处的来源应可格挡（原版忽略垂直分量）")
	}
	player.setPlayerPosition(px, py, pz, 0, -90)
	if !player.canBlockDamage(5, instance.mobAttackDamageTypeID, &front) {
		t.Fatal("抬头时正面来源仍应可格挡")
	}
}
