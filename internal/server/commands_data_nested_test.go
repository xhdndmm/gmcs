//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestDataNestedEntityGenericPaths 验证 /data 对实体复合值/列表的通用嵌套
// 路径写入：装备槽物品字段、护甲架 Pose 旋转分量、Mannequin profile 属性值。
func TestDataNestedEntityGenericPaths(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)

	armorStand := instance.addMob(world.DimensionOverworld, mobArmorStand, x, y, z)
	mannequin := instance.addMob(world.DimensionOverworld, mobMannequin, x+1, y, z)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, x+2, y, z)
	if armorStand == nil || mannequin == nil || zombie == nil {
		t.Fatal("生成测试实体失败")
	}

	// Zombie 装备：先 merge Equipment，再通过嵌套路径修改 head.id。
	instance.handleCommand(player, `/data merge entity @e[type=minecraft:zombie,limit=1] {Equipment:{head:{id:"minecraft:iron_helmet",count:1b}}}`)
	diamondHelmet, err := registry.ItemID("minecraft:diamond_helmet")
	if err != nil {
		t.Fatal(err)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @e[type=minecraft:zombie,limit=1] Equipment.head.id set "minecraft:diamond_helmet"`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Equipment.head.id set failed: %q", out)
	}
	instance.entityMu.Lock()
	gotHelmet := zombie.Equipment[protocol.EquipmentHead].ItemID
	instance.entityMu.Unlock()
	if gotHelmet != diamondHelmet {
		t.Fatalf("Equipment.head.id = %d, want diamond_helmet %d", gotHelmet, diamondHelmet)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=minecraft:zombie,limit=1] Equipment.head.id`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "minecraft:diamond_helmet") {
		t.Fatalf("Equipment.head.id get = %q", out)
	}

	// ArmorStand Pose.Head[0]：列表下标 + 嵌套分量。
	instance.handleCommand(player, `/data modify entity @e[type=minecraft:armor_stand,limit=1] Pose.Head[0] set 15f`)
	instance.entityMu.Lock()
	headX := armorStand.ArmorStandPose[0][0]
	instance.entityMu.Unlock()
	if headX != 15 {
		t.Fatalf("Pose.Head[0] = %v, want 15", headX)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @e[type=minecraft:armor_stand,limit=1] Pose.Head[0]`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "15") {
		t.Fatalf("Pose.Head[0] get = %q", out)
	}

	// Mannequin profile.properties[0].value。
	instance.handleCommand(player, `/data modify entity @e[type=minecraft:mannequin,limit=1] profile set {name:"Steve",properties:[{name:"textures",value:"aaa"}]}`)
	instance.handleCommand(player, `/data modify entity @e[type=minecraft:mannequin,limit=1] profile.properties[0].value set "bbb"`)
	instance.entityMu.Lock()
	props := mannequin.mannequinProfileProperties()
	instance.entityMu.Unlock()
	if len(props) != 1 || props[0].Value != "bbb" {
		t.Fatalf("profile.properties[0].value = %+v, want bbb", props)
	}

	// 路径不存在/类型不匹配必须明确报错。
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @e[type=minecraft:armor_stand,limit=1] Pose.Missing set 1f`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "未知 Pose") {
		t.Fatalf("missing nested path should fail: %q", out)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @e[type=minecraft:armor_stand,limit=1] Pose.Head.Nope set 1f`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "未知 Pose") &&
		!strings.Contains(out, "路径需要复合值") && !strings.Contains(out, "暂不支持") &&
		!strings.Contains(out, "路径不存在") {
		t.Fatalf("non-compound nested path should fail: %q", out)
	}
}
