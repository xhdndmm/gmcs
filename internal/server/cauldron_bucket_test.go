//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 炼药锅桶交互与岩浆锅伤害的回归测试。

// cauldronTestBlock 放置指定炼药锅状态并返回坐标。
func cauldronTestBlock(t *testing.T, spec campfireTestSpec, blockName string) (int, int, int, uint16) {
	t.Helper()
	x, y, z := buildSpotNearSpawn(t, spec.server)
	state := placeBlockAt(t, spec.server, x, y, z, blockName)
	return x, y, z, state
}

func cauldronUseAt(x, y, z int) protocol.UseItemOn {
	return protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}
}

// TestLavaCauldronBucketRoundTrip 验证岩浆桶倒入空锅、空桶从岩浆锅取出岩浆。
func TestLavaCauldronBucketRoundTrip(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z, _ := cauldronTestBlock(t, spec, "minecraft:cauldron")
	lavaBucket, err := item.FromName(lavaBucketItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	spec.player.inventory.Set(spec.player.selectedHotbarSlot(), lavaBucket)
	if !spec.server.tryUseBucket(spec.player, spec.server.testWorld(), cauldronUseAt(x, y, z)) {
		t.Fatal("岩浆桶倒入空炼药锅失败")
	}
	if name, _ := registry.BlockNameByState(spec.server.testWorld().BlockAt(x, y, z)); name != "minecraft:lava_cauldron" {
		t.Fatalf("倒入岩浆后方块 = %s, want lava_cauldron", name)
	}
	if got := spec.player.inventory.Get(spec.player.selectedHotbarSlot()); !isItem(got, bucketItemName) {
		t.Fatalf("岩浆桶应变成空桶，held=%+v", got)
	}

	// 空桶取岩浆：锅变回空锅，手中变回岩浆桶。
	emptyBucket, err := item.FromName(bucketItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	spec.player.inventory.Set(spec.player.selectedHotbarSlot(), emptyBucket)
	if !spec.server.tryUseBucket(spec.player, spec.server.testWorld(), cauldronUseAt(x, y, z)) {
		t.Fatal("空桶从岩浆锅取岩浆失败")
	}
	if name, _ := registry.BlockNameByState(spec.server.testWorld().BlockAt(x, y, z)); name != "minecraft:cauldron" {
		t.Fatalf("取走岩浆后方块 = %s, want cauldron", name)
	}
	if got := spec.player.inventory.Get(spec.player.selectedHotbarSlot()); !isItem(got, lavaBucketItemName) {
		t.Fatalf("空桶应变成岩浆桶，held=%+v", got)
	}
}

// TestPowderSnowCauldronBucketRoundTrip 验证细雪桶倒满空锅、满层空桶取出细雪；
// 非满层锅不能用空桶取出。
func TestPowderSnowCauldronBucketRoundTrip(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z, _ := cauldronTestBlock(t, spec, "minecraft:cauldron")
	snowBucket, err := item.FromName(powderSnowBucketItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	spec.player.inventory.Set(spec.player.selectedHotbarSlot(), snowBucket)
	if !spec.server.tryUseBucket(spec.player, spec.server.testWorld(), cauldronUseAt(x, y, z)) {
		t.Fatal("细雪桶倒入空炼药锅失败")
	}
	state := spec.server.testWorld().BlockAt(x, y, z)
	if name, _ := registry.BlockNameByState(state); name != "minecraft:powder_snow_cauldron" {
		t.Fatalf("倒入细雪后方块 = %s, want powder_snow_cauldron", name)
	}
	if level, ok := powderSnowCauldronLevel(state); !ok || level != 3 {
		t.Fatalf("细雪锅层数 = %d (ok=%v), want 3", level, ok)
	}
	if got := spec.player.inventory.Get(spec.player.selectedHotbarSlot()); !isItem(got, bucketItemName) {
		t.Fatalf("细雪桶应变成空桶，held=%+v", got)
	}

	// 满层空桶取出细雪。
	emptyBucket, err := item.FromName(bucketItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	spec.player.inventory.Set(spec.player.selectedHotbarSlot(), emptyBucket)
	if !spec.server.tryUseBucket(spec.player, spec.server.testWorld(), cauldronUseAt(x, y, z)) {
		t.Fatal("空桶从满层细雪锅取出细雪失败")
	}
	if name, _ := registry.BlockNameByState(spec.server.testWorld().BlockAt(x, y, z)); name != "minecraft:cauldron" {
		t.Fatalf("取出细雪后方块 = %s, want cauldron", name)
	}
	if got := spec.player.inventory.Get(spec.player.selectedHotbarSlot()); !isItem(got, powderSnowBucketItemName) {
		t.Fatalf("空桶应变成细雪桶，held=%+v", got)
	}

	// 非满层细雪锅不能被空桶取出。
	partial, ok := snowCauldronState(2)
	if !ok || !spec.server.testWorld().SetBlock(x, y, z, partial) {
		t.Fatal("无法放置 2 层细雪锅")
	}
	emptyBucket, _ = item.FromName(bucketItemName, 1)
	spec.player.inventory.Set(spec.player.selectedHotbarSlot(), emptyBucket)
	if spec.server.tryUseBucket(spec.player, spec.server.testWorld(), cauldronUseAt(x, y, z)) {
		t.Fatal("非满层细雪锅不应被空桶取出")
	}
	if name, _ := registry.BlockNameByState(spec.server.testWorld().BlockAt(x, y, z)); name != "minecraft:powder_snow_cauldron" {
		t.Fatalf("非满层细雪锅被误改：%s", name)
	}
}

// TestLavaCauldronBurnsPlayerAndMob 验证玩家/生物站在岩浆锅内受到岩浆伤害并被点燃；
// 抗火效果免疫。
func TestLavaCauldronBurnsPlayerAndMob(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z, _ := cauldronTestBlock(t, spec, "minecraft:lava_cauldron")
	player := spec.player
	player.health = maxPlayerHealth
	player.food = maxPlayerFood
	player.setPlayerPosition(float64(x)+0.5, campfireTopY(y), float64(z)+0.5, 0, 0)
	player.tickEnvironment(spec.server, []*session{player})
	health, _, _ := player.healthStatus()
	if got := maxPlayerHealth - health; got != envLavaCauldronDamage {
		t.Fatalf("玩家岩浆锅伤害 = %v, want %v", got, envLavaCauldronDamage)
	}
	if player.fireTicks.Load() <= 0 {
		t.Fatal("玩家进入岩浆锅后未着火")
	}

	// 抗火玩家不受伤、不被点燃。
	player.health = maxPlayerHealth
	player.fireTicks.Store(0)
	player.lastHurt = time.Time{}
	player.applyEffect(registry.MobEffectFireResistance, 200, 0, false)
	player.tickEnvironment(spec.server, []*session{player})
	health, _, _ = player.healthStatus()
	if health != maxPlayerHealth || player.fireTicks.Load() != 0 {
		t.Fatalf("抗火玩家仍被岩浆锅伤害/点燃：health=%v fire=%d", health, player.fireTicks.Load())
	}

	// 生物同样受伤并被点燃。
	m := spec.server.addMob(world.DimensionOverworld, mobPig,
		float64(x)+0.5, campfireTopY(y), float64(z)+0.5)
	if m == nil {
		t.Fatal("生成生物失败")
	}
	m.Health = 10
	spec.server.entityMu.Lock()
	_, _ = spec.server.tickMobEnvironment(spec.server.testWorld(), m)
	spec.server.entityMu.Unlock()
	if got := 10 - m.Health; got != envLavaCauldronDamage {
		t.Fatalf("生物岩浆锅伤害 = %v, want %v", got, envLavaCauldronDamage)
	}
	if m.FireTicks <= 0 {
		t.Fatal("生物进入岩浆锅后未着火")
	}
}

// TestCauldronComparatorOutput 验证比较器读取炼药锅：空锅 0、水/细雪按水位
// 1–3、岩浆锅固定 3。
func TestCauldronComparatorOutput(t *testing.T) {
	instance, _ := cakeTestServer(t)
	w := instance.testWorld()
	x, y, z := 5, 100, 5
	placeState(t, instance, x-1, y, z, comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
	pos := [3]int{x - 1, y, z}
	empty, ok := registry.BlockStateIDs["minecraft:cauldron"]
	if !ok {
		t.Fatal("缺少空炼药锅状态")
	}
	cases := []struct {
		name  string
		state uint16
		want  int
	}{
		{name: "empty", state: empty, want: 0},
		{name: "water1", state: mustWaterCauldron(t, 1), want: 1},
		{name: "water3", state: mustWaterCauldron(t, 3), want: 3},
		{name: "lava", state: mustBlockState(t, "minecraft:lava_cauldron"), want: 3},
		{name: "powder1", state: mustSnowCauldron(t, 1), want: 1},
		{name: "powder3", state: mustSnowCauldron(t, 3), want: 3},
	}
	for _, tc := range cases {
		if !w.SetBlock(x, y, z, tc.state) {
			t.Fatalf("放置 %s 失败", tc.name)
		}
		if got := comparatorSignalAt(t, instance, pos); got != tc.want {
			t.Fatalf("%s 比较器输出 = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func mustBlockState(t *testing.T, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块状态 %s", name)
	}
	return state
}

func mustWaterCauldron(t *testing.T, level int) uint16 {
	t.Helper()
	state, ok := cauldronWaterState(level)
	if !ok {
		t.Fatalf("缺少水炼药锅 level=%d", level)
	}
	return state
}

func mustSnowCauldron(t *testing.T, level int) uint16 {
	t.Helper()
	state, ok := snowCauldronState(level)
	if !ok {
		t.Fatalf("缺少细雪炼药锅 level=%d", level)
	}
	return state
}
