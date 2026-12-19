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

// TestBreedingVariantInheritanceRules 验证 Axolotl、MushroomCow 与 Llama
// 的繁殖变体/强度遗传规则与原版反编译一致：
//   - Axolotl：1/1200 概率蓝色，否则 50% 继承父母之一；
//   - MushroomCow：同色 1/1024 概率翻转，否则 50% 继承父母之一；
//   - Llama：1..max(父母强度) 均匀 + 3% 额外 +1，最终夹到 1..5。
func TestBreedingVariantInheritanceRules(t *testing.T) {
	instance := newHopperTestServer(t)
	axMother := &mob{Kind: mobAxolotl, AxolotlVariant: 1}
	axFather := &mob{Kind: mobAxolotl, AxolotlVariant: 2}
	sawBlue := false
	for seed := uint64(0); seed < 20000; seed++ {
		instance.randState.Store(seed)
		got := instance.axolotlOffspringVariant(axMother, axFather)
		switch got {
		case axolotlVariantBlue:
			sawBlue = true
		case 1, 2:
		default:
			t.Fatalf("seed %d: axolotl 子代变体 = %d, want 1/2/4", seed, got)
		}
	}
	if !sawBlue {
		t.Fatal("20000 个种子中未出现 1/1200 蓝色变体")
	}

	redMother := &mob{Kind: mobMooshroom, MooshroomVariant: 0}
	redFather := &mob{Kind: mobMooshroom, MooshroomVariant: 0}
	sawFlip := false
	for seed := uint64(0); seed < 20000; seed++ {
		instance.randState.Store(seed)
		got := instance.mooshroomOffspringVariant(redMother, redFather)
		switch got {
		case 0:
		case 1:
			sawFlip = true
		default:
			t.Fatalf("seed %d: mooshroom 子代变体越界 %d", seed, got)
		}
	}
	if !sawFlip {
		t.Fatal("20000 个种子中未出现 1/1024 红转棕")
	}
	brownFather := &mob{Kind: mobMooshroom, MooshroomVariant: 1}
	for seed := uint64(0); seed < 200; seed++ {
		instance.randState.Store(seed)
		got := instance.mooshroomOffspringVariant(redMother, brownFather)
		if got != 0 && got != 1 {
			t.Fatalf("seed %d: 异色父母 mooshroom 子代变体 = %d", seed, got)
		}
	}

	llama1, llama2 := &mob{LlamaStrength: 1}, &mob{LlamaStrength: 1}
	sawBonus := false
	for seed := uint64(0); seed < 20000; seed++ {
		instance.randState.Store(seed)
		got := instance.llamaOffspringStrength(llama1, llama2)
		switch got {
		case 1:
		case 2:
			sawBonus = true
		default:
			t.Fatalf("seed %d: 羊驼强度 = %d, want 1 或 2", seed, got)
		}
	}
	if !sawBonus {
		t.Fatal("20000 个种子中未出现羊驼 3% 额外强度")
	}
	llama5a, llama5b := &mob{LlamaStrength: 5}, &mob{LlamaStrength: 5}
	for seed := uint64(0); seed < 500; seed++ {
		instance.randState.Store(seed)
		got := instance.llamaOffspringStrength(llama5a, llama5b)
		if got < 1 || got > 5 {
			t.Fatalf("seed %d: 羊驼强度夹取失败 %d", seed, got)
		}
	}
}

// TestAxolotlMooshroomVariantMetadataAndPersistence 验证美西螈/哞菇变体：
// 元数据索引 17 的 VarInt 同步、entities.json 往返与旧存档默认值。
func TestAxolotlMooshroomVariantMetadataAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	axolotl := first.addMob(world.DimensionOverworld, mobAxolotl, x, y, z)
	mooshroom := first.addMob(world.DimensionOverworld, mobMooshroom, x+2, y, z)
	if axolotl == nil || mooshroom == nil {
		t.Fatal("生成美西螈/哞菇失败")
	}
	if axolotl.AxolotlVariant == axolotlVariantBlue {
		t.Fatal("自然生成的美西螈不应是蓝色变体")
	}
	if mooshroom.MooshroomVariant != 0 {
		t.Fatal("自然生成的哞菇默认应为红色")
	}
	axolotl.AxolotlVariant = axolotlVariantBlue
	mooshroom.MooshroomVariant = 1
	axolotl.PersistenceRequired, mooshroom.PersistenceRequired = true, true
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
	defer func() { _ = second.testWorld().Close() }()
	var restoredAxolotl, restoredMooshroom *mob
	second.entityMu.Lock()
	for _, m := range second.mobs {
		switch m.Kind {
		case mobAxolotl:
			restoredAxolotl = m
		case mobMooshroom:
			restoredMooshroom = m
		}
	}
	second.entityMu.Unlock()
	if restoredAxolotl == nil || restoredMooshroom == nil {
		t.Fatal("重启后未恢复美西螈/哞菇")
	}
	if restoredAxolotl.AxolotlVariant != axolotlVariantBlue ||
		restoredMooshroom.MooshroomVariant != 1 {
		t.Fatalf("恢复的变体 = axolotl %d / mooshroom %d, want 4/1",
			restoredAxolotl.AxolotlVariant, restoredMooshroom.MooshroomVariant)
	}
	wantAxolotl := protocol.EncodeEntityMetadataVarInt(restoredAxolotl.ID,
		protocol.EntityMetadataAxolotlVariantIndex, axolotlVariantBlue)
	if !metadataPacketsContain(restoredAxolotl, wantAxolotl) {
		t.Fatalf("美西螈元数据缺少 DATA_VARIANT_ID=%d", axolotlVariantBlue)
	}
	wantMooshroom := protocol.EncodeEntityMetadataVarInt(restoredMooshroom.ID,
		protocol.EntityMetadataMooshroomVariantIndex, 1)
	if !metadataPacketsContain(restoredMooshroom, wantMooshroom) {
		t.Fatal("哞菇元数据缺少 DATA_TYPE_ID=1")
	}
}

func metadataPacketsContain(m *mob, want []byte) bool {
	for _, packet := range mobMetadataPackets(m) {
		if bytes.Equal(packet, want) {
			return true
		}
	}
	return false
}

// TestBreedPartnerPriorityFilters 验证求偶目标选择只接受同类、同维度、
// 成年且同样处于求偶状态的生物，并在多个候选中选择最近者。对应原版
// Animal.findNearestMate 的 canMate 过滤与最近距离选择。
func TestBreedPartnerPriorityFilters(t *testing.T) {
	instance := newVillagerProfessionTestServer(t)
	dim := world.DimensionOverworld
	x, y, z := instance.spawnPositionFor(dim)

	target := instance.addMob(dim, mobCow, x, y, z)
	nearLove := instance.addMob(dim, mobCow, x+2, y, z)
	farLove := instance.addMob(dim, mobCow, x+5, y, z)
	babyLove := instance.addMob(dim, mobCow, x+1, y, z)
	wrongKind := instance.addMob(dim, mobPig, x+0.5, y, z)

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	target.Baby = false
	target.AgeTicks = 0
	target.LoveTicks = mobLoveTicks
	nearLove.Baby = false
	nearLove.AgeTicks = 0
	nearLove.LoveTicks = mobLoveTicks
	farLove.Baby = false
	farLove.AgeTicks = 0
	farLove.LoveTicks = mobLoveTicks
	babyLove.Baby = true
	babyLove.LoveTicks = mobLoveTicks
	wrongKind.Baby = false
	wrongKind.AgeTicks = 0
	wrongKind.LoveTicks = mobLoveTicks

	if partner := instance.findBreedPartnerLocked(target); partner != nearLove {
		gotKind := mobKind(0)
		if partner != nil {
			gotKind = partner.Kind
		}
		t.Fatalf("求偶目标 = kind %q (ID %v), want nearest same-kind adult cow ID %d",
			mobKinds[gotKind].name, partner, nearLove.ID)
	}
	// 最近候选不再求偶时必须跳过它选择次近的同类。
	nearLove.LoveTicks = 0
	if partner := instance.findBreedPartnerLocked(target); partner != farLove {
		t.Fatalf("跳过不处于求偶状态的候选失败：partner=%v want ID %d", partner, farLove.ID)
	}
	// 8 格以外的候选不可选。
	farLove.X = target.X + 9
	if partner := instance.findBreedPartnerLocked(target); partner != nil {
		t.Fatalf("8 格外的候选被选中：%v", partner)
	}
}
