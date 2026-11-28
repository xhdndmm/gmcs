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

// TestSunBurnUsesSkyLight 验证 Mob.isSunBurnTick 的天空判定使用光照引擎的
// canSeeSky（天空光 15），而不是“头顶是否有碰撞方块”：
//   - 石头屋顶挡住天空光 → 不点燃；
//   - 玻璃屋顶 lightBlock=0，天空光仍为 15 → 点燃。
func TestSunBurnUsesSkyLight(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SkyLightBurner")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnY)), int(math.Floor(spawnZ))
	flattenTestArea(instance, baseX, baseY, baseZ, 4)
	w := instance.testWorld()
	instance.worldAge.Store(6000) // 正午
	// 先读取一次，确保区块光照已初始化，再放置屋顶。
	w.LightAt(baseX, baseY, baseZ, true)

	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	if !w.SetBlock(baseX, baseY+3, baseZ, stone) {
		t.Fatal("放置石头屋顶失败")
	}
	if got := w.LightAt(baseX, baseY, baseZ, true); got >= 15 {
		t.Fatalf("石头屋顶下方天空光 = %d, want <15（canSeeSky=false）", got)
	}
	zombie := instance.addMob(world.DimensionOverworld, mobZombie,
		float64(baseX)+0.5, float64(baseY), float64(baseZ)+0.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.tick()
	instance.entityMu.Lock()
	fire := zombie.FireTicks
	instance.entityMu.Unlock()
	if fire != 0 {
		t.Fatalf("石头屋顶下方僵尸被点燃：FireTicks=%d", fire)
	}

	glass, ok := registry.BlockStateIDs["minecraft:glass"]
	if !ok {
		t.Fatal("缺少玻璃方块状态")
	}
	if !w.SetBlock(baseX, baseY+3, baseZ, glass) {
		t.Fatal("替换为玻璃屋顶失败")
	}
	if got := w.LightAt(baseX, baseY, baseZ, true); got != 15 {
		t.Fatalf("玻璃屋顶下方天空光 = %d, want 15", got)
	}
	glassZombie := instance.addMob(world.DimensionOverworld, mobZombie,
		float64(baseX)+2.5, float64(baseY), float64(baseZ)+0.5)
	if glassZombie == nil {
		t.Fatal("生成玻璃屋顶下的僵尸失败")
	}
	instance.tick()
	instance.entityMu.Lock()
	fire = glassZombie.FireTicks
	instance.entityMu.Unlock()
	if fire <= 0 {
		t.Fatal("玻璃屋顶下的僵尸未被点燃")
	}
}
