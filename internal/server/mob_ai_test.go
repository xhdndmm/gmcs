//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestZombieGroupRemembersAttacker(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ZombieGroup")
	player := findSession(t, instance, "ZombieGroup")
	px, py, pz, _, _ := player.playerPosition()

	first := instance.addMob(world.DimensionOverworld, mobZombie, px+1.5, py, pz)
	second := instance.addMob(world.DimensionOverworld, mobHusk, px+2.5, py, pz)
	far := instance.addMob(world.DimensionOverworld, mobZombie, px+20, py, pz)
	if first == nil || second == nil || far == nil {
		t.Fatal("spawn zombies failed")
	}
	instance.handleAttack(player, first.ID)

	instance.entityMu.Lock()
	name, ticks := second.HurtByName, second.HurtByTicks
	farName := far.HurtByName
	instance.entityMu.Unlock()
	if name != player.name || ticks <= 0 {
		t.Fatalf("nearby zombie hurt-by = %q/%d, want %q", name, ticks, player.name)
	}
	if farName != "" {
		t.Fatalf("far zombie should not be alerted: %q", farName)
	}
	if math.Hypot(second.X-first.X, second.Z-first.Z) > 16 {
		t.Fatal("test setup: nearby zombie outside alert range")
	}
}

func TestTamedWolfDefendsOwnerFromZombie(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WolfOwner")
	player := findSession(t, instance, "WolfOwner")
	px, py, pz, _, _ := player.playerPosition()

	wolf := instance.addMob(world.DimensionOverworld, mobWolf, px+1, py, pz)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+2, py, pz)
	if wolf == nil || zombie == nil {
		t.Fatal("spawn wolf/zombie failed")
	}
	instance.entityMu.Lock()
	wolf.Tamed = true
	wolf.Owner = player.name
	instance.entityMu.Unlock()
	before := zombie.Health
	for i := 0; i < 40; i++ {
		instance.tick()
		instance.entityMu.Lock()
		health := zombie.Health
		instance.entityMu.Unlock()
		if health < before {
			return
		}
	}
	t.Fatalf("tamed wolf did not defend owner: zombie health %v -> %v", before, zombie.Health)
}

func TestEvokerSummonCooldown(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "EvokerSummon")
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "EvokerSummon")
	px, py, pz, _, _ := player.playerPosition()
	evoker := instance.addMob(world.DimensionOverworld, mobEvoker, px+5, py, pz)
	if evoker == nil {
		t.Fatal("spawn evoker failed")
	}
	instance.tick()
	instance.entityMu.Lock()
	first := 0
	for _, m := range instance.mobs {
		if m.Kind == mobVex {
			first++
		}
	}
	instance.entityMu.Unlock()
	if first != evokerSummonVexCount {
		t.Fatalf("first evoker summon count = %d, want %d", first, evokerSummonVexCount)
	}
	instance.tick()
	instance.entityMu.Lock()
	second := 0
	for _, m := range instance.mobs {
		if m.Kind == mobVex {
			second++
		}
	}
	instance.entityMu.Unlock()
	if second != first {
		t.Fatalf("evoker summoned again without cooldown: %d -> %d", first, second)
	}
}

func TestWitherSummonsSkeletonsAtHalfHealth(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WitherSummon")
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "WitherSummon")
	px, py, pz, _, _ := player.playerPosition()
	wither := instance.addMob(world.DimensionOverworld, mobWither, px+8, py, pz)
	if wither == nil {
		t.Fatal("spawn wither failed")
	}
	instance.entityMu.Lock()
	wither.Health = 140
	instance.entityMu.Unlock()
	instance.tick()
	instance.entityMu.Lock()
	spawned := 0
	for _, m := range instance.mobs {
		if m.Kind == mobWitherSkeleton {
			spawned++
		}
	}
	instance.entityMu.Unlock()
	if spawned != 3 {
		t.Fatalf("wither phase summon count = %d, want 3", spawned)
	}
	instance.tick()
	instance.entityMu.Lock()
	again := 0
	for _, m := range instance.mobs {
		if m.Kind == mobWitherSkeleton {
			again++
		}
	}
	instance.entityMu.Unlock()
	if again != spawned {
		t.Fatalf("wither summoned again: %d -> %d", spawned, again)
	}
}

func TestMobCategoryCaps(t *testing.T) {
	if got := mobCategoryOf(mobZombie); got != mobCategoryMonster {
		t.Fatalf("zombie category = %v", got)
	}
	if got := mobCategoryOf(mobCow); got != mobCategoryCreature {
		t.Fatalf("cow category = %v", got)
	}
	if got := mobCategoryOf(mobCod); got != mobCategoryWater {
		t.Fatalf("cod category = %v", got)
	}
	if got := mobCategoryOf(mobVex); got != mobCategoryFlying {
		t.Fatalf("vex category = %v", got)
	}
	if mobCategoryCap(8, mobCategoryMonster) != 6 ||
		mobCategoryCap(8, mobCategoryCreature) != 4 ||
		mobCategoryCap(8, mobCategoryWater) != 2 ||
		mobCategoryCap(8, mobCategoryFlying) != 2 {
		t.Fatal("unexpected category caps")
	}
}

func TestMobSimulationDistanceMinimum(t *testing.T) {
	s := &Server{config: config.Default()}
	s.config.ViewDistance = 1
	if got := s.mobSimulationDistance(); got < 32 {
		t.Fatalf("simulation distance = %v, want >= 32", got)
	}
	s.config.ViewDistance = 10
	if got := s.mobSimulationDistance(); got != 160 {
		t.Fatalf("simulation distance = %v, want 160", got)
	}
}

func TestMobJumpBoostAllowsHigherStep(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "JumpBoost")
	player := findSession(t, instance, "JumpBoost")
	px, py, pz, _, _ := player.playerPosition()
	x, z := int(px)+3, int(pz)
	// 两格高的台阶：无跳跃提升不能直接走上去。
	instance.testWorld().SetBlock(x, int(py)-1, z, world.StoneBlock)
	instance.testWorld().SetBlock(x, int(py), z, world.StoneBlock)
	instance.testWorld().SetBlock(x, int(py)+1, z, world.StoneBlock)
	m := &mob{Kind: mobZombie, Dim: world.DimensionOverworld, X: float64(x) - 0.5, Y: py, Z: float64(z) + 0.5}
	if instance.tryMoveMob(instance.testWorld(), m, float64(x)+0.5, float64(z)+0.5) {
		t.Fatal("mob without jump boost should not step up two blocks")
	}
	instance.entityMu.Lock()
	m.Effects[registry.MobEffectJumpBoost] = mobEffectInstance{active: true, amplifier: 1}
	instance.entityMu.Unlock()
	if !instance.tryMoveMob(instance.testWorld(), m, float64(x)+0.5, float64(z)+0.5) {
		t.Fatal("jump boost did not allow the higher step")
	}
}

func TestPolarBearParentsProtectCub(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PolarCub")
	player := findSession(t, instance, "PolarCub")
	px, py, pz, _, _ := player.playerPosition()
	baby := instance.addMob(world.DimensionOverworld, mobPolarBear, px+1.5, py, pz)
	adult := instance.addMob(world.DimensionOverworld, mobPolarBear, px+4.5, py, pz)
	if baby == nil || adult == nil {
		t.Fatal("spawn polar bears failed")
	}
	instance.entityMu.Lock()
	baby.Baby = true
	instance.entityMu.Unlock()
	instance.handleAttack(player, baby.ID)
	instance.entityMu.Lock()
	angry, name := adult.Angry, adult.HurtByName
	instance.entityMu.Unlock()
	if !angry || name != player.name {
		t.Fatalf("adult polar bear not alerted: angry=%v hurtBy=%q", angry, name)
	}
}

func TestVillagerOpensWoodDoor(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DoorMob")
	player := findSession(t, instance, "DoorMob")
	px, py, pz, _, _ := player.playerPosition()
	x, y, z := int(px)+3, int(py), int(pz)
	w := instance.testWorld()
	w.SetBlock(x, y-1, z, world.StoneBlock)
	closed := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	upper := registry.PlacementDoors["minecraft:oak_door"][1][0][0]
	w.SetBlock(x, y, z, closed)
	w.SetBlock(x, y+1, z, upper)
	m := &mob{Kind: mobVillager, Dim: world.DimensionOverworld, X: float64(x) - 0.5, Y: float64(y), Z: float64(z) + 0.5}
	if !instance.openDoorForMob(w, m, x, z) {
		t.Fatal("villager did not open the wooden door")
	}
	name, ok := instance.blockNameOf(w.BlockAt(x, y, z))
	if !ok || name != "minecraft:oak_door" || !doorIsOpenState(name, w.BlockAt(x, y, z)) {
		t.Fatalf("door state after opening = %d name=%q", w.BlockAt(x, y, z), name)
	}
}

func TestBeePollinatesCrop(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BeePollinate")
	player := findSession(t, instance, "BeePollinate")
	px, py, pz, _, _ := player.playerPosition()
	x, y, z := int(px)+3, int(py), int(pz)
	w := instance.testWorld()
	w.SetBlock(x, y-1, z, world.GrassBlock)
	crop := registry.BlockStateIDs["minecraft:wheat"]
	w.SetBlock(x, y, z, crop)
	bee := &mob{Kind: mobBee, Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5,
		bee: &mobBeeState{TargetX: float64(x) + 0.5, TargetY: float64(y), TargetZ: float64(z) + 0.5}}
	instance.entityMu.Lock()
	instance.tickBee(w, bee)
	instance.entityMu.Unlock()
	if !bee.beeState().Nectar {
		t.Fatal("bee did not harvest nectar")
	}
	age, ok := registry.BlockStateAge(w.BlockAt(x, y, z))
	if !ok || age != 1 {
		t.Fatalf("wheat age after pollination = %d ok=%v, want 1", age, ok)
	}
}

func TestZombieAttacksVillager(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ZombiePrey")
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "ZombiePrey")
	px, py, pz, _, _ := player.playerPosition()
	// 把玩家移远，让僵尸优先选择更近的村民。
	player.setPlayerPosition(px+30, py, pz, 0, 0)
	clearCorridor(instance, int(px), int(py)-1, int(pz), 3, 8)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+2, py, pz)
	villager := instance.addMob(world.DimensionOverworld, mobVillager, px+3, py, pz)
	if zombie == nil || villager == nil {
		t.Fatal("spawn zombie/villager failed")
	}
	// addMob 会按原版 5% 概率生成幼年个体；本用例验证成年僵尸的村民 AI，
	// 固定为成年避免随机失败。
	instance.entityMu.Lock()
	zombie.Baby = false
	instance.entityMu.Unlock()
	before := villager.Health
	for i := 0; i < 60; i++ {
		instance.tick()
		instance.entityMu.Lock()
		health := villager.Health
		instance.entityMu.Unlock()
		if health < before {
			return
		}
	}
	t.Fatalf("zombie did not attack villager: health %v -> %v", before, villager.Health)
}

func TestMobAttackDamageEffects(t *testing.T) {
	m := &mob{}
	if got := mobAttackDamage(m, 5); got != 5 {
		t.Fatalf("base damage = %v, want 5", got)
	}
	m.Effects[registry.MobEffectStrength] = mobEffectInstance{active: true, amplifier: 0}
	if got := mobAttackDamage(m, 5); got != 8 {
		t.Fatalf("strength damage = %v, want 8", got)
	}
	m.Effects[registry.MobEffectWeakness] = mobEffectInstance{active: true, amplifier: 0}
	if got := mobAttackDamage(m, 5); got != 4 {
		t.Fatalf("strength+weakness damage = %v, want 4", got)
	}
	m.Effects[registry.MobEffectWeakness] = mobEffectInstance{active: true, amplifier: 2}
	if got := mobAttackDamage(m, 1); got != 0 {
		t.Fatalf("weakness floor = %v, want 0", got)
	}
}

func TestPandaVariantMetadataAndMovement(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PandaVariant")
	player := findSession(t, instance, "PandaVariant")
	px, py, pz, _, _ := player.playerPosition()
	panda := instance.addMob(world.DimensionOverworld, mobPanda, px+3, py, pz)
	if panda == nil {
		t.Fatal("spawn panda failed")
	}
	if panda.PandaVariant > 6 {
		t.Fatalf("panda variant = %d", panda.PandaVariant)
	}
	// 成年熊猫：ageable baby 一包 + 主基因一包。
	if packets := mobMetadataPackets(panda); len(packets) < 2 {
		t.Fatalf("panda metadata packets = %d, want at least 2", len(packets))
	}
	if protocol.EntityMetadataPandaMainGeneIndex != 20 {
		t.Fatalf("panda main gene index = %d, want 20", protocol.EntityMetadataPandaMainGeneIndex)
	}
	lazy := &mob{Kind: mobPanda, PandaVariant: 1}
	if mobMovementMultiplier(lazy) >= 1 {
		t.Fatal("lazy panda should move slower")
	}
	weak := &mob{Kind: mobPanda, PandaVariant: 5}
	if mobAttackDamage(weak, 6) >= 6 {
		t.Fatal("weak panda should deal less damage")
	}
}

func TestRavagerRoar(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "RavagerRoar")
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "RavagerRoar")
	px, py, pz, _, _ := player.playerPosition()
	clearCorridor(instance, int(px), int(py)-1, int(pz), 1, 8)
	ravager := instance.addMob(world.DimensionOverworld, mobRavager, px+5, py, pz)
	if ravager == nil {
		t.Fatal("spawn ravager failed")
	}
	instance.entityMu.Lock()
	ravager.ravagerState().RoarTick = ravagerRoarTriggerTick + 1
	instance.entityMu.Unlock()
	before := float32(maxPlayerHealth)
	instance.tick()
	if health, _, _ := player.healthStatus(); health >= before {
		t.Fatal("ravager roar did not damage player")
	}
}

func TestHostileTargetPrefersAttackerMob(t *testing.T) {
	instance := &Server{mobs: map[int32]*mob{}}
	source := &mob{ID: 1, Kind: mobIronGolem, Dim: world.DimensionOverworld, X: 0, Z: 0}
	near := &mob{ID: 2, Kind: mobZombie, Dim: world.DimensionOverworld, X: 2, Z: 0}
	attacker := &mob{ID: 3, Kind: mobZombie, Dim: world.DimensionOverworld, X: 10, Z: 0}
	instance.mobs[1] = source
	instance.mobs[2] = near
	instance.mobs[3] = attacker
	source.HurtByMobID = 3
	source.HurtByMobTicks = 200
	if got := instance.nearestHostileMobLocked(source); got != attacker {
		t.Fatalf("target = %+v, want attacker %+v", got, attacker)
	}
	source.HurtByMobTicks = 0
	if got := instance.nearestHostileMobLocked(source); got != near {
		t.Fatalf("target after expiry = %+v, want nearest %+v", got, near)
	}
}

func TestBeeFillsHive(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BeeHive")
	player := findSession(t, instance, "BeeHive")
	px, py, pz, _, _ := player.playerPosition()
	x, y, z := int(px)+3, int(py), int(pz)
	w := instance.testWorld()
	base := registry.BlockStateIDs["minecraft:beehive"]
	w.SetBlock(x, y, z, base)
	bee := &mob{Kind: mobBee, Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5,
		bee: &mobBeeState{Nectar: true, TargetX: float64(x) + 0.5, TargetY: float64(y), TargetZ: float64(z) + 0.5}}
	instance.entityMu.Lock()
	instance.tickBee(w, bee)
	instance.entityMu.Unlock()
	_, props, ok := registry.StateProps(w.BlockAt(x, y, z))
	if !ok || props["honey_level"] != "5" {
		t.Fatalf("beehive honey = %q ok=%v, want 5", props["honey_level"], ok)
	}
}

func TestVexLifetime(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "VexLife")
	player := findSession(t, instance, "VexLife")
	px, py, pz, _, _ := player.playerPosition()
	vex := instance.addMob(world.DimensionOverworld, mobVex, px+4, py, pz)
	if vex == nil || vex.LifeTicks != 1200 {
		t.Fatalf("vex lifetime = %+v", vex)
	}
	instance.entityMu.Lock()
	vex.LifeTicks = 1
	instance.entityMu.Unlock()
	instance.tick()
	instance.entityMu.Lock()
	_, exists := instance.mobs[vex.ID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("vex did not expire after LifeTicks")
	}
}

func TestMobFireResistanceEffect(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FireResist")
	player := findSession(t, instance, "FireResist")
	px, py, pz, _, _ := player.playerPosition()
	m := instance.addMob(world.DimensionOverworld, mobZombie, px+4, py, pz)
	if m == nil {
		t.Fatal("spawn zombie failed")
	}
	instance.entityMu.Lock()
	m.Effects[registry.MobEffectFireResistance] = mobEffectInstance{active: true, duration: 200}
	var env mobEnvironment
	instance.damageMob(m, 4, instance.fireDamageTypeID, &env)
	health := m.Health
	instance.entityMu.Unlock()
	if health != mobKinds[mobZombie].health {
		t.Fatalf("fire resistance zombie health = %v, want %v", health, mobKinds[mobZombie].health)
	}
}

func TestWolfAttacksOwnerTarget(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WolfTarget")
	player := findSession(t, instance, "WolfTarget")
	px, py, pz, _, _ := player.playerPosition()
	wolf := instance.addMob(world.DimensionOverworld, mobWolf, px+1, py, pz)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+3, py, pz)
	if wolf == nil || zombie == nil {
		t.Fatal("spawn wolf/zombie failed")
	}
	instance.entityMu.Lock()
	wolf.Tamed = true
	wolf.Owner = player.name
	instance.entityMu.Unlock()
	player.lastAttackEntityID.Store(zombie.ID)
	player.lastAttackAt.Store(instance.worldAge.Load())
	before := zombie.Health
	for i := 0; i < 40; i++ {
		instance.tick()
		instance.entityMu.Lock()
		health := zombie.Health
		instance.entityMu.Unlock()
		if health < before {
			return
		}
	}
	t.Fatalf("wolf did not attack owner's target: health %v -> %v", before, zombie.Health)
}

func TestBreezeLeapsAwayWhenClose(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BreezeLeap")
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "BreezeLeap")
	px, py, pz, _, _ := player.playerPosition()
	breeze := instance.addMob(world.DimensionOverworld, mobBreeze, px+2, py, pz)
	if breeze == nil {
		t.Fatal("spawn breeze failed")
	}
	beforeY := breeze.Y
	instance.tick()
	instance.entityMu.Lock()
	afterY := breeze.Y
	instance.entityMu.Unlock()
	if afterY <= beforeY+1 {
		t.Fatalf("breeze did not leap: y %v -> %v", beforeY, afterY)
	}
}

func TestWitherBreaksNearbyBlocks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WitherBreak")
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "WitherBreak")
	px, py, pz, _, _ := player.playerPosition()
	x, y, z := int(px)+4, int(py), int(pz)
	w := instance.testWorld()
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			w.SetBlock(x+dx, y, z+dz, world.StoneBlock)
		}
	}
	wither := instance.addMob(world.DimensionOverworld, mobWither, float64(x), float64(y), float64(z))
	if wither == nil {
		t.Fatal("spawn wither failed")
	}
	instance.tick()
	removed := false
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if w.BlockAt(x+dx, y, z+dz) == world.AirBlock {
				removed = true
			}
		}
	}
	if !removed {
		t.Fatal("wither did not break nearby blocks")
	}
}

func TestPlayerTargetRetention(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, connA := joinServer(t, cfg, "RetainA")
	playerA := findSession(t, instance, "RetainA")
	connB := joinAt(t, cfg, connA.RemoteAddr().String(), "RetainB")
	playerB := findSession(t, instance, "RetainB")
	ax, ay, az, _, _ := playerA.playerPosition()
	bx, by, bz, _, _ := playerB.playerPosition()
	_ = bx
	_ = by
	_ = bz
	// 一块小平台，避免生物被地形卡住。
	for dx := -2; dx <= 12; dx++ {
		for dz := -2; dz <= 2; dz++ {
			instance.testWorld().SetBlock(int(ax)+dx, int(ay)-1, int(az)+dz, world.StoneBlock)
			for dy := 1; dy <= 4; dy++ {
				instance.testWorld().SetBlock(int(ax)+dx, int(ay)+dy, int(az)+dz, world.AirBlock)
			}
		}
	}
	playerA.setPlayerPosition(ax, ay, az, 0, 0)
	playerB.setPlayerPosition(ax+10, ay, az, 0, 0)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, ax+2, ay, az)
	if zombie == nil {
		t.Fatal("spawn zombie failed")
	}
	instance.tick()
	instance.entityMu.Lock()
	first := zombie.TargetName
	instance.entityMu.Unlock()
	if first != playerA.name {
		t.Fatalf("initial target = %q, want %q", first, playerA.name)
	}
	// B 更近，但 A 仍是有效目标：由 TargetName 保留。
	playerB.setPlayerPosition(ax+1, ay, az, 0, 0)
	instance.tick()
	instance.entityMu.Lock()
	second := zombie.TargetName
	instance.entityMu.Unlock()
	if second != playerA.name {
		t.Fatalf("retained target = %q, want %q", second, playerA.name)
	}
	_ = connB
}

func TestWardenDarknessPulse(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WardenDarkness")
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "WardenDarkness")
	px, py, pz, _, _ := player.playerPosition()
	warden := instance.addMob(world.DimensionOverworld, mobWarden, px+8, py, pz)
	if warden == nil {
		t.Fatal("spawn warden failed")
	}
	for i := 0; i < 45; i++ {
		instance.tick()
		if player.hasEffect(registry.MobEffectDarkness) {
			return
		}
	}
	t.Fatal("warden did not apply darkness")
}
