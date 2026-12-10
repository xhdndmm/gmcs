//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// newZombieCureFixture 建立一台测试服务器、一名玩家与一只指定种类的生物；
// 生物生成在玩家的实体交互距离内。
func newZombieCureFixture(t *testing.T, name string, kind mobKind) (*Server, *session, *mob) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, name)
	player := activeSession(t, instance, name)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	target := instance.addMob(world.DimensionOverworld, kind, x+2, y, z)
	if target == nil {
		t.Fatal("测试生物生成失败")
	}
	return instance, player, target
}

// holdItem 把指定物品放到玩家主手槽位并返回该槽位。
func holdItem(t *testing.T, player *session, name string, count int32) int {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatalf("构造物品 %s 失败: %v", name, err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, stack)
	return slot
}

// cureInteract 模拟玩家右键目标生物。
func cureInteract(instance *Server, player *session, target *mob) {
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: target.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
}

// TestZombieVillagerCureStartsWithWeaknessAndGoldenApple 验证带虚弱效果的
// 僵尸村民被喂普通金苹果后开始 3600–5999 tick 的治愈倒计时并消耗一个苹果，
// 且治愈期间再次右键不会重置倒计时或继续消耗金苹果。
func TestZombieVillagerCureStartsWithWeaknessAndGoldenApple(t *testing.T) {
	instance, player, target := newZombieCureFixture(t, "Curer", mobZombieVillager)
	applyMobEffectInstance(&target.Effects, registry.MobEffectWeakness, 20*600, 0)
	slot := holdItem(t, player, "minecraft:golden_apple", 2)

	cureInteract(instance, player, target)

	// 原版 ZombieVillager.startConverting 用 nextInt(2400) + 3600 tick。
	upper := mobZombieVillagerCureMinTicks + mobZombieVillagerCureSpanTicks
	if target.CureTicks < mobZombieVillagerCureMinTicks || target.CureTicks >= upper {
		t.Fatalf("治愈倒计时 = %d，want [%d, %d)", target.CureTicks, mobZombieVillagerCureMinTicks, upper)
	}
	if got := player.inventory.Get(slot); got.Count != 1 {
		t.Fatalf("治愈开始后金苹果数量 = %d，want 1", got.Count)
	}

	// 已在治愈中的僵尸村民不再接受第二次金苹果。
	started := target.CureTicks
	cureInteract(instance, player, target)
	if target.CureTicks != started {
		t.Fatalf("重复交互后倒计时 = %d，want %d", target.CureTicks, started)
	}
	if got := player.inventory.Get(slot); got.Count != 1 {
		t.Fatalf("重复交互后金苹果数量 = %d，want 1", got.Count)
	}
}

// TestZombieVillagerCureRequiresWeakness 验证没有虚弱效果时金苹果不会触发治愈。
func TestZombieVillagerCureRequiresWeakness(t *testing.T) {
	instance, player, target := newZombieCureFixture(t, "NoWeakness", mobZombieVillager)
	slot := holdItem(t, player, "minecraft:golden_apple", 2)

	cureInteract(instance, player, target)

	if target.CureTicks != 0 {
		t.Fatalf("缺少虚弱效果时倒计时 = %d，want 0", target.CureTicks)
	}
	if got := player.inventory.Get(slot); got.Count != 2 {
		t.Fatalf("缺少虚弱效果时金苹果数量 = %d，want 2", got.Count)
	}
}

// TestZombieVillagerCureIgnoresEnchantedGoldenApple 验证附魔金苹果不能治愈
// 僵尸村民（原版只认普通金苹果）。
func TestZombieVillagerCureIgnoresEnchantedGoldenApple(t *testing.T) {
	instance, player, target := newZombieCureFixture(t, "Enchanted", mobZombieVillager)
	applyMobEffectInstance(&target.Effects, registry.MobEffectWeakness, 20*600, 0)
	slot := holdItem(t, player, "minecraft:enchanted_golden_apple", 1)

	cureInteract(instance, player, target)

	if target.CureTicks != 0 {
		t.Fatalf("附魔金苹果触发治愈，倒计时 = %d", target.CureTicks)
	}
	if got := player.inventory.Get(slot); got.Count != 1 {
		t.Fatalf("附魔金苹果数量 = %d，want 1", got.Count)
	}
}

// TestZombieCureIgnoresPlainZombie 验证普通僵尸即使带虚弱效果也不会被金苹果治愈。
func TestZombieCureIgnoresPlainZombie(t *testing.T) {
	instance, player, target := newZombieCureFixture(t, "PlainZombie", mobZombie)
	applyMobEffectInstance(&target.Effects, registry.MobEffectWeakness, 20*600, 0)
	slot := holdItem(t, player, "minecraft:golden_apple", 2)

	cureInteract(instance, player, target)

	if target.CureTicks != 0 || target.Kind != mobZombie {
		t.Fatalf("普通僵尸被治愈：倒计时 = %d，种类 = %d", target.CureTicks, target.Kind)
	}
	if got := player.inventory.Get(slot); got.Count != 2 {
		t.Fatalf("普通僵尸消耗金苹果，剩余 %d，want 2", got.Count)
	}
}

// TestZombieVillagerCureCountdownDecrementsPerTick 验证治愈倒计时每 tick 递减
// 1，且归零前仍是僵尸村民。
func TestZombieVillagerCureCountdownDecrementsPerTick(t *testing.T) {
	instance, player, target := newZombieCureFixture(t, "Ticker", mobZombieVillager)
	applyMobEffectInstance(&target.Effects, registry.MobEffectWeakness, 20*600, 0)
	holdItem(t, player, "minecraft:golden_apple", 1)

	cureInteract(instance, player, target)
	started := target.CureTicks
	if started <= 2 {
		t.Fatalf("治愈倒计时 = %d，want > 2", started)
	}

	for tick := 1; tick <= 2; tick++ {
		instance.tickMobs([]*session{player})
		if want := started - tick; target.CureTicks != want {
			t.Fatalf("第 %d tick 后倒计时 = %d，want %d", tick, target.CureTicks, want)
		}
	}

	instance.entityMu.Lock()
	_, alive := instance.mobs[target.ID]
	instance.entityMu.Unlock()
	if !alive || target.Kind != mobZombieVillager {
		t.Fatalf("倒计时未结束时僵尸村民已被替换：alive=%v kind=%d", alive, target.Kind)
	}
}

// TestZombieVillagerCureConvertsToVillagerKeepingTrades 验证倒计时归零后僵尸
// 村民被替换为同位置的村民，并沿用交易报价、交易经验与交易等级。
func TestZombieVillagerCureConvertsToVillagerKeepingTrades(t *testing.T) {
	instance, player, target := newZombieCureFixture(t, "Converter", mobZombieVillager)
	applyMobEffectInstance(&target.Effects, registry.MobEffectWeakness, 20*600, 0)
	holdItem(t, player, "minecraft:golden_apple", 1)
	cureInteract(instance, player, target)

	instance.entityMu.Lock()
	target.TradeOffers = generateMerchantOffers(mobVillager, villagerProfessionUnemployed)
	target.TradeXP = 7
	target.TradeLevel = 2
	wantOffers := len(target.TradeOffers)
	target.CureTicks = 1
	x, z := target.X, target.Z
	instance.entityMu.Unlock()
	if wantOffers == 0 {
		t.Fatal("测试需要非空的村民报价表")
	}

	instance.tickMobs([]*session{player})

	instance.entityMu.Lock()
	_, stillZombie := instance.mobs[target.ID]
	var villager *mob
	for _, m := range instance.mobs {
		if m.Kind == mobVillager {
			villager = m
		}
	}
	instance.entityMu.Unlock()
	if stillZombie {
		t.Fatal("治愈完成后旧僵尸村民仍然存在")
	}
	if villager == nil {
		t.Fatal("治愈完成后没有生成村民")
	}
	if math.Abs(villager.X-x) > 0.01 || math.Abs(villager.Z-z) > 0.01 {
		t.Fatalf("村民位置 = (%.2f, %.2f)，want (%.2f, %.2f)", villager.X, villager.Z, x, z)
	}
	if len(villager.TradeOffers) != wantOffers || villager.TradeXP != 7 || villager.TradeLevel != 2 {
		t.Fatalf("村民交易状态 = %d 个报价/xp %d/等级 %d，want %d/xp 7/等级 2",
			len(villager.TradeOffers), villager.TradeXP, villager.TradeLevel, wantOffers)
	}
}

// TestZombieVillagerCureKeepsBabyAge 验证幼年僵尸村民治愈后仍是幼年村民。
func TestZombieVillagerCureKeepsBabyAge(t *testing.T) {
	instance, player, target := newZombieCureFixture(t, "BabyCurer", mobZombieVillager)
	applyMobEffectInstance(&target.Effects, registry.MobEffectWeakness, 20*600, 0)
	holdItem(t, player, "minecraft:golden_apple", 1)
	cureInteract(instance, player, target)

	instance.entityMu.Lock()
	target.Baby = true
	target.AgeTicks = mobBabyGrowTicks
	target.CureTicks = 1
	instance.entityMu.Unlock()

	instance.tickMobs([]*session{player})

	instance.entityMu.Lock()
	var villager *mob
	for _, m := range instance.mobs {
		if m.Kind == mobVillager {
			villager = m
		}
	}
	instance.entityMu.Unlock()
	if villager == nil {
		t.Fatal("治愈完成后没有生成村民")
	}
	if !villager.Baby || villager.AgeTicks <= 0 {
		t.Fatalf("幼年僵尸村民治愈后 = 幼年 %v/剩余成长 %d，want 幼年且继续成长",
			villager.Baby, villager.AgeTicks)
	}
}

// TestZombieVillagerCureSuppressesDespawn 验证正在治愈的僵尸村民不按距离
// 反弃用（否则玩家走远会丢掉 3–5 分钟的转化结果）。
func TestZombieVillagerCureSuppressesDespawn(t *testing.T) {
	instance, _, target := newZombieCureFixture(t, "Despawn", mobZombieVillager)
	if !mobRemoveWhenFarAway(target) {
		t.Fatal("未在治愈的僵尸村民应该可以反弃用")
	}
	instance.entityMu.Lock()
	target.CureTicks = 100
	instance.entityMu.Unlock()
	if mobRemoveWhenFarAway(target) {
		t.Fatal("正在治愈的僵尸村民不应反弃用")
	}
}

// TestZombieVillagerCureSavesVillager 验证转化后的村民以 minecraft:villager
// 写入 entities.json 并保留交易报价（重启后仍是村民而不是僵尸村民）。
func TestZombieVillagerCureSavesVillager(t *testing.T) {
	instance, player, target := newZombieCureFixture(t, "Saver", mobZombieVillager)
	applyMobEffectInstance(&target.Effects, registry.MobEffectWeakness, 20*600, 0)
	holdItem(t, player, "minecraft:golden_apple", 1)
	cureInteract(instance, player, target)

	instance.entityMu.Lock()
	target.TradeOffers = generateMerchantOffers(mobVillager, villagerProfessionUnemployed)
	target.CureTicks = 1
	instance.entityMu.Unlock()

	instance.tickMobs([]*session{player})

	if err := instance.saveEntities(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(instance.entityFilePath(world.DimensionOverworld))
	if err != nil {
		t.Fatalf("读取实体存档失败: %v", err)
	}
	var saved entityFile
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("解析实体存档失败: %v", err)
	}
	var villager *mobRecord
	for i := range saved.Mobs {
		if saved.Mobs[i].Type == "minecraft:villager" {
			villager = &saved.Mobs[i]
		}
		if saved.Mobs[i].Type == "minecraft:zombie_villager" {
			t.Fatal("治愈完成后存档仍记录僵尸村民")
		}
	}
	if villager == nil {
		t.Fatal("存档里没有记录转化后的村民")
	}
	if len(villager.Trades) == 0 {
		t.Fatal("村民存档缺少交易报价")
	}
}
