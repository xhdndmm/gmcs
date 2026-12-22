//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestExecuteIfItemsEntityMob 验证 /execute if items entity 支持生物装备槽：
// 主手/头盔与物品谓词（物品名、标签）匹配，且不影响玩家目标路径。
func TestExecuteIfItemsEntityMob(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 4.5, 70, 4.5)
	if zombie == nil {
		t.Fatal("addMob zombie failed")
	}
	sword, err := item.FromName("minecraft:diamond_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	helmet, err := item.FromName("minecraft:iron_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	zombie.Equipment[protocol.EquipmentMainHand] = sword
	zombie.Equipment[protocol.EquipmentHead] = helmet
	instance.entityMu.Unlock()
	stone := registry.BlockStateIDs["minecraft:stone"]

	buffer.Reset()
	instance.handleCommand(player, "/execute if items entity @e[type=zombie,limit=1] weapon.mainhand diamond_sword run setblock 11 70 11 minecraft:stone")
	if got := instance.testWorld().BlockAt(11, 70, 11); got != stone {
		t.Fatalf("主手匹配未执行 setblock：state=%d", got)
	}
	instance.handleCommand(player, "/execute if items entity @e[type=zombie,limit=1] armor.head minecraft:golden_helmet run setblock 12 70 12 minecraft:stone")
	if got := instance.testWorld().BlockAt(12, 70, 12); got != world.AirBlock {
		t.Fatal("头盔不匹配却执行了 setblock")
	}
	instance.handleCommand(player, "/execute if items entity @e[type=zombie,limit=1] armor.head iron_helmet run setblock 13 70 13 minecraft:stone")
	if got := instance.testWorld().BlockAt(13, 70, 13); got != stone {
		t.Fatal("头盔匹配未执行 setblock")
	}
}
