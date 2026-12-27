//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestBabyMobMetadataAndPersistence 验证幼年标记的元数据包与存档往返。
func TestBabyMobMetadataAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	m := first.addMob(world.DimensionOverworld, mobCow, x+1, y, z+1)
	m.Baby = true
	m.AgeTicks = 1234
	packets := mobMetadataPackets(m)
	found := false
	for _, packet := range packets {
		// Set Entity Data：包 ID、实体 ID、索引 16、类型 8（boolean）、值 1。
		_, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			continue
		}
		_, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			continue
		}
		offset += size
		if packet[offset] != protocol.EntityMetadataAgeableBabyIndex {
			continue
		}
		found = true
	}
	if !found {
		t.Fatal("幼年生物缺少 Baby 元数据包")
	}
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
	var restored *mob
	second.entityMu.Lock()
	for _, candidate := range second.mobs {
		if candidate.Kind == mobCow {
			restored = candidate
		}
	}
	second.entityMu.Unlock()
	if restored == nil {
		t.Fatal("幼年牛未恢复")
	}
	if !restored.Baby || restored.AgeTicks != 1234 {
		t.Fatalf("恢复的幼年状态 = baby:%v age:%d", restored.Baby, restored.AgeTicks)
	}
}

// TestWitherSkeletonNetherMob 验证凋灵骷髅注册、属性与下界生成列表。
func TestWitherSkeletonNetherMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	if _, ok := instance.mobTypeIDs[mobWitherSkeleton]; !ok {
		t.Fatal("缺少凋灵骷髅实体类型")
	}
	stats := mobKinds[mobWitherSkeleton]
	if stats.name != "minecraft:wither_skeleton" || !stats.fireImmune || stats.damage != 4 {
		t.Fatalf("凋灵骷髅属性 = %+v", stats)
	}
	kind, ok := instance.pickSpawnKind(world.DimensionNether, true)
	if !ok {
		t.Fatal("下界没有可生成的敌对生物")
	}
	switch kind {
	case mobWitherSkeleton, mobMagmaCube, mobPiglin, mobHoglin, mobZoglin, mobBlaze, mobGhast:
	default:
		t.Fatalf("下界敌对生成种类 = %v", mobKinds[kind].name)
	}
	kind, ok = instance.pickSpawnKind(world.DimensionEnd, true)
	if !ok || kind != mobEnderman {
		t.Fatalf("末地敌对生成种类 = %v (ok=%v)", kind, ok)
	}
}
