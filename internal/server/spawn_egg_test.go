//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 刷怪蛋（*_spawn_egg）测试：物品名解析覆盖全部已实现生物、玩家右键方块
// 的生成位置与物品消耗，以及和平难度只阻止官方 Monster 类别生物。
//
// 参考原版 1.21.11 SpawnEggItem.useOn：被点击方块碰撞形状为空时在该方块内
// 生成，否则在点击面相邻格生成；生物脚部落在目标格底面中心。刷怪蛋的物品
// 名恒为 <entity_id>_spawn_egg，因此解析直接由 mobKinds 反查。

// spawnEggTestGroundY 是平坦测试世界里地面顶面的 Y（testGenerator）。
const spawnEggTestGroundY = 64

// newSpawnEggTestServer 返回已加入的玩家与服务器；自然生成关闭，避免测试
// 期间凭空出现其它生物干扰计数。
func newSpawnEggTestServer(t *testing.T, name string, difficulty config.Difficulty) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Difficulty = difficultyNameForTest(difficulty)
	instance, _ := joinServer(t, cfg, name)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	player := findSession(t, instance, name)
	setSessionWriter(player, &bytes.Buffer{})
	return instance, player
}

// difficultyNameForTest 把难度枚举转换回配置里的名称（配置按名称解析）。
func difficultyNameForTest(difficulty config.Difficulty) string {
	switch difficulty {
	case config.DifficultyPeaceful:
		return "peaceful"
	case config.DifficultyNormal:
		return "normal"
	case config.DifficultyHard:
		return "hard"
	default:
		return "easy"
	}
}

// TestSpawnEggMobKindParsing 验证生成蛋物品名解析到正确的生物种类，包含旧
// 发射器硬编码清单之外（且名称带下划线的）生物。
func TestSpawnEggMobKindParsing(t *testing.T) {
	cases := map[string]mobKind{
		"minecraft:zombie_spawn_egg":           mobZombie,
		"minecraft:chicken_spawn_egg":          mobChicken,
		"minecraft:cow_spawn_egg":              mobCow,
		"minecraft:sheep_spawn_egg":            mobSheep,
		"minecraft:wolf_spawn_egg":             mobWolf,
		"minecraft:parrot_spawn_egg":           mobParrot,
		"minecraft:mooshroom_spawn_egg":        mobMooshroom,
		"minecraft:tropical_fish_spawn_egg":    mobTropicalFish,
		"minecraft:zombie_villager_spawn_egg":  mobZombieVillager,
		"minecraft:trader_llama_spawn_egg":     mobTraderLlama,
		"minecraft:camel_husk_spawn_egg":       mobCamelHusk,
		"minecraft:happy_ghast_spawn_egg":      mobHappyGhast,
		"minecraft:copper_golem_spawn_egg":     mobCopperGolem,
		"minecraft:zombified_piglin_spawn_egg": mobZombifiedPiglin,
	}
	for name, want := range cases {
		kind, ok := spawnEggMobKind(name)
		if !ok {
			t.Errorf("%s 未解析出生物种类", name)
			continue
		}
		if kind != want {
			t.Errorf("%s → %s，want %s", name, mobKinds[kind].name, mobKinds[want].name)
			continue
		}
		if base := strings.TrimSuffix(strings.TrimPrefix(name, "minecraft:"), spawnEggItemSuffix); mobKinds[kind].name != "minecraft:"+base {
			t.Errorf("%s 解析到 %s，注册表名与物品名不一致", name, mobKinds[kind].name)
		}
	}
	// 非生成蛋物品与没有生物实现的生成蛋都不解析。
	for _, name := range []string{
		"minecraft:chicken",
		"minecraft:spawn_egg",
		"minecraft:ender_dragon_spawn_egg",
	} {
		if kind, ok := spawnEggMobKind(name); ok {
			t.Errorf("%s 不应解析为生物（得到 %s）", name, mobKinds[kind].name)
		}
	}
}

// TestSpawnEggItemsCoverAllImplementedMobs 验证物品注册表里每个 *_spawn_egg
// 都能解析到注册表名一致的生物（末影龙等未实现的生物除外），即覆盖 mobKinds
// 的全部已注册生物，而不是旧的 12 种硬编码清单。
func TestSpawnEggItemsCoverAllImplementedMobs(t *testing.T) {
	total, resolved := 0, 0
	unresolved := make([]string, 0, 1)
	for name := range registry.ItemIDs {
		if !strings.HasSuffix(name, spawnEggItemSuffix) {
			continue
		}
		total++
		kind, ok := spawnEggMobKind(name)
		if !ok {
			unresolved = append(unresolved, name)
			continue
		}
		resolved++
		base := strings.TrimSuffix(strings.TrimPrefix(name, "minecraft:"), spawnEggItemSuffix)
		if want := "minecraft:" + base; mobKinds[kind].name != want {
			t.Errorf("%s → %s，want %s", name, mobKinds[kind].name, want)
		}
	}
	if total < 80 {
		t.Fatalf("物品注册表中的生成蛋只有 %d 个，注册表数据异常", total)
	}
	// 1.21.11 的物品注册表只有末影龙生成蛋没有对应 mobKind；新增版本物品时
	// 该断言会提示补实现或更新例外清单。
	if len(unresolved) != 1 || unresolved[0] != "minecraft:ender_dragon_spawn_egg" {
		t.Fatalf("未解析的生成蛋 = %v，want [minecraft:ender_dragon_spawn_egg]", unresolved)
	}
	if resolved != total-1 {
		t.Fatalf("解析出生物种类的生成蛋 = %d/%d", resolved, total)
	}
}

// TestSpawnEggSpawnsMobAboveClickedBlock 验证右键方块顶面时生物生成在方块
// 上方（脚部 y = 方块 y+1、水平居中），且刷怪蛋不改变被点击方块。
func TestSpawnEggSpawnsMobAboveClickedBlock(t *testing.T) {
	for _, tc := range []struct {
		name string
		item string
		kind mobKind
	}{
		{"鸡", "minecraft:chicken_spawn_egg", mobChicken},
		{"狼", "minecraft:wolf_spawn_egg", mobWolf},
		{"鹦鹉", "minecraft:parrot_spawn_egg", mobParrot},
		{"牛", "minecraft:cow_spawn_egg", mobCow},
		{"羊", "minecraft:sheep_spawn_egg", mobSheep},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance, player := newSpawnEggTestServer(t, "EggUser", config.DifficultyEasy)
			w := instance.testWorld()
			const x, z = 48, 48
			if state := w.BlockAt(x, spawnEggTestGroundY, z); state == world.AirBlock {
				t.Fatalf("测试地面 (%d,%d,%d) 是空气", x, spawnEggTestGroundY, z)
			}
			useBlockForTest(t, instance, player, x, spawnEggTestGroundY, z, 1, tc.item)
			if got := countMobsOfKind(instance, tc.kind); got != 1 {
				t.Fatalf("%s 数量 = %d，want 1", mobKinds[tc.kind].name, got)
			}
			instance.entityMu.Lock()
			var got *mob
			for _, m := range instance.mobs {
				if m.Kind == tc.kind {
					got = m
					break
				}
			}
			instance.entityMu.Unlock()
			if got == nil {
				t.Fatalf("找不到刚生成的 %s", mobKinds[tc.kind].name)
			}
			if got.X != float64(x)+0.5 || got.Z != float64(z)+0.5 || got.Y != spawnEggTestGroundY+1 {
				t.Fatalf("%s 位置 = (%.2f,%.2f,%.2f)，want (%.2f,%d,%.2f)",
					mobKinds[tc.kind].name, got.X, got.Y, got.Z, float64(x)+0.5, spawnEggTestGroundY+1, float64(z)+0.5)
			}
		})
	}
}

// TestSpawnEggPeacefulSpawnsPassiveMobs 验证和平难度下被动/中立生物仍能正常
// 生成（问题 #60 的回归点：和平难度连鸡都无法生成）。
func TestSpawnEggPeacefulSpawnsPassiveMobs(t *testing.T) {
	for _, tc := range []struct {
		name string
		item string
		kind mobKind
	}{
		{"鸡", "minecraft:chicken_spawn_egg", mobChicken},
		{"狼", "minecraft:wolf_spawn_egg", mobWolf},
		{"鹦鹉", "minecraft:parrot_spawn_egg", mobParrot},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance, player := newSpawnEggTestServer(t, "PeacefulEgg", config.DifficultyPeaceful)
			if !instance.peaceful() {
				t.Fatalf("难度未设为和平")
			}
			const x, z = 48, 48
			useBlockForTest(t, instance, player, x, spawnEggTestGroundY, z, 1, tc.item)
			if got := countMobsOfKind(instance, tc.kind); got != 1 {
				t.Fatalf("和平难度下 %s 数量 = %d，want 1", mobKinds[tc.kind].name, got)
			}
		})
	}
}

// TestSpawnEggPeacefulBlocksMonsters 验证和平难度下官方 Monster 类别生物不生成、
// 也不消耗刷怪蛋；非和平难度下同一物品正常生成。
func TestSpawnEggPeacefulBlocksMonsters(t *testing.T) {
	for _, tc := range []struct {
		name string
		item string
		kind mobKind
	}{
		{"僵尸", "minecraft:zombie_spawn_egg", mobZombie},
		{"苦力怕", "minecraft:creeper_spawn_egg", mobCreeper},
		{"骷髅", "minecraft:skeleton_spawn_egg", mobSkeleton},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance, player := newSpawnEggTestServer(t, "PeacefulHostile", config.DifficultyPeaceful)
			if got := mobVanillaCategoryOf(tc.kind); got != vanillaMobMonster {
				t.Fatalf("%s 的官方类别 = %d，want 敌对", mobKinds[tc.kind].name, got)
			}
			const x, z = 48, 48
			useBlockForTest(t, instance, player, x, spawnEggTestGroundY, z, 1, tc.item)
			if got := countMobsOfKind(instance, tc.kind); got != 0 {
				t.Fatalf("和平难度下 %s 数量 = %d，want 0", mobKinds[tc.kind].name, got)
			}
			if got := player.inventory.Get(player.selectedHotbarSlot()); got.IsEmpty() {
				t.Fatalf("和平难度下刷怪蛋被消耗了：%+v", got)
			}
		})
	}
	instance, player := newSpawnEggTestServer(t, "EasyHostileEgg", config.DifficultyEasy)
	if instance.peaceful() {
		t.Fatalf("难度被误设为和平")
	}
	const x, z = 48, 48
	useBlockForTest(t, instance, player, x, spawnEggTestGroundY, z, 1, "minecraft:zombie_spawn_egg")
	if got := countMobsOfKind(instance, mobZombie); got != 1 {
		t.Fatalf("非和平难度下僵尸数量 = %d，want 1", got)
	}
}

// TestSpawnEggSurvivalConsumesCreativeKeeps 验证生存模式消耗 1 个刷怪蛋（最后
// 一个用完后槽位清空）、创造模式不消耗。
func TestSpawnEggSurvivalConsumesCreativeKeeps(t *testing.T) {
	instance, player := newSpawnEggTestServer(t, "EggSurvival", config.DifficultyEasy)
	if got := player.gameModeID(); got != uint8(config.GameModeSurvival) {
		t.Fatalf("默认游戏模式 = %d，want 生存", got)
	}
	const x, z = 48, 48
	useBlockForTest(t, instance, player, x, spawnEggTestGroundY, z, 1, "minecraft:chicken_spawn_egg")
	if got := countMobsOfKind(instance, mobChicken); got != 1 {
		t.Fatalf("生存模式鸡数量 = %d，want 1", got)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("生存模式使用刷怪蛋后槽位 = %+v，want 空", got)
	}

	instance, player = newSpawnEggTestServer(t, "EggCreative", config.DifficultyEasy)
	player.setGameMode(uint8(config.GameModeCreative))
	useBlockForTest(t, instance, player, x, spawnEggTestGroundY, z, 1, "minecraft:chicken_spawn_egg")
	if got := countMobsOfKind(instance, mobChicken); got != 1 {
		t.Fatalf("创造模式鸡数量 = %d，want 1", got)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != 1 {
		t.Fatalf("创造模式使用刷怪蛋后数量 = %d，want 1", got.Count)
	}
}

// TestSpawnEggNeedsFreeTargetCell 验证目标格有碰撞形状时不生成生物、不消耗
// 刷怪蛋（“确保有空间”）。
func TestSpawnEggNeedsFreeTargetCell(t *testing.T) {
	instance, player := newSpawnEggTestServer(t, "EggBlocked", config.DifficultyEasy)
	const x, z = 48, 48
	// 在目标格（点击方块的东侧相邻格）放一块石头：点东面时目标格在石头内部。
	placeBlockAt(t, instance, x, spawnEggTestGroundY, z, "minecraft:stone")
	placeBlockAt(t, instance, x+1, spawnEggTestGroundY, z, "minecraft:stone")
	useBlockForTest(t, instance, player, x, spawnEggTestGroundY, z, 5, "minecraft:chicken_spawn_egg")
	if got := countMobsOfKind(instance, mobChicken); got != 0 {
		t.Fatalf("目标格被占用时鸡数量 = %d，want 0", got)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != 1 {
		t.Fatalf("未生成时刷怪蛋数量 = %d，want 1", got.Count)
	}
}
