//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"strings"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// 进度持久化与奖励测试：players.json 往返、旧记录兼容、未知进度/条件
// 丢弃，以及 rewards.loot 发放（放入物品栏/掉落溢出）与经验只发一次。

const advancementPersistenceJSON = `{
  "criteria": {
    "a": {"trigger": "minecraft:player_killed_entity"},
    "b": {"trigger": "minecraft:player_killed_entity"}
  },
  "requirements": ["a", "b"]
}`

const advancementLootRewardJSON = `{
  "criteria": {
    "kill": {"trigger": "minecraft:player_killed_entity"}
  },
  "rewards": {"loot": ["test:reward_loot"]}
}`

const advancementMissingLootJSON = `{
  "criteria": {
    "kill": {"trigger": "minecraft:player_killed_entity"}
  },
  "rewards": {"loot": ["test:missing_loot"]}
}`

const advancementExperienceRewardJSON = `{
  "criteria": {
    "kill": {"trigger": "minecraft:player_killed_entity"}
  },
  "rewards": {"experience": 9}
}`

const advancementLootRewardTableJSON = `{
  "pools": [
    {"rolls": 1, "entries": [{"type": "minecraft:item", "name": "minecraft:diamond"}]}
  ]
}`

// advancementTestItemID 返回测试用物品注册表 ID。
func advancementTestItemID(t *testing.T, name string) int32 {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("物品 %q 未注册：%v", name, err)
	}
	return id
}

// advancementInventoryCount 统计玩家物品栏中指定物品的总数量。
func advancementInventoryCount(player *session, itemID int32) int32 {
	var count int32
	for _, stack := range player.inventory.Slots() {
		if stack.ItemID == itemID {
			count += stack.Count
		}
	}
	return count
}

// TestAdvancementProgressPersistenceRoundTrip 验证只保存已完成条件，
// 经 players.json 编解码后恢复到新会话。
func TestAdvancementProgressPersistenceRoundTrip(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"progress/data/test/advancement/progress.json": advancementPersistenceJSON,
	})
	player := &session{server: server}
	player.stateMu.Lock()
	player.advancementProgress = map[string]map[string]bool{
		"test:progress": {"a": true, "b": false},
	}
	player.stateMu.Unlock()

	record := playerRecordFromSession(player)
	if len(record.Advancements) != 1 {
		t.Fatalf("持久化进度条目 = %+v，want 1 条", record.Advancements)
	}
	entry := record.Advancements[0]
	if entry.ID != "test:progress" || len(entry.Criteria) != 1 || entry.Criteria[0] != "a" {
		t.Fatalf("持久化进度条目 = %+v，want test:progress 的已完成条件 a", entry)
	}

	data, err := json.Marshal(playerFile{Players: []playerRecord{record}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"advancements":[{"id":"test:progress","criteria":["a"]}]`) {
		t.Fatalf("players.json 进度字段形状不符合预期：%s", data)
	}
	var decoded playerFile
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	restored := &session{server: server}
	restored.applyPlayerRecord(decoded.Players[0])
	restored.stateMu.Lock()
	progress := restored.advancementProgress["test:progress"]
	aDone := progress["a"]
	_, bSaved := progress["b"]
	entryCount := len(restored.advancementProgress)
	restored.stateMu.Unlock()
	if !aDone {
		t.Fatal("恢复后的条件 a 未完成")
	}
	if bSaved {
		t.Fatal("未完成的条件 b 不应被持久化")
	}
	if entryCount != 1 {
		t.Fatalf("恢复后的进度条目数 = %d，want 1", entryCount)
	}
}

// TestAdvancementProgressPersistenceOldRecordWithoutField 验证旧 players.json
// 不含 advancements 字段时仍能加载，且不写入空字段。
func TestAdvancementProgressPersistenceOldRecordWithoutField(t *testing.T) {
	const content = `{"players":[{"uuid":"00000000000000000000000000000001","name":"Old",` +
		`"dimension":"minecraft:overworld","x":0,"y":64,"z":0,"health":20,"food":20,` +
		`"game_mode":"survival"}]}`
	var file playerFile
	if err := json.Unmarshal([]byte(content), &file); err != nil {
		t.Fatalf("旧 players.json 解析失败：%v", err)
	}
	if len(file.Players) != 1 {
		t.Fatalf("旧 players.json 玩家数量 = %d，want 1", len(file.Players))
	}
	if file.Players[0].Advancements != nil {
		t.Fatalf("旧记录的 advancements = %+v，want nil", file.Players[0].Advancements)
	}
	var player session
	player.applyPlayerRecord(file.Players[0])
	player.stateMu.Lock()
	hasProgress := len(player.advancementProgress) != 0
	player.stateMu.Unlock()
	if hasProgress {
		t.Fatalf("旧记录不应恢复进度：%+v", player.advancementProgress)
	}
	data, err := json.Marshal(file.Players[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"advancements"`) {
		t.Fatalf("没有进度时不应写入 advancements 字段：%s", data)
	}
}

// TestAdvancementProgressPersistenceDropsUnknown 验证未知进度 ID、未知条件、
// 空条目与重复条件按数据包现状清理。
func TestAdvancementProgressPersistenceDropsUnknown(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"progress/data/test/advancement/progress.json": advancementPersistenceJSON,
	})
	player := &session{server: server}
	player.applyPlayerRecord(playerRecord{
		Dimension: "minecraft:overworld",
		X:         0,
		Y:         64,
		Z:         0,
		Advancements: []advancementProgressRecord{
			{ID: "test:progress", Criteria: []string{"b", "a", "ghost", "a"}},
			{ID: "test:removed", Criteria: []string{"a"}},
			{ID: "   ", Criteria: []string{"a"}},
			{ID: "test:progress", Criteria: nil},
		},
	})
	player.stateMu.Lock()
	progress := player.advancementProgress["test:progress"]
	_, hasGhost := progress["ghost"]
	_, hasA := progress["a"]
	_, hasB := progress["b"]
	entryCount := len(player.advancementProgress)
	player.stateMu.Unlock()
	if !hasA || !hasB {
		t.Fatalf("已知条件未恢复：%+v", progress)
	}
	if hasGhost {
		t.Fatal("未知条件 ghost 不应恢复")
	}
	if entryCount != 1 {
		t.Fatalf("进度条目数 = %d，want 1（未知 ID 丢弃）", entryCount)
	}
}

// TestAdvancementLootRewardInsertsIntoInventory 验证 rewards.loot 抽取的物品
// 放入玩家物品栏。
func TestAdvancementLootRewardInsertsIntoInventory(t *testing.T) {
	instance := newHopperTestServer(t)
	writeAdvancementFiles(t, instance.config.WorldDir, map[string]string{
		"loot/data/test/advancement/reward.json": advancementLootRewardJSON,
	})
	if err := instance.loadLootTableJSON("test:reward_loot", []byte(advancementLootRewardTableJSON)); err != nil {
		t.Fatalf("加载战利品表：%v", err)
	}
	player := trialChamberTestPlayer(t, instance, 8.5, 65, 8.5)
	advancementTriggerKillEntity(instance, player, "minecraft:zombie")
	if !instance.advancementCompleted(player, "test:reward") {
		t.Fatal("击杀后进度应完成")
	}
	diamond := advancementTestItemID(t, "minecraft:diamond")
	if got := advancementInventoryCount(player, diamond); got != 1 {
		t.Fatalf("物品栏钻石数量 = %d，want 1", got)
	}
}

// TestAdvancementLootRewardDropsOverflow 验证物品栏放不下的奖励物品掉落在
// 玩家位置。
func TestAdvancementLootRewardDropsOverflow(t *testing.T) {
	instance := newHopperTestServer(t)
	writeAdvancementFiles(t, instance.config.WorldDir, map[string]string{
		"loot/data/test/advancement/reward.json": advancementLootRewardJSON,
	})
	if err := instance.loadLootTableJSON("test:reward_loot", []byte(advancementLootRewardTableJSON)); err != nil {
		t.Fatalf("加载战利品表：%v", err)
	}
	player := trialChamberTestPlayer(t, instance, 8.5, 65, 8.5)
	stone := item.Stack{ItemID: advancementTestItemID(t, "minecraft:stone"), Count: 64}
	for slot := item.SlotHotbarStart; slot <= item.SlotMainEnd; slot++ {
		player.inventory.Set(slot, stone)
	}
	advancementTriggerKillEntity(instance, player, "minecraft:zombie")

	diamond := advancementTestItemID(t, "minecraft:diamond")
	if got := advancementInventoryCount(player, diamond); got != 0 {
		t.Fatalf("物品栏已满时钻石数量 = %d，want 0", got)
	}
	instance.entityMu.Lock()
	var dropped int32
	for _, entity := range instance.items {
		if entity.Stack.ItemID == diamond {
			dropped += entity.Stack.Count
		}
	}
	instance.entityMu.Unlock()
	if dropped != 1 {
		t.Fatalf("掉落物钻石数量 = %d，want 1", dropped)
	}
}

// TestAdvancementRewardsExperienceOnce 验证新完成进度的经验奖励只发一次。
func TestAdvancementRewardsExperienceOnce(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"reward/data/test/advancement/experience.json": advancementExperienceRewardJSON,
	})
	player := &session{}
	advancementTriggerKillEntity(server, player, "minecraft:zombie")
	advancementTriggerKillEntity(server, player, "minecraft:zombie")
	if _, _, total := player.experienceStatus(); total != 9 {
		t.Fatalf("经验奖励 = %d，want 9（只发一次）", total)
	}
}

// TestAdvancementLootRewardMissingTableNoOp 验证引用了未注册战利品表的
// rewards.loot 静默跳过，不影响进度完成。
func TestAdvancementLootRewardMissingTableNoOp(t *testing.T) {
	instance := newHopperTestServer(t)
	writeAdvancementFiles(t, instance.config.WorldDir, map[string]string{
		"loot/data/test/advancement/missing.json": advancementMissingLootJSON,
	})
	player := trialChamberTestPlayer(t, instance, 8.5, 65, 8.5)
	advancementTriggerKillEntity(instance, player, "minecraft:zombie")
	if !instance.advancementCompleted(player, "test:missing") {
		t.Fatal("击杀后进度应完成")
	}
	diamond := advancementTestItemID(t, "minecraft:diamond")
	if got := advancementInventoryCount(player, diamond); got != 0 {
		t.Fatalf("缺失战利品表不应放入物品，钻石数量 = %d", got)
	}
	instance.entityMu.Lock()
	dropped := len(instance.items)
	instance.entityMu.Unlock()
	if dropped != 0 {
		t.Fatalf("缺失战利品表不应生成掉落物，数量 = %d", dropped)
	}
}
