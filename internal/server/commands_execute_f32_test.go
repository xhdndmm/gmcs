//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestF32CmdExecuteAlign 验证 /execute align 对 x/y/z 轴分别取整。
// 原版 align 把来源坐标按轴 floor；这里用选择器 distance 观察来源位置，
// 避免 setblock 自身对小数坐标取整掩盖差异。
func TestF32CmdExecuteAlign(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.setPlayerPosition(5.9, 100, 7.1, 0, 0)

	zombieX := instance.addMob(world.DimensionOverworld, mobZombie, 5.1, 100, 7.0)
	if zombieX == nil {
		t.Fatal("addMob returned nil")
	}
	instance.handleCommand(player, "/execute align x run kill @e[type=zombie,distance=..0.2]")
	instance.entityMu.Lock()
	deadX := zombieX.Dead
	instance.entityMu.Unlock()
	if !deadX {
		t.Fatal("align x did not move the command source to the block grid")
	}

	zombieZ := instance.addMob(world.DimensionOverworld, mobZombie, 5.9, 100, 7.02)
	if zombieZ == nil {
		t.Fatal("addMob returned nil")
	}
	instance.handleCommand(player, "/execute align z run kill @e[type=zombie,distance=..0.05]")
	instance.entityMu.Lock()
	deadZ := zombieZ.Dead
	instance.entityMu.Unlock()
	if !deadZ {
		t.Fatal("align z did not move the command source to the block grid")
	}

	zombieXZ := instance.addMob(world.DimensionOverworld, mobZombie, 5.02, 100, 7.02)
	if zombieXZ == nil {
		t.Fatal("addMob returned nil")
	}
	instance.handleCommand(player, "/execute align xz run kill @e[type=zombie,distance=..0.05]")
	instance.entityMu.Lock()
	deadXZ := zombieXZ.Dead
	instance.entityMu.Unlock()
	if !deadXZ {
		t.Fatal("align xz did not move the command source to the block grid")
	}

	player.setPlayerPosition(5.9, 100.7, 7.1, 0, 0)
	zombieY := instance.addMob(world.DimensionOverworld, mobZombie, 5.9, 100.02, 7.1)
	if zombieY == nil {
		t.Fatal("addMob returned nil")
	}
	instance.handleCommand(player, "/execute align y run kill @e[type=zombie,distance=..0.1]")
	instance.entityMu.Lock()
	deadY := zombieY.Dead
	instance.entityMu.Unlock()
	if !deadY {
		t.Fatal("align y did not move the command source to the block grid")
	}

	buffer.Reset()
	instance.handleCommand(player, "/execute align q run setblock 1 100 1 minecraft:stone")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "align 轴必须是") {
		t.Fatalf("invalid align axes output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute align xx run setblock 1 100 1 minecraft:stone")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "不能重复") {
		t.Fatalf("duplicate align axes output = %q", output)
	}
}

// TestF32CmdExecuteIn 验证 /execute in 切换来源维度：后续 setblock 写入
// 目标维度，@e 选择器也只匹配目标维度的实体。
func TestF32CmdExecuteIn(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	stone := registry.BlockStateIDs["minecraft:stone"]

	instance.handleCommand(player, "/execute in minecraft:the_nether run setblock 3 100 4 minecraft:stone")
	nether := instance.worldFor(world.DimensionNether)
	if nether == nil {
		t.Fatal("nether world is unavailable")
	}
	defer nether.Close()
	if got := nether.BlockAt(3, 100, 4); got != stone {
		t.Fatalf("nether block = %d, want stone", got)
	}
	if got := instance.testWorld().BlockAt(3, 100, 4); got != world.AirBlock {
		t.Fatalf("overworld block = %d, execute in must not write the overworld", got)
	}

	overworldZombie := instance.addMob(world.DimensionOverworld, mobZombie, 3.5, 100, 4.5)
	netherZombie := instance.addMob(world.DimensionNether, mobZombie, 3.5, 100, 4.5)
	if overworldZombie == nil || netherZombie == nil {
		t.Fatal("addMob returned nil")
	}
	instance.handleCommand(player, "/execute in minecraft:the_nether run kill @e[type=zombie]")
	instance.entityMu.Lock()
	netherDead := netherZombie.Dead
	overworldDead := overworldZombie.Dead
	instance.entityMu.Unlock()
	if !netherDead {
		t.Fatal("execute in the_nether did not select nether entities")
	}
	if overworldDead {
		t.Fatal("execute in the_nether must not select overworld entities")
	}

	buffer.Reset()
	instance.handleCommand(player, "/execute in minecraft:moon run setblock 1 100 1 minecraft:stone")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未知维度") {
		t.Fatalf("invalid dimension output = %q", output)
	}
}

// TestF32CmdExecuteSuggestions 验证新增 execute 子命令的参数补全。
func TestF32CmdExecuteSuggestions(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Op"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	op := &session{name: "Op"}
	cases := []struct {
		text string
		want string
	}{
		{"/execute align x", "xyz"},
		{"/execute anchored e", "eyes"},
		{"/execute in the", "the_nether"},
		{"/execute facing entity @", "@e"},
		{"/execute facing entity @e f", "feet"},
	}
	for _, tc := range cases {
		matches, _, _ := instance.commandSuggestions(op, tc.text)
		found := false
		for _, match := range matches {
			if match == tc.want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%q suggestions = %v, want %q", tc.text, matches, tc.want)
		}
	}
}

// TestF32CmdExecuteFacingAndAnchored 验证 facing 坐标/实体形式与 anchored
// 对视线原点的影响。命令用 ^ 局部坐标放置方块，从而观察计算出的朝向。
func TestF32CmdExecuteFacingAndAnchored(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	stone := registry.BlockStateIDs["minecraft:stone"]
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)

	// 朝 +X（yaw = -90）时 ^ ^ ^1 落在 (1,100,0)。
	instance.handleCommand(player, "/execute positioned 0.5 100 0.5 facing 10.5 100 0.5 run setblock ^ ^ ^1 minecraft:stone")
	if got := instance.testWorld().BlockAt(1, 100, 0); got != stone {
		t.Fatalf("facing position block = %d, want stone", got)
	}

	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 10.5, 100.5, 0.5)
	if zombie == nil {
		t.Fatal("addMob returned nil")
	}

	// 目标 feet：dy = +0.5，pitch ≈ -2.86°，10 格后 y ≈ 100.50 → (10,100,0)。
	instance.handleCommand(player, "/execute positioned 0.5 100 0.5 facing entity @e[type=zombie,limit=1] feet run setblock ^ ^ ^10 minecraft:stone")
	if got := instance.testWorld().BlockAt(10, 100, 0); got != stone {
		t.Fatalf("facing entity feet block = %d, want stone", got)
	}

	// 目标 eyes：生物眼睛高度按 mobEyeHeight（1.5）近似，dy = +2，
	// pitch ≈ -11.31°，10 格后 y ≈ 101.96 → (10,101,0)。
	instance.handleCommand(player, "/execute positioned 0.5 100 0.5 facing entity @e[type=zombie,limit=1] eyes run setblock ^ ^ ^10 minecraft:stone")
	if got := instance.testWorld().BlockAt(10, 101, 0); got != stone {
		t.Fatalf("facing entity eyes block = %d, want stone", got)
	}

	// anchored eyes：来源眼睛 y = 101.62，目标 feet y = 100.5，pitch ≈ +6.39°，
	// 10 格后 y ≈ 98.89 → (10,98,0)。
	instance.handleCommand(player, "/execute anchored eyes positioned 0.5 100 0.5 facing entity @e[type=zombie,limit=1] feet run setblock ^ ^ ^10 minecraft:stone")
	if got := instance.testWorld().BlockAt(10, 98, 0); got != stone {
		t.Fatalf("anchored eyes block = %d, want stone", got)
	}

	buffer.Reset()
	instance.handleCommand(player, "/execute anchored nose run setblock 1 100 1 minecraft:stone")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "锚点必须是") {
		t.Fatalf("invalid anchored output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute facing entity @e[type=zombie,limit=1] nose run setblock 1 100 1 minecraft:stone")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "锚点必须是") {
		t.Fatalf("invalid facing entity anchor output = %q", output)
	}
}
