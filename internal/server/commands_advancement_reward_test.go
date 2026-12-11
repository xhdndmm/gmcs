//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/registry"
)

// 进度奖励命令测试：/advancement grant 使进度新完成时按 rewards 发放经验、
// 配方与战利品各一次；重复 grant 不重复发奖，revoke 只清除进度，撤销后
// 重新 grant 会再次发奖。

// advancementRewardCommandJSON 是两条件 AND 进度，带经验、配方与战利品
// 三类奖励。
const advancementRewardCommandJSON = `{
  "criteria": {
    "a": {"trigger": "minecraft:tick"},
    "b": {"trigger": "minecraft:tick"}
  },
  "rewards": {
    "experience": 7,
    "recipes": ["minecraft:oak_planks"],
    "loot": ["test:loot"]
  }
}`

// advancementRewardCommandOrJSON 是 OR-of-AND 进度：a+b 或 c 完成即完成。
const advancementRewardCommandOrJSON = `{
  "criteria": {
    "a": {"trigger": "minecraft:tick"},
    "b": {"trigger": "minecraft:tick"},
    "c": {"trigger": "minecraft:tick"}
  },
  "requirements": [["a", "b"], ["c"]],
  "rewards": {
    "experience": 7,
    "recipes": ["minecraft:oak_planks"],
    "loot": ["test:loot"]
  }
}`

// advancementRewardCommandLootJSON 是固定掉落一块石头的战利品表，便于用
// 物品栏数量断言发奖次数。
const advancementRewardCommandLootJSON = `{
  "pools": [
    {"rolls": 1, "entries": [{"type": "minecraft:item", "name": "minecraft:stone"}]}
  ]
}`

// newAdvancementRewardCommandTest 构造带奖励进度、配方书与战利品表的最小
// 服务器与管理员会话；进度定义位于 test 命名空间。
func newAdvancementRewardCommandTest(t *testing.T, advancementJSON string) (*Server, *session, *bytes.Buffer) {
	t.Helper()
	server := newAdvancementTestServer(t)
	server.buildRecipeBook()
	if server.recipeBook == nil {
		t.Fatal("配方书未构建")
	}
	server.config.Ops = []string{"Admin"}
	server.players = make(map[[16]byte]*session)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"reward/data/test/advancement/reward.json": advancementJSON,
	})
	table, err := parseLootTable([]byte(advancementRewardCommandLootJSON))
	if err != nil {
		t.Fatalf("解析战利品表失败: %v", err)
	}
	if err := server.registerLootTable("test:loot", table); err != nil {
		t.Fatalf("注册战利品表失败: %v", err)
	}
	var buffer bytes.Buffer
	player := &session{server: server, writer: &buffer, name: "Admin"}
	player.uuid = [16]byte{1}
	player.joined.Store(true)
	server.players[player.uuid] = player
	return server, player, &buffer
}

// advancementRewardCommandStoneCount 返回玩家物品栏中的石头总数。
func advancementRewardCommandStoneCount(t *testing.T, player *session) int32 {
	t.Helper()
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatalf("未知物品 minecraft:stone: %v", err)
	}
	var count int32
	for _, stack := range player.inventory.Slots() {
		if stack.ItemID == stoneID {
			count += stack.Count
		}
	}
	return count
}

// assertAdvancementRewardCommandState 断言玩家累计获得的经验与战利品数量。
func assertAdvancementRewardCommandState(t *testing.T, player *session, experience, loot int32) {
	t.Helper()
	if _, _, total := player.experienceStatus(); total != experience {
		t.Fatalf("经验 = %d, want %d", total, experience)
	}
	if got := advancementRewardCommandStoneCount(t, player); got != loot {
		t.Fatalf("战利品石头数量 = %d, want %d", got, loot)
	}
}

// assertAdvancementRewardCommandRecipePackets 断言 buffer 中新增的配方解锁
// 包数量，并在有包时校验包内容。
func assertAdvancementRewardCommandRecipePackets(t *testing.T, server *Server, buffer *bytes.Buffer, want int) {
	t.Helper()
	packets := advancementRecipeBookAddPackets(t, buffer)
	if len(packets) != want {
		t.Fatalf("Recipe Book Add 包数 = %d, want %d", len(packets), want)
	}
	if want == 0 {
		return
	}
	expected := expectedAdvancementRecipeBookAdd(t, server, "minecraft:oak_planks")
	for i, packet := range packets {
		if !bytes.Equal(packet, expected) {
			t.Fatalf("第 %d 个配方解锁包内容不匹配\n got: %x\nwant: %x", i, packet, expected)
		}
	}
}

// TestAdvancementCommandGrantAwardsRewardsOnce 验证 grant 全部条件使进度新
// 完成时发放经验、配方与战利品各一次。
func TestAdvancementCommandGrantAwardsRewardsOnce(t *testing.T) {
	server, admin, buffer := newAdvancementRewardCommandTest(t, advancementRewardCommandJSON)
	runAdvancementCommand(t, server, admin, buffer, "/advancement grant Admin test:reward")
	if !server.advancementCompleted(admin, "test:reward") {
		t.Fatal("grant 后进度应完成")
	}
	assertAdvancementRewardCommandState(t, admin, 7, 1)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 1)
}

// TestAdvancementCommandGrantOnlyAwardsOnCompletion 验证 only 只授予一个
// 条件：未满足 requirements 时不发奖，授予最后一个条件使进度完成时发奖。
func TestAdvancementCommandGrantOnlyAwardsOnCompletion(t *testing.T) {
	server, admin, buffer := newAdvancementRewardCommandTest(t, advancementRewardCommandJSON)
	runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin test:reward only a")
	if server.advancementCompleted(admin, "test:reward") {
		t.Fatal("只授予 a 时进度不应完成")
	}
	assertAdvancementRewardCommandState(t, admin, 0, 0)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 0)

	runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin test:reward only b")
	if !server.advancementCompleted(admin, "test:reward") {
		t.Fatal("a 与 b 都授予后进度应完成")
	}
	assertAdvancementRewardCommandState(t, admin, 7, 1)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 1)
}

// TestAdvancementCommandGrantRepeatedNoDuplicateReward 验证重复 grant 已完成
// 的进度不重复发奖。
func TestAdvancementCommandGrantRepeatedNoDuplicateReward(t *testing.T) {
	server, admin, buffer := newAdvancementRewardCommandTest(t, advancementRewardCommandJSON)
	runAdvancementCommand(t, server, admin, buffer, "/advancement grant Admin test:reward")
	assertAdvancementRewardCommandState(t, admin, 7, 1)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 1)

	runAdvancementCommand(t, server, admin, buffer, "/advancement grant Admin test:reward")
	assertAdvancementRewardCommandState(t, admin, 7, 1)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 0)
}

// TestAdvancementCommandRevokeThenGrantAwardsAgain 验证 revoke 只清除进度、
// 不发奖；撤销后重新 grant 会再次发奖一次。
func TestAdvancementCommandRevokeThenGrantAwardsAgain(t *testing.T) {
	server, admin, buffer := newAdvancementRewardCommandTest(t, advancementRewardCommandJSON)
	runAdvancementCommand(t, server, admin, buffer, "/advancement grant Admin test:reward")
	assertAdvancementRewardCommandState(t, admin, 7, 1)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 1)

	runAdvancementCommand(t, server, admin, buffer, "/advancement revoke Admin test:reward")
	if server.advancementCompleted(admin, "test:reward") {
		t.Fatal("revoke 后进度不应完成")
	}
	assertAdvancementRewardCommandState(t, admin, 7, 1)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 0)

	runAdvancementCommand(t, server, admin, buffer, "/advancement grant Admin test:reward")
	if !server.advancementCompleted(admin, "test:reward") {
		t.Fatal("重新 grant 后进度应完成")
	}
	assertAdvancementRewardCommandState(t, admin, 14, 2)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 1)
}

// TestAdvancementCommandGrantIncompleteRequirementsNoReward 验证未满足任一
// requirements 分组时不发奖；满足一个分组后发奖一次，再授予已完成条件不
// 重复发奖。
func TestAdvancementCommandGrantIncompleteRequirementsNoReward(t *testing.T) {
	server, admin, buffer := newAdvancementRewardCommandTest(t, advancementRewardCommandOrJSON)
	runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin test:reward only a")
	if server.advancementCompleted(admin, "test:reward") {
		t.Fatal("a+b 与 c 都未满足时进度不应完成")
	}
	assertAdvancementRewardCommandState(t, admin, 0, 0)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 0)

	runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin test:reward only c")
	if !server.advancementCompleted(admin, "test:reward") {
		t.Fatal("满足 c 分组后进度应完成")
	}
	assertAdvancementRewardCommandState(t, admin, 7, 1)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 1)

	runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin test:reward only a")
	assertAdvancementRewardCommandState(t, admin, 7, 1)
	assertAdvancementRewardCommandRecipePackets(t, server, buffer, 0)
}
