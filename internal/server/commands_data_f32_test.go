//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestF32CmdDataModifyFrom 验证 /data modify ... from entity|block 的来源
// 路径读取：实体 Pos 复合值、容器 Items[0].Count 数值与缺失路径错误。
// 原版 DataCommands.modify 的 from 形式要求来源路径，gmcs 复用它已有的
// SNBT 选择逻辑。
func TestF32CmdDataModifyFrom(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{0xf3}
	player.markJoined()
	instance.players[player.uuid] = player
	player.setPlayerPosition(2.5, 100, 2.5, 0, 0)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 8.5, 100, 9.5)
	if zombie == nil {
		t.Fatal("addMob returned nil")
	}

	instance.handleCommand(player, "/data modify entity @e[type=zombie,limit=1] Pos set from entity @s Pos")
	instance.entityMu.Lock()
	x, y, z := zombie.X, zombie.Y, zombie.Z
	instance.entityMu.Unlock()
	if x != 2.5 || y != 100 || z != 2.5 {
		t.Fatalf("zombie position after from entity = (%v,%v,%v)", x, y, z)
	}

	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	diamond, err := registry.ItemID("minecraft:diamond")
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	if err := w.SetBlockEntity(0, 100, 0, world.BlockEntity{
		TypeID: 1, Items: []world.ContainerItem{{ItemID: diamond, Count: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.SetBlockEntity(1, 100, 0, world.BlockEntity{
		TypeID: 1, Items: []world.ContainerItem{{ItemID: stone, Count: 5}},
	}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, "/data modify block 0 100 0 Items[0].Count set from block 1 100 0 Items[0].Count")
	entity, err := w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 1 || entity.Items[0].ItemID != diamond || entity.Items[0].Count != 5 {
		t.Fatalf("target block items after from block = %+v", entity.Items)
	}

	buffer.Reset()
	instance.handleCommand(player, "/data modify entity @e[type=zombie,limit=1] Pos set from entity @s Missing")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "路径不存在") {
		t.Fatalf("missing source path output = %q", output)
	}
	instance.entityMu.Lock()
	x, y, z = zombie.X, zombie.Y, zombie.Z
	instance.entityMu.Unlock()
	if x != 2.5 || y != 100 || z != 2.5 {
		t.Fatalf("failed from must not change the target, got (%v,%v,%v)", x, y, z)
	}

	buffer.Reset()
	instance.handleCommand(player, "/data modify entity @e[type=zombie,limit=1] Pos set from entity @s Pos extra")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "用法") {
		t.Fatalf("malformed from output = %q", output)
	}
}
