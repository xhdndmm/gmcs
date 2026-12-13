//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// F38 存档边界：末影箱、状态效果、配方覆盖、进度条件与统计这五个
// players.json 可选字段在记录级清洗函数 sanitizePlayerRecord 中的行为。
// 这些字段的基础持久化已在各自批次实现，本批补的是“坏记录/旧记录”边界：
// 越界槽位、未知效果、重复条目与非法名称不能进入落盘结果或恢复路径。

// TestF38StorageEnderChestRecordBoundary 验证末影箱记录在边界处丢弃越界
// 槽位、非正数量与空物品名，同一槽位的重复记录保留最后一条，并按槽位升序
// 输出；未知物品名保留（恢复路径负责跳过并记录日志）。
func TestF38StorageEnderChestRecordBoundary(t *testing.T) {
	record := playerRecord{EnderItems: []playerItem{
		{Slot: 2, Item: "minecraft:diamond", Count: 5},
		{Slot: 2, Item: "minecraft:emerald", Count: 3},
		{Slot: enderChestSlots, Item: "minecraft:stone", Count: 1},
		{Slot: -1, Item: "minecraft:diamond", Count: 1},
		{Slot: 4, Item: "   ", Count: 1},
		{Slot: 5, Item: "minecraft:stone", Count: 0},
		{Slot: 0, Item: "minecraft:apple", Count: 7},
		{Slot: 6, Item: "minecraft:future_item", Count: 2},
	}}
	sanitizePlayerRecord(&record)
	want := []playerItem{
		{Slot: 0, Item: "minecraft:apple", Count: 7},
		{Slot: 2, Item: "minecraft:emerald", Count: 3},
		{Slot: 6, Item: "minecraft:future_item", Count: 2},
	}
	if len(record.EnderItems) != len(want) {
		t.Fatalf("末影箱边界清洗结果 = %+v, want %+v", record.EnderItems, want)
	}
	for i, expected := range want {
		got := record.EnderItems[i]
		if got.Slot != expected.Slot || got.Item != expected.Item || got.Count != expected.Count {
			t.Fatalf("末影箱第 %d 条 = %+v, want %+v", i, got, expected)
		}
	}
	// 再次清洗应保持稳定，避免每次自动保存都改写记录。
	sanitizePlayerRecord(&record)
	if len(record.EnderItems) != len(want) || record.EnderItems[1].Item != "minecraft:emerald" {
		t.Fatalf("末影箱清洗不幂等：%+v", record.EnderItems)
	}
}

// TestF38StorageEffectsRecordBoundary 验证效果记录丢弃未知 ID、零/非法时长
// 与瞬间效果（施加时已结算，不应作为持续效果保存），负等级夹到 0，重复 ID
// 保留最后一条；清洗后的记录经恢复路径只产生一个有效效果（无限时长、等级 2）。
func TestF38StorageEffectsRecordBoundary(t *testing.T) {
	record := playerRecord{Effects: []effectRecord{
		{ID: registry.MobEffectSpeed, Duration: 200, Amplifier: -3},
		{ID: registry.MobEffectSpeed, Duration: -1, Amplifier: 2},
		{ID: -1, Duration: 20},
		{ID: mobEffectCount, Duration: 20},
		{ID: registry.MobEffectInstantHealth, Duration: 200, Amplifier: 1},
		{ID: registry.MobEffectRegeneration, Duration: 0},
		{ID: registry.MobEffectRegeneration, Duration: -2},
	}}
	sanitizePlayerRecord(&record)
	if len(record.Effects) != 1 {
		t.Fatalf("效果边界清洗结果 = %+v, want 仅 speed", record.Effects)
	}
	effect := record.Effects[0]
	if effect.ID != registry.MobEffectSpeed || effect.Duration != -1 || effect.Amplifier != 2 {
		t.Fatalf("清洗后的效果 = %+v, want speed/-1/2", effect)
	}

	var player session
	player.applyPlayerRecord(record)
	if level := player.effectLevel(registry.MobEffectSpeed); level != 3 {
		t.Fatalf("恢复后的 speed 等级 = %d, want 3", level)
	}
	player.stateMu.Lock()
	active := 0
	for _, instance := range player.effects {
		if instance.active {
			active++
		}
	}
	duration := player.effects[registry.MobEffectSpeed].duration
	player.stateMu.Unlock()
	if active != 1 || duration != -1 {
		t.Fatalf("恢复后的有效效果数/时长 = %d/%d, want 1/-1", active, duration)
	}
}

// TestF38StorageRecipeRecordBoundary 验证配方覆盖记录的名称去空白、转小写
// 并补全 minecraft: 命名空间，同名记录保留最后一条、空名丢弃；"*" 解锁
// 等于默认全解锁，删除该冗余记录而保留 "*" 加锁；输出按名称排序。
func TestF38StorageRecipeRecordBoundary(t *testing.T) {
	record := playerRecord{Recipes: []recipeOverrideRecord{
		{Name: "  MineCraft:Oak_Planks  ", Unlocked: true},
		{Name: "minecraft:oak_planks", Unlocked: false},
		{Name: "   "},
		{Name: "*", Unlocked: true},
		{Name: "*", Unlocked: false},
		{Name: "Stick", Unlocked: true},
	}}
	sanitizePlayerRecord(&record)
	want := []recipeOverrideRecord{
		{Name: "*", Unlocked: false},
		{Name: "minecraft:oak_planks", Unlocked: false},
		{Name: "minecraft:stick", Unlocked: true},
	}
	if len(record.Recipes) != len(want) {
		t.Fatalf("配方边界清洗结果 = %+v, want %+v", record.Recipes, want)
	}
	for i, expected := range want {
		if record.Recipes[i] != expected {
			t.Fatalf("配方第 %d 条 = %+v, want %+v", i, record.Recipes[i], expected)
		}
	}

	// 重复的通配符同样按“最后一条生效”：先加锁再解锁等于默认全解锁，
	// 不应保留任何覆盖记录。
	laterUnlocked := playerRecord{Recipes: []recipeOverrideRecord{
		{Name: "*", Unlocked: false},
		{Name: "*", Unlocked: true},
	}}
	sanitizePlayerRecord(&laterUnlocked)
	if len(laterUnlocked.Recipes) != 0 {
		t.Fatalf("通配符最后一条解锁时记录 = %+v, want 空", laterUnlocked.Recipes)
	}
}

// TestF38StorageAdvancementRecordBoundary 验证进度记录规范化 ID 与条件名、
// 合并同一进度的多条记录、丢弃空 ID/空条件；恢复路径按规范化后的 ID 找到
// 数据包中的进度并合并条件。
func TestF38StorageAdvancementRecordBoundary(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"progress/data/test/advancement/progress.json": advancementPersistenceJSON,
	})
	record := playerRecord{
		Dimension: "minecraft:overworld",
		Y:         64,
		Advancements: []advancementProgressRecord{
			{ID: "  TEST:Progress ", Criteria: []string{" a ", "a", "", "b"}},
			{ID: "test:progress", Criteria: []string{"b"}},
			{ID: "   ", Criteria: []string{"a"}},
		},
	}
	sanitizePlayerRecord(&record)
	if len(record.Advancements) != 1 {
		t.Fatalf("进度边界清洗结果 = %+v, want 仅 test:progress", record.Advancements)
	}
	entry := record.Advancements[0]
	if entry.ID != "test:progress" {
		t.Fatalf("进度 ID = %q, want test:progress", entry.ID)
	}
	if len(entry.Criteria) != 2 || entry.Criteria[0] != "a" || entry.Criteria[1] != "b" {
		t.Fatalf("进度条件 = %v, want [a b]", entry.Criteria)
	}

	player := &session{server: server}
	player.applyPlayerRecord(record)
	player.stateMu.Lock()
	progress := player.advancementProgress["test:progress"]
	entryCount := len(player.advancementProgress)
	aDone, bDone := progress["a"], progress["b"]
	player.stateMu.Unlock()
	if entryCount != 1 || !aDone || !bDone {
		t.Fatalf("恢复后的进度条目数/条件 = %d/%v, want 1/条件 a+b", entryCount, progress)
	}
}

// TestF38StorageStatsRecordBoundary 验证统计记录规范化类别与条目名、丢弃
// 非正数值与空名；同一 (类别, 条目) 的重复记录保留最后一条，避免恢复时
// 逐条累加把统计值算两次。
func TestF38StorageStatsRecordBoundary(t *testing.T) {
	record := playerRecord{Stats: []storedStat{
		{Category: "custom", Stat: "minecraft:walk_one_cm", Value: 5},
		{Category: " Custom ", Stat: " Minecraft:Walk_One_Cm ", Value: 9},
		{Category: "custom", Stat: "minecraft:deaths", Value: 0},
		{Category: "custom", Stat: "minecraft:jumps", Value: -2},
		{Category: "   ", Stat: "minecraft:stone", Value: 1},
		{Category: "mined", Stat: "minecraft:stone", Value: 3},
	}}
	sanitizePlayerRecord(&record)
	want := []storedStat{
		{Category: "custom", Stat: "minecraft:walk_one_cm", Value: 9},
		{Category: "mined", Stat: "minecraft:stone", Value: 3},
	}
	if len(record.Stats) != len(want) {
		t.Fatalf("统计边界清洗结果 = %+v, want %+v", record.Stats, want)
	}
	for i, expected := range want {
		if record.Stats[i] != expected {
			t.Fatalf("统计第 %d 条 = %+v, want %+v", i, record.Stats[i], expected)
		}
	}

	var player session
	player.restorePlayerStats(record.Stats)
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatWalkOneCm); got != 9 {
		t.Fatalf("恢复后的 walk_one_cm = %d, want 9（重复记录不应累加为 14）", got)
	}
}
