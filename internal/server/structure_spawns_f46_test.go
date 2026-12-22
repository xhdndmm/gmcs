//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestF46SpawnStructureSpawnSites 验证结构专属刷怪的识别与生成列表：下界要塞
// （下界砖）刷烈焰人/凋灵骷髅，海底神殿（海晶灯/暗海晶石）刷守卫者，且结构
// 生成列表只替换 MONSTER 类别。
func TestF46SpawnStructureSpawnSites(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "Struct")
	w := instance.testWorld()
	player := findSession(t, instance, "Struct")

	seaLantern, err := registry.BlockStateID(oceanMonumentSeaLanternName)
	if err != nil {
		t.Fatalf("取 %s 方块状态失败：%v", oceanMonumentSeaLanternName, err)
	}
	netherBricks, err := registry.BlockStateID(netherFortressBrickName)
	if err != nil {
		t.Fatalf("取 %s 方块状态失败：%v", netherFortressBrickName, err)
	}

	px, _, pz, _, _ := player.playerPosition()
	chunkX, chunkZ := int(math.Floor(px))>>4, int(math.Floor(pz))>>4
	monumentX, monumentZ := (chunkX<<4)+2, (chunkZ<<4)+2
	fortressX, fortressZ := ((chunkX+1)<<4)+2, (chunkZ<<4)+2
	if !w.SetBlock(monumentX, 90, monumentZ, seaLantern) {
		t.Fatal("放置海晶灯失败")
	}
	if !w.SetBlock(fortressX, 90, fortressZ, netherBricks) {
		t.Fatal("放置下界砖失败")
	}

	// 海底神殿：只在水下神殿特征方块所在的主世界区块识别。
	site, ok := instance.structureSpawnSiteAt(world.DimensionOverworld, chunkX, chunkZ)
	if !ok || site.name != oceanMonumentSpawnSite.name {
		t.Fatalf("主世界区块识别结果 = (%q, %v), want %q", site.name, ok, oceanMonumentSpawnSite.name)
	}
	if site.allowsCategory(mobCategoryCreature) {
		t.Fatal("结构生成列表不应替换被动动物类别")
	}
	if !site.allowsCategory(mobCategoryMonster) {
		t.Fatal("结构生成列表应替换怪物类别")
	}
	if again, ok := instance.structureSpawnSiteAt(world.DimensionOverworld, chunkX, chunkZ); !ok ||
		again.name != site.name {
		t.Fatalf("缓存命中后的识别结果 = (%q, %v), want %q", again.name, ok, site.name)
	}

	// 下界要塞：同一份方块数据换到下界维度才识别（维度过滤）。
	if got, ok := structureSpawnSiteInChunk(w, world.DimensionNether, chunkX, chunkZ); ok {
		t.Fatalf("主世界神殿区块在下界维度被识别成 %q", got.name)
	}
	fortress, ok := structureSpawnSiteInChunk(w, world.DimensionNether, chunkX+1, chunkZ)
	if !ok || fortress.name != netherFortressSpawnSite.name {
		t.Fatalf("下界区块识别结果 = (%q, %v), want %q", fortress.name, ok, netherFortressSpawnSite.name)
	}
	if got, ok := structureSpawnSiteInChunk(w, world.DimensionOverworld, chunkX+1, chunkZ); ok {
		t.Fatalf("下界要塞区块在主世界维度被识别成 %q", got.name)
	}
	// 不含特征方块的空区块不是结构刷怪点。
	if got, ok := structureSpawnSiteInChunk(w, world.DimensionOverworld, chunkX+2, chunkZ+2); ok {
		t.Fatalf("空区块被识别成结构 %q", got.name)
	}

	for _, kind := range []mobKind{mobBlaze, mobWitherSkeleton, mobGuardian} {
		if _, ok := instance.mobTypeIDs[kind]; !ok {
			t.Skipf("%s 未注册，跳过生成列表断言", mobKinds[kind].name)
		}
	}
	// 下界要塞生成列表按原版 spawn_overrides：烈焰人/僵尸猪灵/凋灵骷髅/
	// 骷髅/岩浆怪（权重 10/5/8/2/3）。
	allowed := map[mobKind]bool{
		mobBlaze: true, mobZombifiedPiglin: true, mobWitherSkeleton: true,
		mobSkeleton: true, mobMagmaCube: true,
	}
	seen := make(map[mobKind]bool)
	for attempt := 0; attempt < 512; attempt++ {
		kind, ok := instance.pickStructureSpawnKind(fortress)
		if !ok || !allowed[kind] {
			t.Fatalf("下界要塞生成列表返回 %q (ok=%v)", mobKinds[kind].name, ok)
		}
		seen[kind] = true
	}
	if !seen[mobBlaze] || !seen[mobWitherSkeleton] {
		t.Fatalf("下界要塞生成列表未覆盖烈焰人/凋灵骷髅: %v", seen)
	}
	if kind, ok := instance.pickStructureSpawnKind(oceanMonumentSpawnSite); !ok || kind != mobGuardian {
		t.Fatalf("海底神殿生成列表返回 %q (ok=%v), want %q", mobKinds[kind].name, ok, mobKinds[mobGuardian].name)
	}
}

// TestF46SpawnStructureMonumentSpawn 验证结构刷怪点的实际生成路径：海底神殿
// 刷怪点在水下生成守卫者，并且沿用原版怪物光照门槛。
func TestF46SpawnStructureMonumentSpawn(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "Monument")
	if _, ok := instance.mobTypeIDs[mobGuardian]; !ok {
		t.Skip("守卫者未注册")
	}
	w := instance.testWorld()
	player := findSession(t, instance, "Monument")
	water, err := registry.BlockStateID("minecraft:water")
	if err != nil {
		t.Fatalf("取水方块状态失败：%v", err)
	}

	px, _, pz, _, _ := player.playerPosition()
	x, z := int(math.Floor(px)), int(math.Floor(pz))
	// 造一个水面开放的水柱：41..46 为水，下方石台，上方清空，使列最高方块是水。
	for y := 30; y <= 40; y++ {
		if !w.SetBlock(x, y, z, world.StoneBlock) {
			t.Fatalf("放置石台失败（y=%d）", y)
		}
	}
	for y := 41; y <= 46; y++ {
		if !w.SetBlock(x, y, z, water) {
			t.Fatalf("放置水失败（y=%d）", y)
		}
	}
	// 清到世界顶层，保证“最高非空气方块”就是水（与地形高度无关）。
	for y := 47; y < world.WorldMinY+world.WorldHeight; y++ {
		if !w.SetBlock(x, y, z, world.AirBlock) {
			t.Fatalf("清空上方方块失败（y=%d）", y)
		}
	}
	// 怪物只在夜晚满足光照门槛（gmcs 的天光扣减见 skyDarken）。
	instance.worldAge.Store(worldNightStart)
	players := instance.playerSnapshot()

	spawned := false
	for attempt := 0; attempt < 60 && !spawned; attempt++ {
		counts := instance.countMobsForSpawn(world.DimensionOverworld)
		spawned = instance.spawnStructureMob(world.DimensionOverworld, w, oceanMonumentSpawnSite,
			x, 65, z, counts, players)
	}
	if !spawned {
		t.Fatal("海底神殿结构刷怪点没有在 60 次尝试内生成守卫者")
	}
	for _, m := range mobSnapshot(instance) {
		if m.Kind != mobGuardian {
			t.Fatalf("结构刷怪点生成了非结构生物 %q", mobKinds[m.Kind].name)
		}
		if m.Y != 45 {
			t.Fatalf("守卫者生成高度 = %v, want 45（水面下一格）", m.Y)
		}
	}
}
