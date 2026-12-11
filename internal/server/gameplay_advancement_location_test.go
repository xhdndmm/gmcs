//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"testing"

	"gmcs/internal/registry"
)

// 位置类进度触发器测试：enter_block 按脚下方块/状态属性授予条件，
// location 按维度/群系授予条件；重复事件不重复授予或发奖。

const advancementEnterStoneJSON = `{
  "criteria": {
    "enter": {
      "trigger": "minecraft:enter_block",
      "conditions": {"block": "minecraft:stone"}
    }
  }
}`

// TestAdvancementEnterBlockTriggerGrantsMatchingBlock 验证首次位置求值匹配
// 空气、进入石头方块后授予 stone 条件。
func TestAdvancementEnterBlockTriggerGrantsMatchingBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	writeAdvancementFiles(t, instance.config.WorldDir, map[string]string{
		"trigger/data/test/advancement/enter_stone.json": advancementEnterStoneJSON,
		"trigger/data/test/advancement/enter_air.json": `{
  "criteria": {"enter": {"trigger": "minecraft:enter_block", "conditions": {"block": {"blocks": "minecraft:air"}}}}
}`,
		// block tag 条件本阶段不支持，保守地不匹配。
		"trigger/data/test/advancement/enter_tag.json": `{
  "criteria": {"enter": {"trigger": "minecraft:enter_block", "conditions": {"block": {"tag": "#minecraft:stone_bricks"}}}}
}`,
	})
	feetY := groundY + 1
	player := trialChamberTestPlayer(t, instance, 8.5, float64(feetY), 8.5)
	if !instance.advancementCompleted(player, "test:enter_air") {
		t.Fatal("站在空气方块上应完成 air 条件（首次位置求值）")
	}
	if instance.advancementCompleted(player, "test:enter_stone") {
		t.Fatal("站在空气上不应完成 stone 条件")
	}

	placeBlockAt(t, instance, 9, feetY, 8, "minecraft:stone")
	player.setPlayerPosition(9.5, float64(feetY), 8.5, 0, 0)
	if !instance.advancementCompleted(player, "test:enter_stone") {
		t.Fatal("进入石头方块后应完成 stone 条件")
	}
	if instance.advancementCompleted(player, "test:enter_tag") {
		t.Fatal("不支持的 block tag 条件不应完成")
	}
}

// TestAdvancementEnterBlockTriggerIgnoresWrongBlock 验证进入其他方块不会
// 授予石头条件。
func TestAdvancementEnterBlockTriggerIgnoresWrongBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	writeAdvancementFiles(t, instance.config.WorldDir, map[string]string{
		"trigger/data/test/advancement/enter_stone.json": advancementEnterStoneJSON,
	})
	feetY := groundY + 1
	player := trialChamberTestPlayer(t, instance, 8.5, float64(feetY), 8.5)

	placeBlockAt(t, instance, 9, feetY, 8, "minecraft:dirt")
	player.setPlayerPosition(9.5, float64(feetY), 8.5, 0, 0)
	if instance.advancementCompleted(player, "test:enter_stone") {
		t.Fatal("进入泥土方块不应完成 stone 条件")
	}
}

// TestAdvancementEnterBlockTriggerMatchesStateProperties 验证 state 属性谓词
// 匹配时授予、属性不匹配时不授予。
func TestAdvancementEnterBlockTriggerMatchesStateProperties(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	writeAdvancementFiles(t, instance.config.WorldDir, map[string]string{
		"trigger/data/test/advancement/enter_log_x.json": `{
  "criteria": {
    "enter": {
      "trigger": "minecraft:enter_block",
      "conditions": {"block": "minecraft:furnace", "state": {"facing": "north"}}
    }
  }
}`,
	})
	feetY := groundY + 1
	player := trialChamberTestPlayer(t, instance, 8.5, float64(feetY), 8.5)
	gameWorld := instance.testWorld()

	facingSouth, ok := registry.BlockStateWithProps("minecraft:furnace", map[string]string{"facing": "south", "lit": "false"})
	if !ok {
		t.Fatal("未找到 furnace[facing=south] 状态")
	}
	if !gameWorld.SetBlock(9, feetY, 8, facingSouth) {
		t.Fatal("放置 furnace[facing=south] 失败")
	}
	player.setPlayerPosition(9.5, float64(feetY), 8.5, 0, 0)
	if instance.advancementCompleted(player, "test:enter_log_x") {
		t.Fatal("facing=south 不应完成 facing=north 条件")
	}

	facingNorth, ok := registry.BlockStateWithProps("minecraft:furnace", map[string]string{"facing": "north", "lit": "false"})
	if !ok {
		t.Fatal("未找到 furnace[facing=north] 状态")
	}
	if !gameWorld.SetBlock(10, feetY, 8, facingNorth) {
		t.Fatal("放置 furnace[facing=north] 失败")
	}
	player.setPlayerPosition(10.5, float64(feetY), 8.5, 0, 0)
	if !instance.advancementCompleted(player, "test:enter_log_x") {
		t.Fatal("facing=north 应完成 facing=north 条件")
	}
}

// TestAdvancementLocationTriggerGrantsDimensionAndBiome 验证 location 触发器
// 按玩家所在维度与群系授予条件，且不匹配的维度条件不授予。
func TestAdvancementLocationTriggerGrantsDimensionAndBiome(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	gameWorld := instance.testWorld()
	biomeID, ok := gameWorld.BiomeAt(8, 8)
	if !ok {
		t.Fatal("测试区块未加载群系")
	}
	biomeNames := registry.SyncEntryNames("minecraft:worldgen/biome")
	if int(biomeID) >= len(biomeNames) {
		t.Fatalf("群系 ID %d 超出同步注册表", biomeID)
	}
	biomeName := biomeNames[biomeID]
	writeAdvancementFiles(t, instance.config.WorldDir, map[string]string{
		"location/data/test/advancement/dimension.json": `{
  "criteria": {"locate": {"trigger": "minecraft:location", "conditions": {"dimension": "minecraft:overworld"}}}
}`,
		"location/data/test/advancement/biome.json": fmt.Sprintf(`{
  "criteria": {"locate": {"trigger": "minecraft:location", "conditions": {"biome": %q}}}
}`, biomeName),
		"location/data/test/advancement/other_dimension.json": `{
  "criteria": {"locate": {"trigger": "minecraft:location", "conditions": {"dimension": "minecraft:the_nether"}}}
}`,
		"location/data/test/advancement/position.json": `{
  "criteria": {"locate": {"trigger": "minecraft:location", "conditions": {"position": {"x": {"min": 8, "max": 9}, "z": {"min": 8, "max": 9}}}}}
}`,
		"location/data/test/advancement/other_position.json": `{
  "criteria": {"locate": {"trigger": "minecraft:location", "conditions": {"position": {"x": {"min": 100, "max": 101}}}}}
}`,
	})

	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	if !instance.advancementCompleted(player, "test:dimension") {
		t.Fatal("主世界玩家应完成 overworld 维度条件")
	}
	if !instance.advancementCompleted(player, "test:biome") {
		t.Fatalf("玩家所在群系 %s 应完成 biome 条件", biomeName)
	}
	if instance.advancementCompleted(player, "test:other_dimension") {
		t.Fatal("主世界玩家不应完成下界维度条件")
	}
	if !instance.advancementCompleted(player, "test:position") {
		t.Fatal("玩家位置应匹配 position 条件")
	}
	if instance.advancementCompleted(player, "test:other_position") {
		t.Fatal("玩家位置不应匹配其他的 position 条件")
	}
}

// TestAdvancementLocationTriggerGrantsRewardOnce 验证 location 条件重复
// 求值时只授予一次，rewards.experience 也只发放一次。
func TestAdvancementLocationTriggerGrantsRewardOnce(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	writeAdvancementFiles(t, instance.config.WorldDir, map[string]string{
		"location/data/test/advancement/reward.json": `{
  "criteria": {"locate": {"trigger": "minecraft:location", "conditions": {"dimension": "minecraft:overworld"}}},
  "rewards": {"experience": 6}
}`,
	})
	feetY := groundY + 1
	player := trialChamberTestPlayer(t, instance, 8.5, float64(feetY), 8.5)
	if _, _, total := player.experienceStatus(); total != 6 {
		t.Fatalf("首次完成经验 = %d, want 6", total)
	}

	// 移动到新的脚下方块会再次求值 location；条件已完成，不得重复发奖。
	player.setPlayerPosition(9.5, float64(feetY), 8.5, 0, 0)
	// 同一脚下方块内的重复移动直接跳过触发器求值。
	player.setPlayerPosition(9.5, float64(feetY), 8.5, 0, 0)
	if _, _, total := player.experienceStatus(); total != 6 {
		t.Fatalf("重复求值后经验 = %d, want 6（只发一次）", total)
	}
	player.stateMu.Lock()
	granted := len(player.advancementProgress["test:reward"])
	player.stateMu.Unlock()
	if granted != 1 {
		t.Fatalf("已完成条件数 = %d, want 1", granted)
	}
}
