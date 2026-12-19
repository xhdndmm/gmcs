//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// TestC2AdvFilledBucketTrigger 验证空桶装水/岩浆时触发 filled_bucket 并匹配
// 物品谓词；不匹配的桶类型不授予。
func TestC2AdvFilledBucketTrigger(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "AdvBucket")
	defer conn.Close()
	player := findSession(t, instance, "AdvBucket")
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"c2/data/test/advancement/fill_water.json": `{
  "criteria": {"filled": {
    "trigger": "minecraft:filled_bucket",
    "conditions": {"item": {"items": "minecraft:water_bucket"}}
  }}
}`,
		"c2/data/test/advancement/fill_lava.json": `{
  "criteria": {"filled": {
    "trigger": "minecraft:filled_bucket",
    "conditions": {"item": {"items": "minecraft:lava_bucket"}}
  }}
}`,
	})
	w := instance.testWorld()
	water, ok := registry.BlockStateIDs["minecraft:water"]
	if !ok {
		t.Fatal("缺少水方块状态")
	}
	x, y, z := 8, 100, 8
	if !w.SetBlock(x, y, z, water) {
		t.Fatal("放置水失败")
	}
	bucketStack := testStack(t, "minecraft:bucket", 1)
	player.inventory.Set(player.selectedHotbarSlot(), bucketStack)
	if !instance.tryUseBucket(player, w, protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}) {
		t.Fatal("空桶装水未被处理")
	}
	if !instance.advancementCompleted(player, "test:fill_water") {
		t.Fatal("装水应完成 filled_bucket 水桶条件")
	}
	if instance.advancementCompleted(player, "test:fill_lava") {
		t.Fatal("装水不应完成岩浆桶条件")
	}
}
