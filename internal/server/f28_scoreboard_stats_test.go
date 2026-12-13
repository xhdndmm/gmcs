//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f28ScoreAddObjective 直接注册测试记分项，避免测试依赖 /scoreboard 的权限
// 与命令解析路径。criteria 保留原版写法，用于验证统计准则的规范化匹配。
func f28ScoreAddObjective(t *testing.T, instance *Server, name, criteria string) {
	t.Helper()
	instance.scoreboardMu.Lock()
	defer instance.scoreboardMu.Unlock()
	if instance.objectives == nil {
		instance.objectives = make(map[string]*scoreboardObjective)
	}
	instance.objectives[name] = &scoreboardObjective{name: name, criteria: criteria, display: name}
}

// f28ScoreValue 返回记分项中某个持有者的分数；不存在时为 0。
func f28ScoreValue(instance *Server, objective, owner string) int32 {
	instance.scoreboardMu.Lock()
	defer instance.scoreboardMu.Unlock()
	return instance.scores[objective][owner]
}

// TestF28ScoreUsedItemCriterion 验证 Use Item 成功后累加原版 used 统计准则
// minecraft:used.<item>，并确认该准则禁止命令手动改写。
// 原版依据：1.21.11 ScoreboardCriterion 的 minecraft:used.* 映射到
// Stats.ITEM_USED；gmcs 在 notePlayerItemUseWithScoreboard（开始一次物品使用）
// 处近似记一次，方块放置（UseItemOn）不在本测试覆盖范围。
func TestF28ScoreUsedItemCriterion(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	f28ScoreAddObjective(t, instance, "usedBeef", "minecraft:used.minecraft:cooked_beef")

	beef, err := item.FromName("minecraft:cooked_beef", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, beef)
	instance.handleUseItem(player, 0)

	if got := f28ScoreValue(instance, "usedBeef", player.name); got != 1 {
		t.Fatalf("used.minecraft:cooked_beef = %d, want 1", got)
	}
	if !readOnlyScoreboardCriteria("minecraft:used.minecraft:cooked_beef") {
		t.Fatal("used 统计准则应为服务器只读准则")
	}
}

// TestF28ScoreMinedBlockCriterion 验证玩家用正确工具移除方块后累加
// minecraft:mined.<block>。原版依据：ServerPlayerGameMode.destroyBlock
// 在 hasCorrectToolForDrops 成立时走 Block.playerDestroy 并按 Stats.BLOCK_MINED
// 记分（创造模式提前返回，不记 mined）。
func TestF28ScoreMinedBlockCriterion(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	f28ScoreAddObjective(t, instance, "minedStone", "minecraft:mined.minecraft:stone")
	// 缺省内层命名空间的原版写法应与完整资源位置匹配到同一统计项。
	f28ScoreAddObjective(t, instance, "minedStoneShort", "minecraft:mined.stone")
	f28ScoreAddObjective(t, instance, "usedPickaxe", "minecraft:used.minecraft:diamond_pickaxe")

	pickaxe, err := item.FromName("minecraft:diamond_pickaxe", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, pickaxe)
	instance.destroyBlockByPlayer(player, pickaxe, world.DimensionOverworld,
		8, groundY, 8, world.StoneBlock)
	if got := f28ScoreValue(instance, "minedStone", player.name); got != 1 {
		t.Fatalf("mined.minecraft:stone = %d, want 1", got)
	}
	if got := f28ScoreValue(instance, "minedStoneShort", player.name); got != 1 {
		t.Fatalf("mined.stone（缺省命名空间）= %d, want 1", got)
	}
	// 原版 ItemStack.mineBlock 会在正确工具挖掉方块时累加工具的 used 统计。
	if got := f28ScoreValue(instance, "usedPickaxe", player.name); got != 1 {
		t.Fatalf("used.minecraft:diamond_pickaxe = %d, want 1", got)
	}
	if got := instance.testWorld().BlockAt(8, groundY, 8); got != world.AirBlock {
		t.Fatalf("被挖掘方块状态 = %d, want 空气", got)
	}
}

// TestF28ScoreKilledEntityCriterion 验证玩家近战击杀生物后累加
// minecraft:killed.<entity>。原版依据：Player.awardKillScore 按受害实体
// 类型累加 Stats.ENTITY_KILLED。
func TestF28ScoreKilledEntityCriterion(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	f28ScoreAddObjective(t, instance, "killedZombie", "minecraft:killed.minecraft:zombie")

	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 8.5, float64(groundY+1), 8.5)
	if zombie == nil {
		t.Fatal("生成测试僵尸失败")
	}
	instance.entityMu.Lock()
	zombie.Health = 1
	instance.entityMu.Unlock()
	instance.handleAttack(player, zombie.ID)
	instance.entityMu.Lock()
	dead := zombie.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("僵尸未被玩家近战击杀")
	}
	if got := f28ScoreValue(instance, "killedZombie", player.name); got != 1 {
		t.Fatalf("killed.minecraft:zombie = %d, want 1", got)
	}
}

// TestF28ScoreKilledByEntityCriterion 验证玩家被生物杀死后累加
// minecraft:killed_by.<entity>。原版依据：ServerPlayer.die 按伤害来源实体
// 类型累加 Stats.ENTITY_KILLED_BY；环境伤害（sourceMobID=0）不记分。
func TestF28ScoreKilledByEntityCriterion(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	f28ScoreAddObjective(t, instance, "killedByZombie", "minecraft:killed_by.minecraft:zombie")

	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 8.5, float64(groundY+1), 8.5)
	if zombie == nil {
		t.Fatal("生成测试僵尸失败")
	}
	if !instance.damagePlayer(player, 1000, mobKinds[mobZombie].name, zombie.ID,
		instance.mobAttackDamageTypeID, nil) {
		t.Fatal("致命伤害未生效")
	}
	if got := f28ScoreValue(instance, "killedByZombie", player.name); got != 1 {
		t.Fatalf("killed_by.minecraft:zombie = %d, want 1", got)
	}
}

// TestF28ScoreCraftedItemCriterion 验证从合成结果槽取走产物后累加
// minecraft:crafted.<item>，一次取走 4 个木棍记 4 分。原版依据：
// ResultSlot.checkTakeAchievements 按 Stats.ITEM_CRAFTED 与产物数量记分。
func TestF28ScoreCraftedItemCriterion(t *testing.T) {
	instance := newHopperTestServer(t)
	player := trialChamberTestPlayer(t, instance, 8.5, 100, 8.5)
	f28ScoreAddObjective(t, instance, "craftedSticks", "minecraft:crafted.minecraft:stick")

	plank, err := item.FromName("minecraft:oak_planks", 1)
	if err != nil {
		t.Fatal(err)
	}
	craft := newCraftingState(2)
	craft.grid[0] = plank
	craft.grid[2] = plank
	backing := craftSlotBacking{player: player, state: craft, windowZero: true}
	working := make([]item.Stack, 1+len(craft.grid))
	working[1] = plank
	working[3] = plank
	cursor := instance.craftResultClick(player, backing, working, item.Empty(),
		protocol.ContainerClick{Mode: protocol.ClickModePickup})

	stickName, ok := registry.ItemName(cursor.ItemID)
	if !ok || stickName != "minecraft:stick" || cursor.Count != 4 {
		t.Fatalf("合成产物 = %s ×%d, want minecraft:stick ×4", stickName, cursor.Count)
	}
	if got := f28ScoreValue(instance, "craftedSticks", player.name); got != 4 {
		t.Fatalf("crafted.minecraft:stick = %d, want 4", got)
	}
}
