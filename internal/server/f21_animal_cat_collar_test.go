//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestF21AnimalCatCollarMetadata 验证 1.21.11 Cat.DATA_COLLAR_COLOR 的索引、
// INT（VarInt）序列化器负载，以及生成/跟踪元数据包含当前颜色。
func TestF21AnimalCatCollarMetadata(t *testing.T) {
	if catCollarMetadataIndex != 22 {
		t.Fatalf("Cat 项圈颜色索引 = %d, want 22", catCollarMetadataIndex)
	}
	want := []byte{
		byte(protocol.PlayPacketIDEntityMetadata),
		42,                     // entity id
		catCollarMetadataIndex, // DATA_COLLAR_COLOR
		1,                      // EntityDataSerializers.INT（VarInt）
		11,                     // blue
		0xFF,
	}
	got := catCollarMetadata(42, 11)
	if !bytes.Equal(got, want) {
		t.Fatalf("项圈颜色包 = %x, want %x", got, want)
	}
	packets := mobMetadataPackets(&mob{ID: 42, Kind: mobCat, Tamed: true, CatCollarColor: 11})
	found := false
	for _, packet := range packets {
		if bytes.Equal(packet, want) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("mobMetadataPackets 缺少猫项圈颜色")
	}

	instance := newHopperTestServer(t)
	cat := instance.addMob(world.DimensionOverworld, mobCat, 8.5, 64, 8.5)
	if cat == nil {
		t.Fatal("生成猫失败")
	}
	if cat.CatCollarColor != catCollarDefaultColor {
		t.Fatalf("新生成猫的项圈颜色 = %d, want 默认 %d",
			cat.CatCollarColor, catCollarDefaultColor)
	}
}

// TestF21AnimalCatCollarDyeInteraction 验证主人用染料右键已驯服猫会消耗染料、
// 更新 DATA_COLLAR_COLOR；非主人不能改色。
func TestF21AnimalCatCollarDyeInteraction(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	cat := instance.addMob(world.DimensionOverworld, mobCat, 8.5, float64(groundY+1), 8.5)
	if cat == nil {
		t.Fatal("生成猫失败")
	}
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	player.name = "F21CatOwner"
	instance.entityMu.Lock()
	cat.Baby = false
	cat.Tamed = true
	cat.Owner = player.name
	cat.CatCollarColor = catCollarDefaultColor
	instance.entityMu.Unlock()

	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:blue_dye", 1))
	f21AnimalInteractMob(t, instance, player, cat.ID)
	instance.entityMu.Lock()
	color := cat.CatCollarColor
	instance.entityMu.Unlock()
	if color != 11 {
		t.Fatalf("蓝染料后期圈颜色 = %d, want 11", color)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("改色成功未消耗染料：%+v", got)
	}
	// 改色后生成/跟踪元数据必须带新颜色。
	if !f21AnimalMetadataContains(mobMetadataPackets(cat), catCollarMetadata(cat.ID, 11)) {
		t.Fatal("改色后 mobMetadataPackets 仍是旧项圈颜色")
	}

	// 非主人（即使已驯服）不能改色，也不消耗染料。
	instance.entityMu.Lock()
	cat.Owner = "SomeoneElse"
	instance.entityMu.Unlock()
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:red_dye", 1))
	f21AnimalInteractMob(t, instance, player, cat.ID)
	instance.entityMu.Lock()
	color = cat.CatCollarColor
	instance.entityMu.Unlock()
	if color != 11 {
		t.Fatalf("非主人改色后项圈颜色 = %d, want 11（不变）", color)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != 1 {
		t.Fatalf("非主人改色消耗了染料：count=%d, want 1", got.Count)
	}
}

// f21AnimalMetadataContains 报告包列表中是否含指定元数据包。
func f21AnimalMetadataContains(packets [][]byte, want []byte) bool {
	for _, packet := range packets {
		if bytes.Equal(packet, want) {
			return true
		}
	}
	return false
}

// TestF21AnimalCatCollarPersistence 验证项圈颜色随 entities.json 往返。
func TestF21AnimalCatCollarPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	cat := first.addMob(world.DimensionOverworld, mobCat, x+1, y, z+1)
	if cat == nil {
		t.Fatal("生成持久化测试猫失败")
	}
	first.entityMu.Lock()
	cat.Baby = false
	cat.Tamed = true
	cat.Owner = "F21CatStore"
	cat.CatCollarColor = 9 // cyan
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	second.entityMu.Lock()
	var restored *mob
	for _, m := range second.mobs {
		if m.Kind == mobCat && m.Tamed {
			restored = m
			break
		}
	}
	var color uint8
	if restored != nil {
		color = restored.CatCollarColor
	}
	second.entityMu.Unlock()
	if restored == nil {
		t.Fatal("猫未从 entities.json 恢复")
	}
	if color != 9 {
		t.Fatalf("恢复的项圈颜色 = %d, want 9", color)
	}
}
