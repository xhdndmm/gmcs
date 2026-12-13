//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f41CmdJoinedServer 在 newExecuteTestServer 基础上把 Builder 加入在线玩家，
// 供 @s / @e 选择器与玩家传送测试使用。
func f41CmdJoinedServer(t *testing.T) (*Server, *session, *bytes.Buffer) {
	t.Helper()
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{0xf1, 0x41, 0x00, 0x01}
	player.markJoined()
	instance.players[player.uuid] = player
	return instance, player, buffer
}

// TestF41CmdExecuteRunFunctionMacroArgs 验证 /execute run function 保留宏参数
// 的 JSON 引号，而不是使用已去引号的 token 重新拼接。
func TestF41CmdExecuteRunFunctionMacroArgs(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/greet.mcfunction": "$say hello $(name)\n",
	})
	buffer.Reset()
	instance.handleCommand(player, `/execute run function test:greet {"name":"Alex"}`)
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "hello Alex") {
		t.Fatalf("execute run function 宏参数输出 = %q，want hello Alex", output)
	}
}

// TestF41CmdExecuteFacingEntityDefaultAnchor 验证 /execute facing entity 省略
// 锚点时默认使用 feet，与 subsequent run 子命令不冲突。
func TestF41CmdExecuteFacingEntityDefaultAnchor(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	stone := registry.BlockStateIDs["minecraft:stone"]
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 10.5, 100.5, 0.5)
	if zombie == nil {
		t.Fatal("addMob returned nil")
	}
	instance.handleCommand(player,
		"/execute positioned 0.5 100 0.5 facing entity @e[type=zombie,limit=1] run setblock ^ ^ ^10 minecraft:stone")
	if got := instance.testWorld().BlockAt(10, 100, 0); got != stone {
		t.Fatalf("facing entity 默认 feet 后方块 = %d，want stone", got)
	}
}

// TestF41CmdExecuteConditionWithoutRun 验证 /execute if|unless 不带 run 时
// 不打印用法，并仍能通过 store 写入条件结果。
func TestF41CmdExecuteConditionWithoutRun(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	stone := registry.BlockStateIDs["minecraft:stone"]
	instance.testWorld().SetBlock(5, 100, 7, stone)

	buffer.Reset()
	instance.handleCommand(player, "/execute if block 5 100 7 minecraft:stone")
	if output := sessionOutputText(t, buffer.Bytes()); output != "" {
		t.Fatalf("条件成立且无 run 时输出 = %q，want 空", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute unless block 5 100 7 minecraft:stone")
	if output := sessionOutputText(t, buffer.Bytes()); output != "" {
		t.Fatalf("条件不成立且无 run 时输出 = %q，want 空", output)
	}

	instance.handleCommand(player, "/scoreboard objectives add points dummy")
	instance.handleCommand(player, "/execute store result score Builder points if block 5 100 7 minecraft:stone")
	instance.scoreboardMu.Lock()
	got := instance.scores["points"]["Builder"]
	instance.scoreboardMu.Unlock()
	if got != 1 {
		t.Fatalf("条件成立 store 后分数 = %d，want 1", got)
	}

	instance.handleCommand(player, "/execute store result score Builder points unless block 5 100 7 minecraft:stone")
	instance.scoreboardMu.Lock()
	got = instance.scores["points"]["Builder"]
	instance.scoreboardMu.Unlock()
	if got != 0 {
		t.Fatalf("条件失败 store 后分数 = %d，want 0", got)
	}
}

// TestF41CmdDataFiniteHealth 验证 /data 的 Health/FoodLevel/Saturation 接受
// NBT 浮点后缀并拒绝 NaN/Inf，避免把非有限值写入玩家状态。
func TestF41CmdDataFiniteHealth(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	player.health = 20

	instance.handleCommand(player, `/data modify entity @s Health set 12.5f`)
	health, food, saturation := player.healthStatus()
	if health != 12.5 {
		t.Fatalf("Health 12.5f = %v，want 12.5", health)
	}
	instance.handleCommand(player, `/data modify entity @s FoodLevel set 7f`)
	instance.handleCommand(player, `/data modify entity @s Saturation set 2.5d`)
	health, food, saturation = player.healthStatus()
	if food != 7 || saturation != 2.5 {
		t.Fatalf("FoodLevel/Saturation = %d/%v，want 7/2.5", food, saturation)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Health set NaN`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "生命值无效") {
		t.Fatalf("Health NaN 输出 = %q，want 生命值无效", output)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s FoodLevel set Inf`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "无效") {
		t.Fatalf("FoodLevel Inf 输出 = %q，want 无效", output)
	}
	health, food, saturation = player.healthStatus()
	if health != 12.5 || food != 7 || saturation != 2.5 {
		t.Fatalf("非法数值改变了状态：Health/Food/Saturation = %v/%d/%v", health, food, saturation)
	}
}

// TestF41CmdDataScalarAppendRejected 验证 /data 标量字段只接受 set，
// append/merge 不得静默覆盖 Health/FoodLevel。
func TestF41CmdDataScalarAppendRejected(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	player.health = 20
	player.food = 20

	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Health append 5`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "只支持 set") {
		t.Fatalf("Health append 输出 = %q，want 只支持 set", output)
	}
	health, _, _ := player.healthStatus()
	if health != 20 {
		t.Fatalf("Health append 后 health = %v，want 20", health)
	}

	instance.handleCommand(player, `/data merge entity @s {Health:18}`)
	health, _, _ = player.healthStatus()
	if health != 18 {
		t.Fatalf("merge Health = %v，want 18", health)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s FoodLevel merge 3`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "只支持 set") {
		t.Fatalf("FoodLevel merge 输出 = %q，want 只支持 set", output)
	}
	_, food, _ := player.healthStatus()
	if food != 20 {
		t.Fatalf("FoodLevel merge 后 food = %d，want 20", food)
	}
}

// TestF41CmdItemModifyBlockComparator 验证 /item modify block 修改容器内容后
// 会通知相邻比较器安排计划刻。
func TestF41CmdItemModifyBlockComparator(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	w := instance.testWorld()
	const x, y, z = 1, 100, 0
	comparatorPos := [3]int{x - 1, y, z}
	placeState(t, instance, comparatorPos[0], comparatorPos[1], comparatorPos[2], comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
	if !w.SetBlock(x, y, z, registry.BlockStateIDs["minecraft:chest"]) {
		t.Fatal("放置箱子失败")
	}
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.SetBlockEntity(x, y, z, world.BlockEntity{
		Items: []world.ContainerItem{{ItemID: stone, Count: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	if instance.hasRedstoneTick(world.DimensionOverworld, comparatorPos) {
		t.Fatal("fixture 不应预先安排比较器计划刻")
	}

	buffer.Reset()
	instance.handleCommand(player, "/item modify block 1 100 0 0 set_count 64")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已修改容器") {
		t.Fatalf("item modify block 输出 = %q", output)
	}
	if !instance.hasRedstoneTick(world.DimensionOverworld, comparatorPos) {
		t.Fatal("item modify block 没有通知相邻比较器")
	}
}

// TestF41CmdSetBlockDestroyContainerDrops 验证 /setblock ... destroy 覆盖
// 容器时内容物会掉落到世界，而不是随旧方块实体一起消失。
func TestF41CmdSetBlockDestroyContainerDrops(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	w := instance.testWorld()
	const x, y, z = 3, 100, 3
	if !w.SetBlock(x, y, z, registry.BlockStateIDs["minecraft:chest"]) {
		t.Fatal("放置箱子失败")
	}
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.SetBlockEntity(x, y, z, world.BlockEntity{
		Items: []world.ContainerItem{{ItemID: stone, Count: 3}},
	}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, "/setblock 3 100 3 minecraft:stone destroy")
	if got := w.BlockAt(x, y, z); got != registry.BlockStateIDs["minecraft:stone"] {
		t.Fatalf("setblock destroy 后方块 = %d，want stone", got)
	}
	instance.entityMu.Lock()
	found := false
	for _, entity := range instance.items {
		if entity.Stack.ItemID == stone && entity.Stack.Count == 3 {
			found = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("setblock destroy 没有掉落箱子内容物")
	}
}

// TestF41CmdSummonHealthSuffix 验证 /summon NBT 的 Health 接受 f/d 后缀，
// 并拒绝 NaN 且回滚已生成实体。
func TestF41CmdSummonHealthSuffix(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	instance.handleCommand(player, `/summon minecraft:zombie 0 70 0 {Health:12.5f}`)
	instance.entityMu.Lock()
	var zombie *mob
	for _, candidate := range instance.mobs {
		if candidate.Kind == mobZombie {
			zombie = candidate
			break
		}
	}
	instance.entityMu.Unlock()
	if zombie == nil || zombie.Health != 12.5 {
		t.Fatalf("summon Health 12.5f = %+v，want 12.5", zombie)
	}

	instance.entityMu.Lock()
	before := len(instance.mobs)
	instance.entityMu.Unlock()
	buffer.Reset()
	instance.handleCommand(player, `/summon minecraft:zombie 0 70 0 {Health:NaN}`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "生命值无效") {
		t.Fatalf("summon Health NaN 输出 = %q，want 生命值无效", output)
	}
	instance.entityMu.Lock()
	after := len(instance.mobs)
	instance.entityMu.Unlock()
	if after != before {
		t.Fatalf("summon Health NaN 未回滚：mobs %d -> %d", before, after)
	}
}

// TestF41CmdTeleportFacingLocation 验证 /tp <目标> <坐标> facing <坐标>
// 同时传送并朝向目标点。
func TestF41CmdTeleportFacingLocation(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	instance.handleCommand(player, "/tp @s 0.5 100 0.5 facing 10.5 100.5 0.5")
	x, y, z, yaw, pitch := player.playerPosition()
	if x != 0.5 || y != 100 || z != 0.5 {
		t.Fatalf("facing location 位置 = (%v,%v,%v)", x, y, z)
	}
	wantYaw, wantPitch := executeFacingRotation(0.5, 100, 0.5, 10.5, 100.5, 0.5)
	if yaw != wantYaw || pitch != wantPitch {
		t.Fatalf("facing location 朝向 = (%v,%v)，want (%v,%v)", yaw, pitch, wantYaw, wantPitch)
	}
}

// TestF41CmdTeleportFacingEntityDefaultAnchor 验证 /tp ... facing entity
// 省略锚点时默认朝向实体 feet。
func TestF41CmdTeleportFacingEntityDefaultAnchor(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 10.5, 100.5, 0.5)
	if zombie == nil {
		t.Fatal("addMob returned nil")
	}
	instance.handleCommand(player, "/tp @s 0.5 100 0.5 facing entity @e[type=zombie,limit=1]")
	_, _, _, yaw, pitch := player.playerPosition()
	wantYaw, wantPitch := executeFacingRotation(0.5, 100, 0.5, 10.5, 100.5, 0.5)
	if yaw != wantYaw || pitch != wantPitch {
		t.Fatalf("facing entity 默认锚点朝向 = (%v,%v)，want (%v,%v)", yaw, pitch, wantYaw, wantPitch)
	}
}

// TestF41CmdTeleportLocationPreservesRotation 验证 /tp <目标> <坐标> 保持
// 目标朝向、单目标 /tp <坐标> 使用命令来源朝向，并跟随 /execute in 的维度。
func TestF41CmdTeleportLocationPreservesRotation(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	player.setPlayerPosition(0.5, 100, 0.5, 45, 10)
	instance.handleCommand(player, "/tp @s 5 100 5")
	x, y, z, yaw, pitch := player.playerPosition()
	if x != 5 || y != 100 || z != 5 || yaw != 45 || pitch != 10 {
		t.Fatalf("多目标 tp 位置/朝向 = (%v,%v,%v,%v,%v)", x, y, z, yaw, pitch)
	}
	instance.handleCommand(player, "/tp 6 100 6")
	x, y, z, yaw, pitch = player.playerPosition()
	if x != 6 || y != 100 || z != 6 || yaw != 45 || pitch != 10 {
		t.Fatalf("单目标 tp 位置/朝向 = (%v,%v,%v,%v,%v)", x, y, z, yaw, pitch)
	}
	instance.handleCommand(player, "/execute in the_nether run tp @s 1 70 1")
	if got := player.dimensionID(); got != world.DimensionNether {
		t.Fatalf("execute in 后 tp 维度 = %v，want nether", got)
	}
}

// TestF41CmdDataGetArrayPathLabel 验证 /data get 的数组元素输出保留完整
// 路径（Pos[0]），不把下标路径折叠成 Pos。
func TestF41CmdDataGetArrayPathLabel(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	player.setPlayerPosition(1.5, 100, 2.5, 0, 0)
	buffer.Reset()
	instance.handleCommand(player, "/data get entity @s Pos[0]")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "Pos[0] =") {
		t.Fatalf("/data get Pos[0] 输出 = %q，want Pos[0] =", output)
	}
}

// TestF41CmdSpreadPlayersRejectsNumericBool 验证 respectTeams 只接受
// true/false 字面量，不接受 strconv.ParseBool 的 1/t 扩展写法。
func TestF41CmdSpreadPlayersRejectsNumericBool(t *testing.T) {
	instance, admin, buf, targets := newSpreadPlayersCommandTest(t, "Alice", "Bob")
	buf.Reset()
	instance.handleCommand(admin, "/spreadplayers 0 0 0 10 1 @a")
	if output := string(buf.Bytes()); !strings.Contains(output, "respectTeams 必须是 true 或 false") {
		t.Fatalf("respectTeams=1 输出 = %q", output)
	}
	for _, name := range []string{"Alice", "Bob"} {
		x, y, z, _, _ := targets[name].playerPosition()
		if x != 0 || y != 70 || z != 0 {
			t.Fatalf("非法 respectTeams 传送了 %s 到 (%v,%v,%v)", name, x, y, z)
		}
	}
}

// TestF41CmdFillRejectsOutOfWorldY 验证 /fill 的 Y 坐标超出世界高度时
// 直接失败，而不是跳过越界层并报告已填充。
func TestF41CmdFillRejectsOutOfWorldY(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	buffer.Reset()
	instance.handleCommand(player, "/fill 0 -65 0 1 -65 1 minecraft:stone")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "世界高度范围") {
		t.Fatalf("越界 Y fill 输出 = %q", output)
	}
}

// TestF41CmdFillReplaceBlockTag 验证 /fill replace 接受方块标签过滤。
func TestF41CmdFillReplaceBlockTag(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	w := instance.testWorld()
	oak := registry.BlockStateIDs["minecraft:oak_log"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	w.SetBlock(0, 100, 0, oak)
	w.SetBlock(1, 100, 0, stone)
	instance.handleCommand(player, "/fill 0 100 0 1 100 0 minecraft:dirt replace #minecraft:logs")
	if got := w.BlockAt(0, 100, 0); got != dirt {
		t.Fatalf("标签过滤后的原木 = %d，want dirt", got)
	}
	if got := w.BlockAt(1, 100, 0); got != stone {
		t.Fatalf("标签过滤误改石头 = %d，want stone", got)
	}
}

// TestF41CmdCloneNormalRejectsOverlap 验证默认 normal 模式拒绝源/目标
// 重叠，显式 force 才允许重叠复制。
func TestF41CmdCloneNormalRejectsOverlap(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	w := instance.testWorld()
	stone := registry.BlockStateIDs["minecraft:stone"]
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	w.SetBlock(0, 100, 0, stone)
	w.SetBlock(1, 100, 0, dirt)
	w.SetBlock(2, 100, 0, stone)

	buffer.Reset()
	instance.handleCommand(player, "/clone 0 100 0 2 100 0 1 100 0")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "重叠") {
		t.Fatalf("normal 重叠 clone 输出 = %q", output)
	}
	if got := w.BlockAt(1, 100, 0); got != dirt {
		t.Fatalf("normal 重叠 clone 修改了目标：%d，want dirt", got)
	}

	instance.handleCommand(player, "/clone 0 100 0 2 100 0 1 100 0 force")
	if got := w.BlockAt(1, 100, 0); got != stone {
		t.Fatalf("force 重叠 clone 后目标 = %d，want stone", got)
	}
}

// TestF41CmdCloneRejectsOutOfWorldSourceY 验证源区域 Y 超出世界高度时
// clone 直接失败，不把越界坐标当空气复制。
func TestF41CmdCloneRejectsOutOfWorldSourceY(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	buffer.Reset()
	instance.handleCommand(player, "/clone 0 -65 0 0 -65 0 4 100 0")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "源区域 Y 超出世界范围") {
		t.Fatalf("越界源 Y clone 输出 = %q", output)
	}
}

// TestF41CmdCloneFilteredBlockTag 验证 /clone filtered 接受方块标签过滤。
func TestF41CmdCloneFilteredBlockTag(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	w := instance.testWorld()
	oak := registry.BlockStateIDs["minecraft:oak_log"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	air := registry.BlockStateIDs["minecraft:air"]
	w.SetBlock(0, 100, 0, oak)
	w.SetBlock(1, 100, 0, stone)
	w.SetBlock(4, 100, 0, air)
	w.SetBlock(5, 100, 0, air)

	buffer.Reset()
	instance.handleCommand(player, "/clone 0 100 0 1 100 0 4 100 0 filtered #minecraft:logs")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已复制") {
		t.Fatalf("标签过滤 clone 输出 = %q", output)
	}
	if got := w.BlockAt(4, 100, 0); got != oak {
		t.Fatalf("标签过滤 clone 目标原木 = %d，want oak", got)
	}
	if got := w.BlockAt(5, 100, 0); got != air {
		t.Fatalf("标签过滤 clone 误复制石头 = %d，want air", got)
	}
}

// TestF41CmdFunctionMacroRejectsInvalidKey 验证宏占位符名称只允许
// 字母、数字与下划线；非法名称不得被替换执行。
func TestF41CmdFunctionMacroRejectsInvalidKey(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/badkey.mcfunction": "$say $(bad-key)\n",
	})
	buffer.Reset()
	instance.handleCommand(player, `/function test:badkey {"bad-key":"should-not-run"}`)
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "宏占位符名称只能包含") || strings.Contains(output, "should-not-run") {
		t.Fatalf("非法宏名称输出 = %q", output)
	}
}

// TestF41CmdFunctionMacroBooleanUsesOneZero 验证布尔宏参数按原版插入 1/0。
func TestF41CmdFunctionMacroBooleanUsesOneZero(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/bool.mcfunction": "$say enabled=$(enabled)\n",
	})
	buffer.Reset()
	instance.handleCommand(player, `/function test:bool {"enabled":true}`)
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "enabled=1") || strings.Contains(output, "enabled=true") {
		t.Fatalf("布尔宏参数输出 = %q，want enabled=1", output)
	}
}
