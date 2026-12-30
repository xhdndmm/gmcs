//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 熊猫隐藏基因、喷嚏与坐下/仰卧状态测试。

// pandaMetadataByte 从 mobMetadataPackets 的结果里查找指定字节元数据索引。
// 只对目标索引调用 metadataByteValue，避免它遇到其他类型的元数据包。
func pandaMetadataByte(t *testing.T, packets [][]byte, wantIndex uint8) (byte, bool) {
	t.Helper()
	for _, packet := range packets {
		_, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatal(err)
		}
		_, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatal(err)
		}
		offset += size
		if offset >= len(packet) || packet[offset] != wantIndex {
			continue
		}
		return metadataByteValue(t, packet, wantIndex), true
	}
	return 0, false
}

// pandaSeedForModulus 返回使 nextRandom()%modulus==0 的随机种子。
// 调用后 randState 停在种子被消耗后的状态，测试再写入同一个种子即可复现。
func pandaSeedForModulus(t *testing.T, instance *Server, modulus uint64) uint64 {
	t.Helper()
	for seed := uint64(0); seed < 1<<20; seed++ {
		instance.randState.Store(seed)
		if instance.nextRandom()%modulus == 0 {
			return seed
		}
	}
	t.Fatalf("未找到 %% %d == 0 的随机种子", modulus)
	return 0
}

func TestPandaMetadataIndices(t *testing.T) {
	if protocol.EntityMetadataPandaSneezeTimeIndex != 18 ||
		protocol.EntityMetadataPandaMainGeneIndex != 20 ||
		protocol.EntityMetadataPandaHiddenGeneIndex != 21 ||
		protocol.EntityMetadataPandaFlagsIndex != 22 {
		t.Fatalf("熊猫元数据索引 = sneeze:%d main:%d hidden:%d flags:%d, want 18/20/21/22",
			protocol.EntityMetadataPandaSneezeTimeIndex, protocol.EntityMetadataPandaMainGeneIndex,
			protocol.EntityMetadataPandaHiddenGeneIndex, protocol.EntityMetadataPandaFlagsIndex)
	}
}

// TestPandaHiddenGeneMetadataAndPersistence 验证隐藏基因随生成元数据下发，
// 且存档往返不丢失。
func TestPandaHiddenGeneMetadataAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	panda := first.addMob(world.DimensionOverworld, mobPanda, x+1, y, z+1)
	if panda == nil {
		t.Fatal("生成熊猫失败")
	}
	first.entityMu.Lock()
	panda.PandaVariant = pandaGeneBrown
	panda.PandaHiddenVariant = pandaGeneWeak
	panda.PandaFlags = pandaFlagSitting
	panda.NoAI = true
	panda.PersistenceRequired = true
	first.entityMu.Unlock()

	packets := mobMetadataPackets(panda)
	if got, ok := pandaMetadataByte(t, packets, protocol.EntityMetadataPandaMainGeneIndex); !ok || got != pandaGeneBrown {
		t.Fatalf("主基因元数据 = %d (present=%v), want %d", got, ok, pandaGeneBrown)
	}
	if got, ok := pandaMetadataByte(t, packets, protocol.EntityMetadataPandaHiddenGeneIndex); !ok || got != pandaGeneWeak {
		t.Fatalf("隐藏基因元数据 = %d (present=%v), want %d", got, ok, pandaGeneWeak)
	}
	if got, ok := pandaMetadataByte(t, packets, protocol.EntityMetadataPandaFlagsIndex); !ok || got != pandaFlagSitting {
		t.Fatalf("标志元数据 = %d (present=%v), want %d", got, ok, pandaFlagSitting)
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
		if candidate.Kind == mobPanda {
			restored = candidate
		}
	}
	second.entityMu.Unlock()
	if restored == nil {
		t.Fatal("熊猫未从存档恢复")
	}
	if restored.PandaVariant != pandaGeneBrown || restored.PandaHiddenVariant != pandaGeneWeak {
		t.Fatalf("恢复的熊猫基因 = 主 %d/隐藏 %d, want %d/%d",
			restored.PandaVariant, restored.PandaHiddenVariant, pandaGeneBrown, pandaGeneWeak)
	}
}

// TestPandaGeneRandomMapping 验证 Panda.Gene.getRandom 的 1/16 权重表。
func TestPandaGeneRandomMapping(t *testing.T) {
	cases := []struct {
		roll uint64
		want uint8
	}{
		{0, pandaGeneLazy}, {1, pandaGeneWorried}, {2, pandaGenePlayful},
		{3, pandaGeneWeak}, {4, pandaGeneAggressive},
		{5, pandaGeneWeak}, {8, pandaGeneWeak},
		{9, pandaGeneBrown}, {10, pandaGeneBrown},
		{11, pandaGeneNormal}, {15, pandaGeneNormal}, {16, pandaGeneLazy},
	}
	for _, tc := range cases {
		if got := pandaGeneFromRoll(tc.roll); got != tc.want {
			t.Fatalf("pandaGeneFromRoll(%d) = %d, want %d", tc.roll, got, tc.want)
		}
	}
}

// TestPandaOffspringGenesUseParentGenes 验证子代主/隐藏基因来自父母
// 主/隐藏基因的组合（原版 setGenesFromParents 的四种组合）。
func TestPandaOffspringGenesUseParentGenes(t *testing.T) {
	instance := newHopperTestServer(t)
	mother := &mob{Kind: mobPanda, PandaVariant: pandaGeneBrown, PandaHiddenVariant: pandaGeneLazy}
	father := &mob{Kind: mobPanda, PandaVariant: pandaGeneWorried, PandaHiddenVariant: pandaGeneAggressive}
	want := map[[2]uint8]bool{
		{pandaGeneBrown, pandaGeneWorried}:    false,
		{pandaGeneBrown, pandaGeneAggressive}: false,
		{pandaGeneWorried, pandaGeneLazy}:     false,
		{pandaGeneAggressive, pandaGeneLazy}:  false,
	}
	for seed := uint64(0); seed < 20000; seed++ {
		instance.randState.Store(seed)
		main, hidden := instance.pandaOffspringGenes(mother, father)
		if main > pandaGeneAggressive || hidden > pandaGeneAggressive {
			t.Fatalf("子代基因越界：%d/%d", main, hidden)
		}
		if _, ok := want[[2]uint8{main, hidden}]; ok {
			want[[2]uint8{main, hidden}] = true
		}
	}
	for pair, seen := range want {
		if !seen {
			t.Fatalf("20000 个种子里没有出现父母基因组合 %v", pair)
		}
	}
}

// TestPandaBreedingInheritsGenes 验证繁殖生成的幼年熊猫在 Add Entity 元数据
// 前就带有继承的主/隐藏基因。
func TestPandaBreedingInheritsGenes(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	mother := instance.addMob(world.DimensionOverworld, mobPanda, 8.5, float64(groundY+1), 8.5)
	father := instance.addMob(world.DimensionOverworld, mobPanda, 9.1, float64(groundY+1), 8.5)
	if mother == nil || father == nil {
		t.Fatal("生成熊猫父母失败")
	}
	instance.entityMu.Lock()
	mother.Baby, father.Baby = false, false
	mother.PandaVariant, mother.PandaHiddenVariant = pandaGeneBrown, pandaGeneLazy
	father.PandaVariant, father.PandaHiddenVariant = pandaGeneWorried, pandaGeneAggressive
	mother.LoveTicks, father.LoveTicks = mobLoveTicks, mobLoveTicks
	mother.BreedCooldown, father.BreedCooldown = 0, 0
	mother.NoAI, father.NoAI = false, false
	mother.PersistenceRequired, father.PersistenceRequired = true, true
	instance.entityMu.Unlock()

	// 选择会让第一只求偶熊猫继承 brown/lazy 与 worried/aggressive 中
	// 特定组合的种子；tickMobs 在此之前不会消耗随机数。
	seed := uint64(0)
	for ; seed < 1<<20; seed++ {
		instance.randState.Store(seed)
		if main, hidden := instance.pandaOffspringGenes(mother, father); main == pandaGeneBrown && hidden == pandaGeneWorried {
			break
		}
	}
	if seed == 1<<20 {
		t.Fatal("未找到产生目标基因组合的随机种子")
	}
	instance.randState.Store(seed)
	instance.tickMobs(nil)

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var baby *mob
	for _, candidate := range instance.mobs {
		if candidate.Kind == mobPanda && candidate != mother && candidate != father {
			baby = candidate
		}
	}
	if baby == nil {
		t.Fatal("繁殖没有生成幼年熊猫")
	}
	// tickMobs 遍历 map 选择求偶对象，父母作为 pandaOffspringGenes 的
	// mother/father 参数顺序可能与测试预计算时相反；原版本身也有 50%
	// 交换亲代提供主/隐藏基因，因此两种有序组合都合法。
	inherited := (baby.PandaVariant == pandaGeneBrown && baby.PandaHiddenVariant == pandaGeneWorried) ||
		(baby.PandaVariant == pandaGeneWorried && baby.PandaHiddenVariant == pandaGeneBrown)
	if !baby.Baby || !inherited {
		t.Fatalf("幼年熊猫 = baby:%v 主:%d 隐藏:%d, want true 且基因为 brown/worried 或 worried/brown",
			baby.Baby, baby.PandaVariant, baby.PandaHiddenVariant)
	}
	if packets := mobMetadataPackets(baby); len(packets) == 0 {
		t.Fatal("幼年熊猫没有元数据包")
	} else if got, ok := pandaMetadataByte(t, packets, protocol.EntityMetadataPandaHiddenGeneIndex); !ok || got != baby.PandaHiddenVariant {
		t.Fatalf("幼年熊猫隐藏基因元数据 = %d (present=%v), want %d", got, ok, baby.PandaHiddenVariant)
	}
}

// TestPandaSittingByThunder 验证 worried 熊猫在雷雨中坐下、放晴后站起。
func TestPandaSittingByThunder(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 10, 10, 6)
	panda := instance.addMob(world.DimensionOverworld, mobPanda, 10.5, float64(groundY+1), 10.5)
	if panda == nil {
		t.Fatal("生成熊猫失败")
	}
	instance.entityMu.Lock()
	panda.PandaVariant = pandaGeneWorried
	panda.NoAI = true
	panda.PersistenceRequired = true
	instance.entityMu.Unlock()

	instance.weather.thundering = true
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	sitting := panda.PandaFlags&pandaFlagSitting != 0
	instance.entityMu.Unlock()
	if !sitting {
		t.Fatal("雷雨中没有坐下")
	}

	instance.weather.thundering = false
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	sitting = panda.PandaFlags&pandaFlagSitting != 0
	instance.entityMu.Unlock()
	if sitting {
		t.Fatal("放晴后仍然坐着")
	}
}

// TestPandaLazyOnBack 验证 lazy 熊猫随机仰卧，并在结束概率命中后进入冷却。
func TestPandaLazyOnBack(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 12, 12, 6)
	panda := instance.addMob(world.DimensionOverworld, mobPanda, 12.5, float64(groundY+1), 12.5)
	if panda == nil {
		t.Fatal("生成熊猫失败")
	}
	instance.entityMu.Lock()
	panda.PandaVariant = pandaGeneLazy
	panda.NoAI = true
	panda.PersistenceRequired = true
	instance.entityMu.Unlock()

	instance.randState.Store(pandaSeedForModulus(t, instance, pandaOnBackChance))
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	onBack := panda.PandaFlags&pandaFlagOnBack != 0
	instance.entityMu.Unlock()
	if !onBack {
		t.Fatal("lazy 熊猫没有随机仰卧")
	}

	instance.randState.Store(pandaSeedForModulus(t, instance, pandaOnBackStopChance))
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	onBack = panda.PandaFlags&pandaFlagOnBack != 0
	cooldown := panda.PandaOnBackCooldown
	instance.entityMu.Unlock()
	if onBack {
		t.Fatal("仰卧结束后标志仍然置位")
	}
	if cooldown != pandaOnBackCooldownTicks {
		t.Fatalf("仰卧冷却 = %d, want %d", cooldown, pandaOnBackCooldownTicks)
	}
}

// TestPandaSneezeDropAndNearbyReaction 验证喷嚏结束清除标志、惊吓附近成年
// 熊猫跳跃，并按 1/700 掉落 slime_ball。
func TestPandaSneezeDropAndNearbyReaction(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 14, 14, 6)
	baby := instance.addMob(world.DimensionOverworld, mobPanda, 14.5, float64(groundY+1), 14.5)
	nearby := instance.addMob(world.DimensionOverworld, mobPanda, 16.5, float64(groundY+1), 14.5)
	far := instance.addMob(world.DimensionOverworld, mobPanda, 40.5, float64(groundY+1), 40.5)
	if baby == nil || nearby == nil || far == nil {
		t.Fatal("生成熊猫失败")
	}
	instance.entityMu.Lock()
	for _, panda := range []*mob{baby, nearby, far} {
		panda.NoAI = true
		panda.PersistenceRequired = true
		panda.PandaVariant = pandaGeneNormal
	}
	baby.Baby = true
	baby.PandaFlags = pandaFlagSneezing
	baby.PandaSneezeTicks = pandaSneezeTicks
	instance.entityMu.Unlock()

	instance.randState.Store(pandaSeedForModulus(t, instance, pandaSneezeSlimeRolls))
	instance.tickMobs(nil)

	instance.entityMu.Lock()
	sneezing := baby.PandaFlags&pandaFlagSneezing != 0
	hop := nearby.PandaHopVelocity
	farHop := far.PandaHopVelocity
	instance.entityMu.Unlock()
	if sneezing {
		t.Fatal("喷嚏结束后标志仍然置位")
	}
	if hop <= 0 {
		t.Fatal("附近成年熊猫没有受到喷嚏惊吓跳跃")
	}
	if farHop != 0 {
		t.Fatal("范围外的熊猫不应受到喷嚏惊吓")
	}

	slimeID, err := registry.ItemID("minecraft:slime_ball")
	if err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	foundSlime := false
	for _, entity := range instance.items {
		if entity.Stack.ItemID == slimeID {
			foundSlime = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !foundSlime {
		t.Fatal("喷嚏没有按 1/700 掉落 slime_ball")
	}
}

// TestGoatRamStateMachineParrotNaturalShoulderAndPandaSingleParent 验证：
// 1. 山羊完整冲撞状态机（普通/尖叫山羊音效与 100–300 冷却、超时中止）；
// 2. 鹦鹉 LandOnOwnersShoulderGoal 自然落肩、20 tick 重试冷却、下肩 100 tick 冷却与肩部环境音；
// 3. 熊猫单亲繁殖路径 pandaOffspringGenes(mother, nil)。
func TestGoatRamStateMachineParrotNaturalShoulderAndPandaSingleParent(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()
	x, groundY, z := farmTestSpot(t, instance)
	y := float64(groundY + 1)

	// 1) 山羊尖叫音效、100–300 冷却与冲撞超时中止
	goat := instance.addMob(world.DimensionOverworld, mobGoat, float64(x), y, float64(z))
	goat.GoatScreaming = true
	if got := goatRamPrepareSoundName(goat); got != "minecraft:entity.goat.screaming.prepare_ram" {
		t.Fatalf("screaming prepare sound = %q", got)
	}
	if got := goatRamImpactSoundName(goat); got != "minecraft:entity.goat.screaming.ram_impact" {
		t.Fatalf("screaming impact sound = %q", got)
	}
	for i := 0; i < 20; i++ {
		cd := instance.goatRamCooldownTicksFor(goat)
		if cd < goatScreamingRamCooldownMinTicks || cd > goatScreamingRamCooldownMaxTicks {
			t.Fatalf("screaming cooldown = %d, want [%d,%d]", cd, goatScreamingRamCooldownMinTicks, goatScreamingRamCooldownMaxTicks)
		}
	}
	tr := goatRamStep(w, goat, 5.0, y, true)
	if !tr.started || !goat.Ramming {
		t.Fatal("goat should start ramming at 5 blocks")
	}
	goat.RamChargeTicks = goatRamPrepareTicks + goatRamMaxChargeTicks
	tr = goatRamStep(w, goat, 5.0, y, true)
	if !tr.stopped || goat.Ramming {
		t.Fatal("goat ram should stop after exceeding max charge ticks")
	}

	// 2) 鹦鹉自然落肩 + 20/100 tick 冷却 + 肩部环境音
	var ownerBuf bytes.Buffer
	owner := &session{server: instance, writer: &ownerBuf, name: "ParrotOwner", entityID: 201, uuid: [16]byte{9}}
	owner.joined.Store(true)
	owner.setDimension(world.DimensionOverworld)
	owner.setPlayerPosition(float64(x)+2, y, float64(z), 0, 0)
	instance.mu.Lock()
	instance.players[owner.uuid] = owner
	instance.mu.Unlock()

	parrot := instance.addMob(world.DimensionOverworld, mobParrot, float64(x)+2.5, y, float64(z))
	parrot.Tamed = true
	parrot.Owner = owner.name
	// 主人潜行时不可落肩，进入 20 tick 重试冷却
	owner.sneaking = true
	instance.tickMobs(instance.playerSnapshot())
	if parrot.ParrotShoulderCooldown != parrotShoulderRetryCooldown {
		t.Fatalf("sneaking retry cooldown = %d, want %d", parrot.ParrotShoulderCooldown, parrotShoulderRetryCooldown)
	}
	// 取消潜行并清零冷却：自然落肩
	owner.sneaking = false
	parrot.ParrotShoulderCooldown = 0
	instance.tickMobs(instance.playerSnapshot())
	_, _, hasLeft, hasRight := shoulderParrotVariants(owner)
	if !hasLeft && !hasRight {
		t.Fatal("parrot should naturally perch on owner's shoulder")
	}
	// 肩部环境音触发（80 tick 周期）
	ownerBuf.Reset()
	instance.worldAge.Store(shoulderParrotAmbientTicks)
	instance.tickPlayerShoulders([]*session{owner})
	if ownerBuf.Len() == 0 {
		t.Fatal("expected shoulder parrot ambient sound / resync packet")
	}
	// 下肩重生后应带 100 tick 冷却
	if !instance.dismountShoulderParrots(owner) {
		t.Fatal("expected dismountShoulderParrots to succeed")
	}
	var foundRespawned bool
	instance.entityMu.Lock()
	for _, m := range instance.mobs {
		if m.Kind == mobParrot && m.Owner == owner.name {
			foundRespawned = true
			if m.ParrotShoulderCooldown != parrotShoulderDismountCooldown {
				instance.entityMu.Unlock()
				t.Fatalf("dismounted parrot cooldown = %d, want %d", m.ParrotShoulderCooldown, parrotShoulderDismountCooldown)
			}
		}
	}
	instance.entityMu.Unlock()
	if !foundRespawned {
		t.Fatal("expected dismounted parrot to respawn in world")
	}

	// 3) 熊猫单亲繁殖路径（mother != nil, father == nil）
	mother := &mob{Kind: mobPanda, PandaVariant: pandaGeneBrown, PandaHiddenVariant: pandaGeneBrown}
	var inheritedCount int
	for i := 0; i < 64; i++ {
		main, hidden := instance.pandaOffspringGenes(mother, nil)
		if main == pandaGeneBrown || hidden == pandaGeneBrown {
			inheritedCount++
		}
	}
	if inheritedCount < 50 {
		t.Fatalf("single-parent panda offspring should inherit mother's gene in most rolls, got %d/64", inheritedCount)
	}
}
