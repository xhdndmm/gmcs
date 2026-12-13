//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F28 进度触发器测试：consume_item、placed_block、tame_animal、
// villager_trade 与 slept_in_bed 的授予、条件匹配与不匹配路径。

// f28AdvPreparePlayer 构造一个带内存 writer、位于指定坐标的测试玩家。
func f28AdvPreparePlayer(t *testing.T, instance *Server, x, y, z float64) *session {
	t.Helper()
	return trialChamberTestPlayer(t, instance, x, y, z)
}

// f28AdvConsumeApple 让玩家完成一次苹果进食（直接驱动 completeEating）。
func f28AdvConsumeApple(t *testing.T, player *session) {
	t.Helper()
	apple := testStack(t, "minecraft:apple", 1)
	player.inventory.Set(player.selectedHotbarSlot(), apple)
	player.stateMu.Lock()
	player.food = 0
	player.stateMu.Unlock()
	player.useMu.Lock()
	player.eating = true
	player.eatingSlot = player.selectedHotbarSlot()
	player.eatingItemID = apple.ItemID
	player.useMu.Unlock()
	player.completeEating()
}

// TestF28AdvConsumeItemTrigger 验证完成进食会授予匹配物品的 consume_item
// 条件（含 items 列表与 count），不匹配物品不授予。
func TestF28AdvConsumeItemTrigger(t *testing.T) {
	instance := newHopperTestServer(t)
	player := f28AdvPreparePlayer(t, instance, 0.5, 1, 0.5)
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"f28/data/test/advancement/consume_apple.json": `{
  "criteria": {
    "eat": {
      "trigger": "minecraft:consume_item",
      "conditions": {"item": {"items": ["minecraft:bread", "minecraft:apple"], "count": 1}}
    }
  }
}`,
		"f28/data/test/advancement/consume_bread.json": `{
  "criteria": {
    "eat": {
      "trigger": "minecraft:consume_item",
      "conditions": {"item": {"items": "minecraft:bread"}}
    }
  }
}`,
	})
	if instance.advancementCompleted(player, "test:consume_apple") {
		t.Fatal("进食前进度不应完成")
	}
	f28AdvConsumeApple(t, player)
	if !instance.advancementCompleted(player, "test:consume_apple") {
		t.Fatal("食用苹果应完成匹配 items 列表的 consume_item 条件")
	}
	if instance.advancementCompleted(player, "test:consume_bread") {
		t.Fatal("食用苹果不应完成面包条件")
	}
}

// TestF28AdvPlacedBlockTrigger 验证成功放置方块会授予匹配 block/item/
// location 的 placed_block 条件，不匹配方块不授予。
func TestF28AdvPlacedBlockTrigger(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.config.SpawnProtectionRadius = 0
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	player := f28AdvPreparePlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"f28/data/test/advancement/place_stone.json": `{
  "criteria": {
    "place": {
      "trigger": "minecraft:placed_block",
      "conditions": {
        "block": "minecraft:stone",
        "item": {"items": "minecraft:stone"},
        "location": {"dimension": "minecraft:overworld"}
      }
    }
  }
}`,
		"f28/data/test/advancement/place_dirt.json": `{
  "criteria": {
    "place": {
      "trigger": "minecraft:placed_block",
      "conditions": {"block": "minecraft:dirt"}
    }
  }
}`,
	})
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:stone", 2))
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: 9, Y: groundY, Z: 8, Direction: 1,
	})
	if got := instance.testWorld().BlockAtNoLoad(9, groundY+1, 8); got != registry.BlockStateIDs["minecraft:stone"] {
		t.Fatalf("放置目标格状态 = %d, want stone", got)
	}
	if !instance.advancementCompleted(player, "test:place_stone") {
		t.Fatal("放置石头应完成 block/item/location 条件")
	}
	if instance.advancementCompleted(player, "test:place_dirt") {
		t.Fatal("放置石头不应完成泥土条件")
	}
}

// TestF28AdvTameAnimalTrigger 验证喂食驯服狼会授予 tame_animal 条件，
// 不匹配的实体类型不授予。
func TestF28AdvTameAnimalTrigger(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	wolf := instance.addMob(world.DimensionOverworld, mobWolf, 8.5, float64(groundY+1), 8.5)
	if wolf == nil {
		t.Fatal("生成测试狼失败")
	}
	instance.entityMu.Lock()
	wolf.Baby = false
	wolf.AgeTicks = 0
	instance.entityMu.Unlock()
	player := f28AdvPreparePlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	player.name = "F28Tamer"
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"f28/data/test/advancement/tame_wolf.json": `{
  "criteria": {"tame": {"trigger": "minecraft:tame_animal", "conditions": {"entity": {"type": "minecraft:wolf"}}}}
}`,
		"f28/data/test/advancement/tame_cat.json": `{
  "criteria": {"tame": {"trigger": "minecraft:tame_animal", "conditions": {"entity": {"type": "minecraft:cat"}}}}
}`,
	})
	beef := testStack(t, "minecraft:beef", 1)
	tamed := false
	for seed := uint64(1); seed <= 128; seed++ {
		player.inventory.Set(player.selectedHotbarSlot(), beef)
		instance.randState.Store(seed)
		instance.handleInteract(player, protocol.InteractDetails{
			TargetID: wolf.ID, Action: protocol.InteractActionInteract, Hand: 0,
		})
		instance.entityMu.Lock()
		tamed = wolf.Tamed
		instance.entityMu.Unlock()
		if tamed {
			break
		}
	}
	if !tamed {
		t.Fatal("128 个固定种子内喂食未驯服狼")
	}
	if !instance.advancementCompleted(player, "test:tame_wolf") {
		t.Fatal("驯服狼应完成 tame_animal wolf 条件")
	}
	if instance.advancementCompleted(player, "test:tame_cat") {
		t.Fatal("驯服狼不应完成猫条件")
	}
}

// TestF28AdvVillagerTradeTrigger 验证村民交易成功结算后授予匹配 item/
// villager 的 villager_trade 条件，不匹配商人类型不授予。
func TestF28AdvVillagerTradeTrigger(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F28Trader")
	player := findSession(t, instance, "F28Trader")
	processBarrier(t, conn)
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"f28/data/test/advancement/trade_emerald.json": `{
  "criteria": {
    "trade": {
      "trigger": "minecraft:villager_trade",
      "conditions": {
        "item": {"items": "minecraft:emerald"},
        "villager": {"type": "minecraft:villager"}
      }
    }
  }
}`,
		"f28/data/test/advancement/trade_wanderer.json": `{
  "criteria": {
    "trade": {
      "trigger": "minecraft:villager_trade",
      "conditions": {"villager": {"type": "minecraft:wandering_trader"}}
    }
  }
}`,
	})
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	villager := instance.addMob(world.DimensionOverworld, mobVillager, x+2, y, z)
	if villager == nil {
		t.Fatal("生成测试村民失败")
	}
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: villager.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	container := player.connContainer()
	if container == nil || container.merchant == nil {
		t.Fatal("交易窗口未打开")
	}
	container.mu.Lock()
	container.slots[merchantInputSlotA] = testStack(t, "minecraft:stick", 24)
	container.mu.Unlock()
	instance.handleSelectTrade(player, 0)
	player.setCursor(item.Empty())
	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: player.windowID, StateID: player.windowState,
		Slot: merchantResultSlot, Mode: protocol.ClickModePickup, MouseButton: 0,
	})
	if !instance.advancementCompleted(player, "test:trade_emerald") {
		t.Fatal("村民交易绿宝石应完成 item/villager 条件")
	}
	if instance.advancementCompleted(player, "test:trade_wanderer") {
		t.Fatal("村民交易不应完成流浪商人条件")
	}
}

// TestF28AdvSleptInBedTrigger 验证夜晚上床入睡会授予 slept_in_bed 条件，
// 入睡前进度不完成。
func TestF28AdvSleptInBedTrigger(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, z := 8, 8
	table := registry.PlacementBeds["minecraft:white_bed"]
	foot := table[0][bedPartFoot]
	head := table[0][bedPartHead]
	headZ := z + stairsFacingOffsets[0][2]
	w := instance.testWorld()
	if !w.SetBlock(x, groundY+1, z, foot) || !w.SetBlock(x, groundY+1, headZ, head) {
		t.Fatal("放置测试床失败")
	}
	player := f28AdvPreparePlayer(t, instance, float64(x)+0.5, float64(groundY+1), float64(z)+0.5)
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"f28/data/test/advancement/slept.json": `{
  "criteria": {"sleep": {"trigger": "minecraft:slept_in_bed"}}
}`,
	})
	if instance.advancementCompleted(player, "test:slept") {
		t.Fatal("入睡前进度不应完成")
	}
	instance.worldAge.Store(14000)
	if !instance.tryUseBed(player, w, world.DimensionOverworld, protocol.UseItemOn{
		Hand: 0, X: x, Y: groundY + 1, Z: z, Direction: 1,
	}, foot) {
		t.Fatal("夜晚使用床未成功")
	}
	if !instance.advancementCompleted(player, "test:slept") {
		t.Fatal("夜晚入睡应完成 slept_in_bed 条件")
	}
}
