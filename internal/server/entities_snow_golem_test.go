//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 本文件验证雪傀儡（功能 40）的服务端行为：
//   - 雕刻南瓜/南瓜灯放在两块竖直堆叠的雪块上会消耗三个方块并生成雪傀儡，
//     其他摆放方式（普通南瓜、只有一块雪块、雪块之间夹别的方块）不生成；
//   - 雪傀儡走过留下 1 层雪，且不会把雪迹叠成雪柱；
//   - 雪傀儡向敌对生物投掷雪球，附近只有被动生物时不投掷。
//
// 数值/行为参考原版 SnowGolem.aiStep 与 CarvedPumpkinBlock.onPlace；客户端渲染
// （南瓜头外观、剪雪傀儡掉落南瓜、高温群系燃烧）不在本文件验证范围内。

// snowGolemTestFeetY 是平坦测试世界里生物脚部的 Y：地面顶面 y=64，脚部在其上。
const snowGolemTestFeetY = 65

// newSnowGolemTestServer 打开一个使用平坦测试世界（地面顶面 y=64）的服务器。
// 天气关闭：降雪会插入雪层，干扰雪迹断言。
func newSnowGolemTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	instance.weatherEnabled = false
	t.Cleanup(func() { _ = instance.closeWorlds() })
	return instance
}

// snowGolemSnapshot 是一只雪傀儡的位置快照（在 entityMu 下复制）。
type snowGolemSnapshot struct {
	id      int32
	x, y, z float64
}

// snowGolems 返回服务器上所有雪傀儡的位置快照。
func snowGolems(instance *Server) []snowGolemSnapshot {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	snapshots := make([]snowGolemSnapshot, 0, 1)
	for _, m := range instance.mobs {
		if m.Kind == mobSnowGolem {
			snapshots = append(snapshots, snowGolemSnapshot{id: m.ID, x: m.X, y: m.Y, z: m.Z})
		}
	}
	return snapshots
}

// snowballShots 返回服务器上当前由指定生物射出的雪球数量。
func snowballShots(instance *Server, shooterID int32) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	count := 0
	for _, arrow := range instance.arrows {
		if arrow.TypeID == instance.snowballTypeID && arrow.ShooterMobID == shooterID {
			count++
		}
	}
	return count
}

// useBlockForTest 让会话用手持物品右键 (x, y, z) 的指定面，走真实的放置入口。
// 返回前把会话放到方块正面 2.5 格处，保证在方块交互距离内。
func useBlockForTest(t *testing.T, instance *Server, player *session, x, y, z int, face int32, held string) {
	t.Helper()
	stack, err := item.FromName(held, 1)
	if err != nil {
		t.Fatalf("物品 %s: %v", held, err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), stack)
	player.setPlayerPosition(float64(x)+2.5, float64(y), float64(z)+0.5, 0, 0)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: face,
		CursorX: 0.5, CursorY: 1, CursorZ: 0.5,
	})
}

// TestSnowGolemSpawnsFromPumpkinStructure 验证玩家把雕刻南瓜放在两块雪块上后，
// 三个方块被消耗并在最下方雪块的位置生成一只雪傀儡（原版
// CarvedPumpkinBlock.onPlace → trySpawnGolem）。
func TestSnowGolemSpawnsFromPumpkinStructure(t *testing.T) {
	instance := newSnowGolemTestServer(t)
	w := instance.testWorld()
	player := &session{server: instance, name: "GolemBuilder", writer: io.Discard}
	const x, z = 40, 40
	placeBlockAt(t, instance, x, snowGolemTestFeetY, z, snowGolemBodyBlock)
	placeBlockAt(t, instance, x, snowGolemTestFeetY+1, z, snowGolemBodyBlock)
	// 右键上层雪块顶面：放置位置是 (x, feetY+2, z)。
	useBlockForTest(t, instance, player, x, snowGolemTestFeetY+1, z, 1, "minecraft:carved_pumpkin")

	golems := snowGolems(instance)
	if len(golems) != 1 {
		t.Fatalf("雪傀儡数量 = %d，want 1", len(golems))
	}
	if got := golems[0]; got.x != float64(x)+0.5 || got.y != snowGolemTestFeetY || got.z != float64(z)+0.5 {
		t.Fatalf("雪傀儡位置 = (%v,%v,%v)，want (%v,%v,%v)",
			got.x, got.y, got.z, float64(x)+0.5, float64(snowGolemTestFeetY), float64(z)+0.5)
	}
	// 原版把头部与两块雪块都消耗掉（南瓜成为傀儡的头）。
	for dy := 0; dy <= snowGolemBodyBlocks; dy++ {
		if name, _ := instance.blockNameOf(w.BlockAt(x, snowGolemTestFeetY+dy, z)); name != "minecraft:air" {
			t.Fatalf("(%d,%d,%d) = %s，want minecraft:air", x, snowGolemTestFeetY+dy, z, name)
		}
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()).Count; got != 0 {
		t.Fatalf("雕刻南瓜剩余 %d 个，want 0（放置消耗后由结构吃掉）", got)
	}
}

// TestSnowGolemStructureRequiresTwoSnowBlocks 验证只有“雕刻南瓜/南瓜灯 + 两块
// 竖直雪块”才生成雪傀儡；其他摆放方式既不生成实体也不消耗方块。
func TestSnowGolemStructureRequiresTwoSnowBlocks(t *testing.T) {
	cases := []struct {
		name      string
		head      string
		body      [snowGolemBodyBlocks]string
		wantSpawn bool
	}{
		{"carved_pumpkin_on_two_snow_blocks", "minecraft:carved_pumpkin",
			[snowGolemBodyBlocks]string{snowGolemBodyBlock, snowGolemBodyBlock}, true},
		{"jack_o_lantern_on_two_snow_blocks", "minecraft:jack_o_lantern",
			[snowGolemBodyBlocks]string{snowGolemBodyBlock, snowGolemBodyBlock}, true},
		{"uncarved_pumpkin_on_two_snow_blocks", "minecraft:pumpkin",
			[snowGolemBodyBlocks]string{snowGolemBodyBlock, snowGolemBodyBlock}, false},
		{"single_snow_block", "minecraft:carved_pumpkin",
			[snowGolemBodyBlocks]string{"minecraft:stone", snowGolemBodyBlock}, false},
		{"stone_between_snow_blocks", "minecraft:carved_pumpkin",
			[snowGolemBodyBlocks]string{snowGolemBodyBlock, "minecraft:stone"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance := newSnowGolemTestServer(t)
			w := instance.testWorld()
			const x, z = 40, 40
			for i, body := range tc.body {
				placeBlockAt(t, instance, x, snowGolemTestFeetY+i, z, body)
			}
			headY := snowGolemTestFeetY + snowGolemBodyBlocks
			headState := placeBlockAt(t, instance, x, headY, z, tc.head)
			spawned := instance.trySpawnSnowGolemOnPumpkin(w, world.DimensionOverworld, x, headY, z, headState)
			golems := snowGolems(instance)
			if spawned != tc.wantSpawn {
				t.Fatalf("trySpawnSnowGolemOnPumpkin = %v，want %v", spawned, tc.wantSpawn)
			}
			if (len(golems) == 1) != tc.wantSpawn {
				t.Fatalf("雪傀儡数量 = %d，want 生成=%v", len(golems), tc.wantSpawn)
			}
			if tc.wantSpawn {
				if got := golems[0]; got.y != snowGolemTestFeetY {
					t.Fatalf("雪傀儡脚部 y = %v，want %d", got.y, snowGolemTestFeetY)
				}
				return
			}
			// 非结构：头部仍在原位，两块身体方块一个都没少。
			if got := w.BlockAt(x, headY, z); got != headState {
				t.Fatalf("非结构摆放的头部方块被改动：状态 %d，want %d", got, headState)
			}
			for i, body := range tc.body {
				name, _ := instance.blockNameOf(w.BlockAt(x, snowGolemTestFeetY+i, z))
				if name != body {
					t.Fatalf("身体方块 %d = %s，want %s", i, name, body)
				}
			}
		})
	}
}

// TestSnowGolemLeavesSnowTrail 验证雪傀儡走过留下 1 层雪：出生脚下的格子出现
// layers=1 的雪层，沿行走方向继续留下雪层，且雪层不会叠加成雪柱（gmcs 把雪层
// 当作整格地面，叠加会把傀儡逐层抬高）。
func TestSnowGolemLeavesSnowTrail(t *testing.T) {
	instance := newSnowGolemTestServer(t)
	w := instance.testWorld()
	const x, z = 8, 8
	golem := instance.addMob(world.DimensionOverworld, mobSnowGolem, float64(x)+0.5, snowGolemTestFeetY, float64(z)+0.5)
	if golem == nil {
		t.Fatal("雪傀儡未能生成")
	}
	// 固定游荡目标为 +X 方向，让雪迹沿一条确定的直线出现。
	instance.entityMu.Lock()
	golem.WanderTicks = 1 << 20
	golem.WanderX = float64(x) + 8.5
	golem.WanderZ = float64(z) + 0.5
	instance.entityMu.Unlock()

	instance.tick()
	if layers, ok := snowLayerCount(w.BlockAt(x, snowGolemTestFeetY, z)); !ok || layers != 1 {
		t.Fatalf("出生脚下的雪层 = %d 层（存在=%v），want 1 层", layers, ok)
	}

	maxY := float64(snowGolemTestFeetY)
	for i := 0; i < 200; i++ {
		instance.tick()
		for _, snapshot := range snowGolems(instance) {
			if snapshot.y > maxY {
				maxY = snapshot.y
			}
		}
	}
	golems := snowGolems(instance)
	if len(golems) != 1 || golems[0].x < float64(x)+2 {
		t.Fatalf("雪傀儡应沿 +X 行走：%+v", golems)
	}
	trailBlocks := 0
	for scanX := x - 4; scanX <= x+16; scanX++ {
		for scanZ := z - 4; scanZ <= z+4; scanZ++ {
			for scanY := snowGolemTestFeetY - 1; scanY <= snowGolemTestFeetY+4; scanY++ {
				layers, ok := snowLayerCount(w.BlockAt(scanX, scanY, scanZ))
				if !ok {
					continue
				}
				trailBlocks++
				if layers != 1 {
					t.Fatalf("雪迹 (%d,%d,%d) 有 %d 层，want 1 层", scanX, scanY, scanZ, layers)
				}
				if _, stacked := snowLayerCount(w.BlockAt(scanX, scanY-1, scanZ)); stacked {
					t.Fatalf("雪迹 (%d,%d,%d) 叠在另一层雪上（雪柱）", scanX, scanY, scanZ)
				}
				below := w.BlockAt(scanX, scanY-1, scanZ)
				if below == world.AirBlock || isWaterState(below) || isLavaState(below) {
					t.Fatalf("雪迹 (%d,%d,%d) 下方没有支撑方块", scanX, scanY, scanZ)
				}
			}
		}
	}
	if trailBlocks < 3 {
		t.Fatalf("走过的雪迹数量 = %d，want >= 3", trailBlocks)
	}
	if maxY > float64(snowGolemTestFeetY)+1 {
		t.Fatalf("雪傀儡被自己的雪迹抬到 y=%v，want <= %d", maxY, snowGolemTestFeetY+1)
	}
}

// TestSnowGolemThrowsSnowballAtHostileMob 验证雪傀儡只对敌对生物投掷雪球：
// 附近只有被动生物时不投掷，出现敌对生物后由雪傀儡射出雪球。
func TestSnowGolemThrowsSnowballAtHostileMob(t *testing.T) {
	instance := newSnowGolemTestServer(t)
	if instance.snowballTypeID == 0 {
		t.Skip("缺少雪球实体类型")
	}
	const x, z = 8, 8
	golem := instance.addMob(world.DimensionOverworld, mobSnowGolem, float64(x)+0.5, snowGolemTestFeetY, float64(z)+0.5)
	if golem == nil {
		t.Fatal("雪傀儡未能生成")
	}
	instance.entityMu.Lock()
	golem.ShootCooldown = 0
	instance.entityMu.Unlock()
	instance.addMob(world.DimensionOverworld, mobCow, float64(x)+0.5, snowGolemTestFeetY, float64(z)+4.5)
	instance.tick()
	if shots := snowballShots(instance, golem.ID); shots != 0 {
		t.Fatalf("雪傀儡对牛投掷了 %d 个雪球，want 0", shots)
	}

	instance.addMob(world.DimensionOverworld, mobZombie, float64(x)+0.5, snowGolemTestFeetY, float64(z)+4.5)
	instance.tick()
	if shots := snowballShots(instance, golem.ID); shots != 1 {
		t.Fatalf("雪傀儡对僵尸投掷了 %d 个雪球，want 1", shots)
	}
}
