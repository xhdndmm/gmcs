//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f21AITestServer 启动一台手工 tick 的测试服务器，并在出生点前方清出一段
// 平坦走廊（halfWidth=1，长度 length），便于箭矢/视线用例稳定命中。
func f21AITestServer(t *testing.T, name string, spawnMonsters bool, length int) (*Server, *session, float64, float64, float64) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = spawnMonsters
	// 增援落点在 7–40 格，MaxMobs 需要给测试预留空间。
	cfg.MaxMobs = 64
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, length)
	return instance, player, px, py, pz
}

// f21AIWitchState 一次性读取女巫自饮状态（避免逐字段加锁）。
func f21AIWitchState(instance *Server, witch *mob) (drinkTicks int, potionID int32) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return witch.WitchDrinkTicks, witch.WitchPotionID
}

// f21AIWitchEffect 读取女巫身上某效果的激活状态与剩余时长。
func f21AIWitchEffect(instance *Server, witch *mob, id int32) (bool, int32) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	effect := witch.Effects[id]
	return effect.active, effect.duration
}

// TestF21AIWitchDrinksSwiftnessAtDistantTarget 覆盖原版 daj.d_() 自饮药水的
// 第 4 分支：nextFloat()<0.5、有目标、无速度效果且 target.distanceToSqr
// >121 时喝迅捷。测试把玩家放在 13 格（169 > 121）并保持女巫静止，直到
// 随机分支命中；同时验证饮用期间锁定的药水与结束后的速度效果时长。
func TestF21AIWitchDrinksSwiftnessAtDistantTarget(t *testing.T) {
	instance, player, px, py, pz := f21AITestServer(t, "F21AIWitchSwift", false, 15)
	witch := instance.addMob(world.DimensionOverworld, mobWitch, px, py, pz)
	if witch == nil {
		t.Fatal("生成女巫失败")
	}
	instance.entityMu.Lock()
	witch.NoAI = true
	instance.entityMu.Unlock()
	// 13 格：distanceToSqr = 169 > 121，且仍在女巫 16 格索敌范围内。
	player.setPlayerPosition(px, py, pz+13, 180, 0)

	const limit = 400
	started := false
	for i := 0; i < limit; i++ {
		instance.tick()
		if ticks, _ := f21AIWitchState(instance, witch); ticks > 0 {
			started = true
			break
		}
	}
	if !started {
		t.Fatalf("女巫在 %d tick 内没有开始饮用迅捷药水", limit)
	}
	beforeTicks, beforePotion := f21AIWitchState(instance, witch)
	if want := int32(registry.PotionSwiftness + 1); beforePotion != want {
		t.Fatalf("自饮药水 = %d, 期望迅捷 %d", beforePotion, want)
	}
	// 饮用期间不重新选择药水。
	instance.tick()
	afterTicks, afterPotion := f21AIWitchState(instance, witch)
	if afterTicks != beforeTicks-1 || afterPotion != beforePotion {
		t.Fatalf("饮用状态异常：ticks %d->%d, potion %d->%d",
			beforeTicks, afterTicks, beforePotion, afterPotion)
	}
	for i := 0; i < witchDrinkTicks+1; i++ {
		instance.tick()
		if ticks, _ := f21AIWitchState(instance, witch); ticks == 0 {
			break
		}
	}
	active, duration := f21AIWitchEffect(instance, witch, registry.MobEffectSpeed)
	if !active || duration != 3600 {
		t.Fatalf("迅捷效果 active=%v duration=%d, 期望 active 且 3600", active, duration)
	}
}

// TestF21AIArrowTriggersZombieReinforcementOnHard 覆盖箭矢命中僵尸时的
// Zombie.hurtServer 增援路径：普通难度不生成；困难难度复用现有
// zombieReinforcementLocked 排队，并在 entityMu 解锁后生成同类增援。
func TestF21AIArrowTriggersZombieReinforcementOnHard(t *testing.T) {
	instance, player, px, py, pz := f21AITestServer(t, "F21AIArrowReinforce", true, 6)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px, py, pz+2)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.entityMu.Lock()
	zombie.Health = 200
	zombie.ReinforcementChance = 1
	zombie.ReinforcementCalls = 0
	instance.entityMu.Unlock()

	arrow := instance.spawnArrow(world.DimensionOverworld, px, py+playerEyeHeight, pz,
		0, 0, 3, 1, player.entityID, 0, false, 0)
	if arrow == nil {
		t.Fatal("生成测试箭失败")
	}
	instance.entityMu.Lock()
	arrow.OwnerName = player.name
	instance.entityMu.Unlock()

	instance.difficulty.Store(uint32(config.DifficultyNormal))
	before := countMobsOfKind(instance, mobZombie)
	instance.tickArrows([]*session{player})
	if after := countMobsOfKind(instance, mobZombie); after != before {
		t.Fatalf("普通难度箭矢命中生成了增援：%d -> %d", before, after)
	}

	// 第二次命中：困难难度应排队并生成一只增援（同一僵尸仍存活）。
	instance.difficulty.Store(uint32(config.DifficultyHard))
	arrow2 := instance.spawnArrow(world.DimensionOverworld, px, py+playerEyeHeight, pz,
		0, 0, 3, 1, player.entityID, 0, false, 0)
	if arrow2 == nil {
		t.Fatal("生成第二支测试箭失败")
	}
	instance.entityMu.Lock()
	arrow2.OwnerName = player.name
	zombie.HurtCooldown = 0
	instance.entityMu.Unlock()
	before = countMobsOfKind(instance, mobZombie)
	instance.tickArrows([]*session{player})
	after := countMobsOfKind(instance, mobZombie)
	if after != before+1 {
		t.Fatalf("困难难度箭矢命中后僵尸数量 = %d, want %d", after, before+1)
	}
	instance.entityMu.Lock()
	calls := zombie.ReinforcementCalls
	instance.entityMu.Unlock()
	if calls != 1 {
		t.Fatalf("增援呼叫次数 = %d, want 1", calls)
	}
}

// TestF21AIRaidCaptainMetadataFlag 验证 Raider.DATA_IS_CAPTAIN 元数据
// （索引 16，Boolean）只在队长且属于 Raider 类时发送；普通袭击者与非
// Raider 生物（僵尸）即使误带标记也不发送。生成包与迟到跟踪共用
// mobMetadataPackets，因此该断言同时覆盖两条同步路径。
func TestF21AIRaidCaptainMetadataFlag(t *testing.T) {
	raiderKinds := []mobKind{mobPillager, mobVindicator, mobEvoker, mobIllusioner, mobRavager, mobWitch}
	for i, kind := range raiderKinds {
		captain := &mob{ID: int32(100 + i), Kind: kind, RaidCaptain: true}
		want := protocol.EncodeEntityMetadataBool(captain.ID, entityMetadataRaiderCaptainIndex, true)
		if !f21AIMetadataPacketPresent(mobMetadataPackets(captain), want) {
			t.Fatalf("%s 队长缺少 DATA_IS_CAPTAIN 元数据包", mobKinds[kind].name)
		}
	}
	ordinary := &mob{ID: 200, Kind: mobPillager}
	want := protocol.EncodeEntityMetadataBool(ordinary.ID, entityMetadataRaiderCaptainIndex, true)
	if f21AIMetadataPacketPresent(mobMetadataPackets(ordinary), want) {
		t.Fatal("非队长掠夺者发送了队长元数据")
	}
	// 僵尸是 AgeableMob（索引 16 是 Baby 布尔），不能被误当成 Raider 队长。
	notRaider := &mob{ID: 201, Kind: mobZombie, RaidCaptain: true}
	want = protocol.EncodeEntityMetadataBool(notRaider.ID, entityMetadataRaiderCaptainIndex, true)
	if f21AIMetadataPacketPresent(mobMetadataPackets(notRaider), want) {
		t.Fatal("非 Raider 生物发送了队长元数据")
	}
}

// f21AIMetadataPacketPresent 报告 packets 中是否存在与 want 完全相同的包。
func f21AIMetadataPacketPresent(packets [][]byte, want []byte) bool {
	for _, packet := range packets {
		if bytes.Equal(packet, want) {
			return true
		}
	}
	return false
}

// TestF21AICatHissesAtPhantomAndFlees 验证猫对 16 格内幻翼发出
// entity.cat.hiss 并进入逃跑状态（原版 Cat 的 hiss/AvoidEntityGoal 近似）；
// 冷却期内不重复发包。干枯恶魂在 gmcs 只是方块（dried_ghast.go，没有
// 幼年/水合实体），因此按任务约定用猫对幻翼行为替代。
func TestF21AICatHissesAtPhantomAndFlees(t *testing.T) {
	instance, _, px, py, pz := f21AITestServer(t, "F21AICatPhantom", false, 6)
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", catPhantomHissSoundName)
	if !ok {
		t.Skip("注册表缺少 minecraft:entity.cat.hiss")
	}
	cat := instance.addMob(world.DimensionOverworld, mobCat, px, py, pz)
	phantom := instance.addMob(world.DimensionOverworld, mobPhantom, px+4, py+2, pz)
	if cat == nil || phantom == nil {
		t.Fatal("生成猫或幻翼失败")
	}

	instance.entityMu.Lock()
	env, triggered := instance.tickCatPhantomHiss(cat)
	panicTicks := cat.PanicTicks
	panicX, panicZ := cat.PanicX, cat.PanicZ
	cooldown := cat.CatHissCooldown
	instance.entityMu.Unlock()
	if !triggered {
		t.Fatal("猫没有对附近的幻翼发出嘶嘶声")
	}
	want := protocol.EncodeEntitySoundEffect(soundID, protocol.SoundCategoryNeutral, cat.ID, 1, 1, 0)
	if len(env.packets) != 1 || !bytes.Equal(env.packets[0], want) {
		t.Fatalf("嘶嘶声包 = %d 个 / %x, want %x", len(env.packets), env.packets, want)
	}
	if panicTicks != mobPanicTicks || panicX != phantom.X || panicZ != phantom.Z {
		t.Fatalf("逃跑状态 = ticks %d at (%.2f,%.2f), want ticks %d at (%.2f,%.2f)",
			panicTicks, panicX, panicZ, mobPanicTicks, phantom.X, phantom.Z)
	}
	if cooldown != catPhantomHissCooldownTicks {
		t.Fatalf("嘶嘶冷却 = %d, want %d", cooldown, catPhantomHissCooldownTicks)
	}

	instance.entityMu.Lock()
	_, repeated := instance.tickCatPhantomHiss(cat)
	instance.entityMu.Unlock()
	if repeated {
		t.Fatal("冷却期内重复发出嘶嘶声")
	}
}

// TestF21AIArrowAngersWarden 验证监守者被玩家投掷物命中时愤怒值升到 150
// （原版 Warden.hurtServer 对玩家伤害源调用 increaseAngerAt(player, 150)；
// 近战路径已在 entity_part2.go 实现，本用例覆盖缺失的投射物路径）。
func TestF21AIArrowAngersWarden(t *testing.T) {
	instance, player, px, py, pz := f21AITestServer(t, "F21AIWardenAnger", false, 6)
	warden := instance.addMob(world.DimensionOverworld, mobWarden, px, py, pz+2)
	if warden == nil {
		t.Fatal("生成监守者失败")
	}
	instance.entityMu.Lock()
	warden.NoAI = true
	healthBefore := warden.Health
	angerBefore := warden.WardenAnger
	instance.entityMu.Unlock()
	if angerBefore != 0 {
		t.Fatalf("初始愤怒 = %d, want 0", angerBefore)
	}
	arrow := instance.spawnArrow(world.DimensionOverworld, px, py+playerEyeHeight, pz,
		0, 0, 3, 1, player.entityID, 0, false, 0)
	if arrow == nil {
		t.Fatal("生成测试箭失败")
	}
	instance.entityMu.Lock()
	arrow.OwnerName = player.name
	instance.entityMu.Unlock()

	instance.tickArrows([]*session{player})

	instance.entityMu.Lock()
	anger, health := warden.WardenAnger, warden.Health
	instance.entityMu.Unlock()
	if health >= healthBefore {
		t.Fatalf("箭矢未命中监守者：生命 %v -> %v", healthBefore, health)
	}
	if anger != 150 {
		t.Fatalf("监守者被投掷物命中后的愤怒 = %d, want 150", anger)
	}
}
