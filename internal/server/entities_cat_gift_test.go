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

// giftCounts 返回当前掉落物中属于猫礼物表的物品数量（按物品名）。
// 礼物表之外的掉落物不统计。
func giftCounts(t *testing.T, instance *Server) map[string]int {
	t.Helper()
	ids := make(map[int32]string, len(catGiftTable))
	for _, entry := range catGiftTable {
		id, err := registry.ItemID(entry.item)
		if err != nil {
			t.Fatalf("礼物表物品 %s 不存在: %v", entry.item, err)
		}
		ids[id] = entry.item
	}
	counts := map[string]int{}
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, entity := range instance.items {
		if name, ok := ids[entity.Stack.ItemID]; ok {
			counts[name] += int(entity.Stack.Count)
		}
	}
	return counts
}

// giftTotal 返回统计到的礼物物品总数。
func giftTotal(counts map[string]int) int {
	total := 0
	for _, count := range counts {
		total += count
	}
	return total
}

// spawnGiftTestCat 在主人旁 1 格生成一只成年猫；tamed 决定是否已驯服。
func spawnGiftTestCat(t *testing.T, instance *Server, player *session, tamed bool) *mob {
	t.Helper()
	px, py, pz, _, _ := player.playerPosition()
	cat := instance.addMob(world.DimensionOverworld, mobCat, px+1, py, pz)
	if cat == nil {
		t.Fatal("生成猫失败")
	}
	instance.entityMu.Lock()
	cat.Baby = false
	cat.Tamed = tamed
	if tamed {
		cat.Owner = player.name
	}
	instance.entityMu.Unlock()
	return cat
}

// setCatGiftTicks 设置猫的礼物计时（读写在 entityMu 内）。
func setCatGiftTicks(instance *Server, cat *mob, ticks int) {
	instance.entityMu.Lock()
	cat.CatGiftTicks = ticks
	instance.entityMu.Unlock()
}

// catGiftTicks 读取猫的礼物计时（读写在 entityMu 内）。
func catGiftTicks(instance *Server, cat *mob) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return cat.CatGiftTicks
}

// TestCatGiftRequiresFullDay 验证已驯服猫要累计一个游戏日（24000 tick）才
// 送出一次礼物，送出后计时清零重新开始。
func TestCatGiftRequiresFullDay(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "GiftOwner")
	player := activeSession(t, instance, "GiftOwner")
	cat := spawnGiftTestCat(t, instance, player, true)
	setCatGiftTicks(instance, cat, mobCatGiftIntervalTicks-2)

	instance.tickMobs([]*session{player})
	if counts := giftCounts(t, instance); giftTotal(counts) != 0 {
		t.Fatalf("未满一个游戏日就送出礼物: %v", counts)
	}
	if ticks := catGiftTicks(instance, cat); ticks != mobCatGiftIntervalTicks-1 {
		t.Fatalf("礼物计时 = %d, want %d", ticks, mobCatGiftIntervalTicks-1)
	}

	instance.tickMobs([]*session{player})
	counts := giftCounts(t, instance)
	if giftTotal(counts) != 1 {
		t.Fatalf("满一个游戏日后的礼物数量 = %v, want 1 件", counts)
	}
	if ticks := catGiftTicks(instance, cat); ticks != 0 {
		t.Fatalf("送礼后计时 = %d, want 0", ticks)
	}
}

// TestCatGiftSkipsUntamedCats 验证未驯服的猫既不送礼也不推进礼物计时。
func TestCatGiftSkipsUntamedCats(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "WildCatOwner")
	player := activeSession(t, instance, "WildCatOwner")
	cat := spawnGiftTestCat(t, instance, player, false)
	setCatGiftTicks(instance, cat, mobCatGiftIntervalTicks-1)

	instance.tickMobs([]*session{player})
	if counts := giftCounts(t, instance); giftTotal(counts) != 0 {
		t.Fatalf("未驯服的猫送出了礼物: %v", counts)
	}
	if ticks := catGiftTicks(instance, cat); ticks != mobCatGiftIntervalTicks-1 {
		t.Fatalf("未驯服猫的礼物计时被推进到 %d", ticks)
	}
}

// TestCatGiftWaitsForOwnerInRange 验证主人不在范围内时礼物保留（计时停在上
// 限等待），主人走近后立即送出。
func TestCatGiftWaitsForOwnerInRange(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "FarGiftOwner")
	player := activeSession(t, instance, "FarGiftOwner")
	px, py, pz, _, _ := player.playerPosition()
	// 20 格：仍在生物模拟距离（≥32 格）内会被 tick，但超出送礼主人范围。
	cat := instance.addMob(world.DimensionOverworld, mobCat, px+mobCatGiftOwnerRange+4, py, pz)
	if cat == nil {
		t.Fatal("生成猫失败")
	}
	instance.entityMu.Lock()
	cat.Tamed = true
	cat.Owner = player.name
	cat.Baby = false
	cat.CatGiftTicks = mobCatGiftIntervalTicks - 1
	instance.entityMu.Unlock()

	instance.tickMobs([]*session{player})
	if counts := giftCounts(t, instance); giftTotal(counts) != 0 {
		t.Fatalf("主人超出范围仍送出了礼物: %v", counts)
	}
	if ticks := catGiftTicks(instance, cat); ticks != mobCatGiftIntervalTicks {
		t.Fatalf("主人不在范围时计时 = %d, want 停在 %d", ticks, mobCatGiftIntervalTicks)
	}

	// 主人走到猫旁：礼物在下一次 tick 送出。
	player.setPlayerPosition(cat.X+1, cat.Y, cat.Z, 0, 0)
	instance.tickMobs([]*session{player})
	counts := giftCounts(t, instance)
	if giftTotal(counts) != 1 {
		t.Fatalf("主人回到范围内后的礼物数量 = %v, want 1 件", counts)
	}
}

// TestCatGiftReadyConditions 验证送礼判定：种类、驯服、成年、坐姿、主人
// 存在与主人距离（含边界）。
func TestCatGiftReadyConditions(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "GiftJudge")
	player := activeSession(t, instance, "GiftJudge")
	px, py, pz, _, _ := player.playerPosition()

	at := func(dx float64) *mob {
		return &mob{Kind: mobCat, Tamed: true, X: px + dx, Y: py, Z: pz}
	}
	cases := []struct {
		name  string
		cat   *mob
		owner *session
		want  bool
	}{
		{name: "主人身旁", cat: at(2), owner: player, want: true},
		{name: "范围边界", cat: at(mobCatGiftOwnerRange), owner: player, want: true},
		{name: "超出范围", cat: at(mobCatGiftOwnerRange + 0.01), owner: player, want: false},
		{name: "主人未知", cat: at(2), owner: nil, want: false},
		{name: "未驯服", cat: &mob{Kind: mobCat, X: px + 2, Y: py, Z: pz}, owner: player, want: false},
		{name: "幼年", cat: &mob{Kind: mobCat, Tamed: true, Baby: true, X: px + 2, Y: py, Z: pz}, owner: player, want: false},
		{name: "坐下", cat: &mob{Kind: mobCat, Tamed: true, Sitting: true, X: px + 2, Y: py, Z: pz}, owner: player, want: false},
		{name: "豹猫", cat: &mob{Kind: mobOcelot, Tamed: true, X: px + 2, Y: py, Z: pz}, owner: player, want: false},
	}
	for _, tc := range cases {
		if got := catGiftReady(tc.cat, tc.owner); got != tc.want {
			t.Fatalf("%s: catGiftReady = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestCatGiftTable 验证礼物表内容、权重总和与注册表可解析性。
// 表内容按原版 gameplay/cat_morning_gift（单次抽取、总权重 44）。
func TestCatGiftTable(t *testing.T) {
	want := [...]catGiftEntry{
		{item: "minecraft:rabbit_hide", weight: 10},
		{item: "minecraft:rabbit_foot", weight: 2},
		{item: "minecraft:chicken", weight: 10},
		{item: "minecraft:phantom_membrane", weight: 2},
		{item: "minecraft:string", weight: 10},
		{item: "minecraft:rotten_flesh", weight: 10},
	}
	if len(catGiftTable) != len(want) {
		t.Fatalf("礼物表条目数 = %d, want %d", len(catGiftTable), len(want))
	}
	for i := range want {
		if catGiftTable[i] != want[i] {
			t.Fatalf("礼物表第 %d 条 = %+v, want %+v", i, catGiftTable[i], want[i])
		}
		if _, err := registry.ItemID(catGiftTable[i].item); err != nil {
			t.Fatalf("礼物表物品 %s 不存在: %v", catGiftTable[i].item, err)
		}
	}
	if total := catGiftTableTotalWeight(); total != 44 {
		t.Fatalf("礼物表总权重 = %d, want 44", total)
	}
}

// TestCatGiftItemRollsTable 验证掷礼物只在表内取值，且高权重条目出现得比
// 低权重条目多（权重生效）。
func TestCatGiftItemRollsTable(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "GiftRoller")

	valid := make(map[string]bool, len(catGiftTable))
	for _, entry := range catGiftTable {
		valid[entry.item] = true
	}
	const rolls = 2000
	counts := map[string]int{}
	for i := 0; i < rolls; i++ {
		item := instance.catGiftItem()
		if !valid[item] {
			t.Fatalf("掷出礼物表之外的物品 %q", item)
		}
		counts[item]++
	}
	for _, entry := range catGiftTable {
		if counts[entry.item] == 0 {
			t.Fatalf("%d 次投掷没有出现权重 %d 的 %s", rolls, entry.weight, entry.item)
		}
	}
	// 权重 10 与权重 2 的条目在 2000 次投掷下差距极大（期望 455 对 91），
	// 这里只做宽松的方向性校验，避免统计抖动导致失败。
	for _, entry := range catGiftTable {
		if entry.weight != 2 {
			continue
		}
		for _, other := range catGiftTable {
			if other.weight == 10 && counts[entry.item] >= counts[other.item] {
				t.Fatalf("权重 %d 的 %s 次数 %d 不少于权重 %d 的 %s 次数 %d",
					entry.weight, entry.item, counts[entry.item],
					other.weight, other.item, counts[other.item])
			}
		}
	}
}

// TestCatGiftDistanceUsesHorizontalRange 验证主人距离只按水平距离判定
// （主人站在猫上方的高处时仍可送礼）。
func TestCatGiftDistanceUsesHorizontalRange(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "HighGiftOwner")
	player := activeSession(t, instance, "HighGiftOwner")
	px, py, pz, _, _ := player.playerPosition()
	cat := &mob{Kind: mobCat, Tamed: true, X: px + 4, Y: py, Z: pz}
	player.setPlayerPosition(px, py+40, pz, 0, 0)
	ox, _, oz, _, _ := player.playerPosition()
	if math.Hypot(ox-cat.X, oz-cat.Z) > mobCatGiftOwnerRange {
		t.Fatal("测试设置错误：主人水平距离超出送礼范围")
	}
	if !catGiftReady(cat, player) {
		t.Fatal("主人高度差不应影响送礼判定")
	}
}
