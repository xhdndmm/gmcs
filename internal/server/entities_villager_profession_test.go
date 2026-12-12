//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 村民职业与工作站测试（实现范围与近似见 merchant.go 的
// claimVillagerJobSite / releaseVillagerJobSite 注释）：
//   - 放置工作站方块时，8 格内最近的成年、存活、无业村民转职并记录坐标；
//   - 已就业、幼年、距离过远与异维度的村民不会被分配；
//   - 工作站方块被破坏后保留职业、清除坐标；
//   - 每个工作站职业的固定报价表互不相同；
//   - 职业与工作站坐标随 entities.json 持久化，旧存档缺省为无业。

// newVillagerProfessionTestServer 启动服务端（无网络）并返回实例。
func newVillagerProfessionTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { instance.closeWorlds() })
	return instance
}

// mobByKind 返回指定种类的全部生物快照（调用方不持有 entityMu）。
func mobByKind(instance *Server, kind mobKind) []*mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var result []*mob
	for _, m := range instance.mobs {
		if m.Kind == kind {
			result = append(result, m)
		}
	}
	return result
}

// TestJobSiteProfessionMapping 验证工作站方块名与职业的对应关系。
func TestJobSiteProfessionMapping(t *testing.T) {
	want := map[string]uint8{
		"minecraft:composter":         villagerProfessionFarmer,
		"minecraft:barrel":            villagerProfessionFisherman,
		"minecraft:loom":              villagerProfessionShepherd,
		"minecraft:fletching_table":   villagerProfessionFletcher,
		"minecraft:lectern":           villagerProfessionLibrarian,
		"minecraft:cartography_table": villagerProfessionCartographer,
		"minecraft:brewing_stand":     villagerProfessionCleric,
		"minecraft:blast_furnace":     villagerProfessionArmorer,
		"minecraft:smithing_table":    villagerProfessionToolsmith,
		"minecraft:grindstone":        villagerProfessionWeaponsmith,
		"minecraft:smoker":            villagerProfessionButcher,
		"minecraft:cauldron":          villagerProfessionLeatherworker,
		"minecraft:stonecutter":       villagerProfessionStoneMason,
	}
	if len(jobSiteProfessions) != len(want) {
		t.Fatalf("job site block count = %d, want %d", len(jobSiteProfessions), len(want))
	}
	for blockName, profession := range want {
		got, ok := jobSiteProfession(blockName)
		if !ok || got != profession {
			t.Fatalf("jobSiteProfession(%q) = %d, %v; want %d, true", blockName, got, ok, profession)
		}
	}
	if _, ok := jobSiteProfession("minecraft:stone"); ok {
		t.Fatal("minecraft:stone 不是工作站方块")
	}
}

// TestVillagerJobSiteAssignmentPicksNearestUnemployedAdult 验证认领只考虑
// 同维度 8 格内的成年失业村民，并选择最近的一只。
func TestVillagerJobSiteAssignmentPicksNearestUnemployedAdult(t *testing.T) {
	instance := newVillagerProfessionTestServer(t)
	dim := world.DimensionOverworld
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(dim)

	employed := instance.addMob(dim, mobVillager, spawnX+1, spawnY, spawnZ)
	baby := instance.addBabyMob(dim, mobVillager, spawnX+2, spawnY, spawnZ)
	near := instance.addMob(dim, mobVillager, spawnX+3, spawnY, spawnZ)
	far := instance.addMob(dim, mobVillager, spawnX+12, spawnY, spawnZ)

	// 异维度村民：直接插入实体表，避免依赖下界世界的初始化。
	otherDim := &mob{
		ID: instance.entityIDs.Add(1), Kind: mobVillager,
		Dim: world.DimensionNether, X: spawnX + 1, Y: spawnY, Z: spawnZ, Health: 20,
	}
	instance.entityMu.Lock()
	instance.mobs[otherDim.ID] = otherDim
	employed.Profession = villagerProfessionFarmer
	employed.JobSite = [3]int{int(spawnX) + 1, int(spawnY), int(spawnZ)}
	employed.HasJobSite = true
	employed.Baby = false
	near.Baby = false
	far.Baby = false
	instance.entityMu.Unlock()

	blockX, blockY, blockZ := int(spawnX), int(spawnY), int(spawnZ)
	instance.claimVillagerJobSite(dim, blockX, blockY, blockZ, "minecraft:lectern")

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if near.Profession != villagerProfessionLibrarian || !near.HasJobSite {
		t.Fatalf("最近的失业村民 = profession %d, hasJobSite %v; want librarian, true",
			near.Profession, near.HasJobSite)
	}
	if near.JobSite != [3]int{blockX, blockY, blockZ} {
		t.Fatalf("近处村民 JobSite = %v, want %v", near.JobSite, [3]int{blockX, blockY, blockZ})
	}
	if employed.Profession != villagerProfessionFarmer {
		t.Fatalf("已就业村民 profession = %d, want farmer", employed.Profession)
	}
	if employed.JobSite != [3]int{int(spawnX) + 1, int(spawnY), int(spawnZ)} {
		t.Fatalf("已就业村民 JobSite 被改写: %v", employed.JobSite)
	}
	for name, m := range map[string]*mob{"baby": baby, "far": far, "other dimension": otherDim} {
		if m.Profession != villagerProfessionUnemployed || m.HasJobSite {
			t.Fatalf("%s villager = profession %d, hasJobSite %v; want unemployed, false",
				name, m.Profession, m.HasJobSite)
		}
	}
}

// TestVillagerJobSiteLostWhenBlockBroken 验证工作站方块被破坏后村民保留
// 职业、丢失工作站坐标。
func TestVillagerJobSiteLostWhenBlockBroken(t *testing.T) {
	instance := newVillagerProfessionTestServer(t)
	dim := world.DimensionOverworld
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(dim)
	x, y, z := int(spawnX)+4, int(spawnY), int(spawnZ)+4
	villager := instance.addMob(dim, mobVillager, spawnX+4.5, spawnY, spawnZ+4.5)
	instance.entityMu.Lock()
	villager.Baby = false
	instance.entityMu.Unlock()

	instance.claimVillagerJobSite(dim, x, y, z, "minecraft:grindstone")
	instance.entityMu.Lock()
	if villager.Profession != villagerProfessionWeaponsmith || !villager.HasJobSite {
		instance.entityMu.Unlock()
		t.Fatalf("认领研磨石后 = profession %d, hasJobSite %v; want weaponsmith, true",
			villager.Profession, villager.HasJobSite)
	}
	instance.entityMu.Unlock()

	w := instance.testWorld()
	state, ok := registry.BlockStateIDs["minecraft:grindstone"]
	if !ok {
		t.Fatal("minecraft:grindstone 的方块状态缺失")
	}
	if !w.SetBlock(x, y, z, state) {
		t.Fatal("放置研磨石失败")
	}
	if !instance.removeBlockAndBroadcast(dim, w, x, y, z, state) {
		t.Fatal("移除研磨石失败")
	}

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if villager.Profession != villagerProfessionWeaponsmith {
		t.Fatalf("工作站被破坏后 profession = %d, want weaponsmith", villager.Profession)
	}
	if villager.HasJobSite || villager.JobSite != [3]int{} {
		t.Fatalf("工作站被破坏后 hasJobSite = %v, JobSite = %v; want false, [0 0 0]",
			villager.HasJobSite, villager.JobSite)
	}
}

// merchantOffersSignature 把报价表编码为可比较的字符串（物品 ID + 数量）。
func merchantOffersSignature(offers []merchantOffer) string {
	var builder strings.Builder
	for _, offer := range offers {
		fmt.Fprintf(&builder, "%d:%d>%d:%d;", offer.Buy.ItemID, offer.Buy.Count,
			offer.Sell.ItemID, offer.Sell.Count)
	}
	return builder.String()
}

// TestVillagerProfessionOffersDiffer 验证每个工作站职业都有 2 条以上有效
// 报价，且报价表互不相同；无业村民保持默认表，流浪商人保持自己的表。
func TestVillagerProfessionOffersDiffer(t *testing.T) {
	professions := []uint8{
		villagerProfessionFarmer,
		villagerProfessionFisherman,
		villagerProfessionShepherd,
		villagerProfessionFletcher,
		villagerProfessionLibrarian,
		villagerProfessionCartographer,
		villagerProfessionCleric,
		villagerProfessionArmorer,
		villagerProfessionWeaponsmith,
		villagerProfessionToolsmith,
		villagerProfessionButcher,
		villagerProfessionLeatherworker,
		villagerProfessionStoneMason,
	}
	seen := make(map[string]uint8, len(professions))
	for _, profession := range professions {
		offers := generateMerchantOffers(mobVillager, profession)
		if len(offers) < 2 {
			t.Fatalf("profession %d offers = %d, want >= 2", profession, len(offers))
		}
		for i, offer := range offers {
			if offer.Buy.IsEmpty() || offer.Sell.IsEmpty() || offer.MaxUses <= 0 {
				t.Fatalf("profession %d offer %d invalid: %+v", profession, i, offer)
			}
		}
		signature := merchantOffersSignature(offers)
		if other, ok := seen[signature]; ok {
			t.Fatalf("profession %d 与 %d 的报价表相同: %s", profession, other, signature)
		}
		seen[signature] = profession
	}

	stick, err := item.FromName("minecraft:stick", 24)
	if err != nil {
		t.Fatal(err)
	}
	defaultOffers := generateMerchantOffers(mobVillager, villagerProfessionUnemployed)
	if len(defaultOffers) != 3 || defaultOffers[0].Buy.ItemID != stick.ItemID ||
		defaultOffers[0].Buy.Count != 24 {
		t.Fatalf("无业村民默认报价 = %+v, want 24 sticks -> emerald 开头", defaultOffers)
	}
	nitwitOffers := generateMerchantOffers(mobVillager, villagerProfessionNitwit)
	if merchantOffersSignature(nitwitOffers) != merchantOffersSignature(defaultOffers) {
		t.Fatal("傻瓜村民应沿用无业兜底报价（原版傻瓜无交易，见已知差异）")
	}

	waterBucket, err := item.FromName("minecraft:water_bucket", 1)
	if err != nil {
		t.Fatal(err)
	}
	traderOffers := generateMerchantOffers(mobWanderingTrader, villagerProfessionFarmer)
	if len(traderOffers) != 9 || traderOffers[0].Buy.ItemID != waterBucket.ItemID {
		t.Fatalf("流浪商人报价 = %+v, want 9 条且 water bucket 开头", traderOffers)
	}
}

// TestVillagerProfessionPersists 验证职业与工作站坐标随 entities.json
// 往返，缺省字段恢复为无业/无工作站，并按职业补齐报价。
func TestVillagerProfessionPersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	spawnX, spawnY, spawnZ := first.spawnPositionFor(world.DimensionOverworld)
	employed := first.addMob(world.DimensionOverworld, mobVillager, spawnX+2, spawnY, spawnZ)
	plain := first.addMob(world.DimensionOverworld, mobVillager, spawnX+4, spawnY, spawnZ)
	jobSite := [3]int{int(spawnX) + 6, int(spawnY), int(spawnZ)}
	first.entityMu.Lock()
	employed.Profession = villagerProfessionLibrarian
	employed.JobSite = jobSite
	employed.HasJobSite = true
	// 清空报价：载入时应按恢复后的职业重新生成。
	employed.TradeOffers = nil
	plain.TradeOffers = nil
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	restored := mobByKind(second, mobVillager)
	if len(restored) != 2 {
		t.Fatalf("restored villagers = %d, want 2", len(restored))
	}
	var librarian, unemployed *mob
	for _, m := range restored {
		if m.Profession == villagerProfessionLibrarian {
			librarian = m
		} else {
			unemployed = m
		}
	}
	if librarian == nil {
		t.Fatal("存档没有恢复职业为 librarian 的村民")
	}
	if !librarian.HasJobSite || librarian.JobSite != jobSite {
		t.Fatalf("恢复的 JobSite = %v, %v; want %v, true", librarian.JobSite, librarian.HasJobSite, jobSite)
	}
	if unemployed == nil {
		t.Fatal("存档没有恢复无业村民")
	}
	if unemployed.HasJobSite || unemployed.JobSite != [3]int{} {
		t.Fatalf("旧字段缺省的无业村民 = hasJobSite %v, JobSite %v; want false, [0 0 0]",
			unemployed.HasJobSite, unemployed.JobSite)
	}
	paper, err := item.FromName("minecraft:paper", 24)
	if err != nil {
		t.Fatal(err)
	}
	if len(librarian.TradeOffers) == 0 || librarian.TradeOffers[0].Buy.ItemID != paper.ItemID {
		t.Fatalf("恢复后的图书管理员报价 = %+v, want paper 开头", librarian.TradeOffers)
	}
}
