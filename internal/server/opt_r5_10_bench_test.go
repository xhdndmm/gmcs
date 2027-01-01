package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR510_LootRoll(b *testing.B) {
	srv := &Server{}
	tableJSON := []byte(`{
		"type": "minecraft:chest",
		"pools": [
			{
				"rolls": {"type": "minecraft:uniform", "min": 1, "max": 3},
				"conditions": [{"condition": "minecraft:random_chance", "chance": 0.9}],
				"entries": [
					{
						"type": "minecraft:item",
						"name": "minecraft:iron_sword",
						"weight": 2,
						"functions": [
							{"function": "minecraft:set_damage", "damage": {"type": "minecraft:uniform", "min": 0.1, "max": 0.5}},
							{"function": "minecraft:set_name", "name": {"text": "Rusty Blade"}}
						]
					},
					{
						"type": "minecraft:item",
						"name": "minecraft:arrow",
						"weight": 5,
						"functions": [
							{"function": "minecraft:set_count", "count": {"type": "minecraft:uniform", "min": 2, "max": 8}}
						]
					}
				]
			},
			{
				"rolls": 1,
				"entries": [
					{
						"type": "minecraft:item",
						"name": "minecraft:emerald",
						"weight": 1,
						"functions": [
							{"function": "minecraft:set_count", "count": 3}
						]
					}
				]
			}
		]
	}`)
	table, err := parseLootTable(tableJSON)
	if err != nil {
		b.Fatalf("parseLootTable: %v", err)
	}
	ctx := lootRollContext{KilledByPlayer: true, Luck: 1}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		drops := rollLootTable(srv, table, ctx)
		if len(drops) == 0 {
			_ = drops
		}
	}
}

func BenchmarkOptR510_ContainerQuickMove(b *testing.B) {
	c := &containerState{slots: make([]item.Stack, 27), def: &containerDef{}}
	backing := containerSlotBacking{container: c, player: &session{}}
	working := make([]item.Stack, 27+36)
	stone, err := item.FromName("minecraft:stone", 32)
	if err != nil {
		b.Fatalf("item.FromName: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		working[0] = stone
		working[27] = item.Empty()
		quickMove(nil, backing, working, 0)
		working[27] = stone
		working[0] = item.Empty()
		quickMove(nil, backing, working, 27)
	}
}

func BenchmarkOptR510_ContainerPickupLeft(b *testing.B) {
	srv := &Server{}
	c := &containerState{slots: make([]item.Stack, 27), def: &containerDef{}}
	backing := containerSlotBacking{container: c, player: &session{}}
	working := make([]item.Stack, 27+36)
	stone, err := item.FromName("minecraft:stone", 16)
	if err != nil {
		b.Fatalf("item.FromName: %v", err)
	}
	click := protocol.ContainerClick{Mode: protocol.ClickModePickup, MouseButton: 0, Slot: 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		working[0] = stone
		cursor := stone
		_ = srv.applyContainerClick(nil, backing, working, cursor, click)
	}
}

func BenchmarkOptR510_AttributesStored(b *testing.B) {
	sess := &session{}
	sess.stateMu.Lock()
	sess.attributeInstanceLocked(attrMaxHealth).Base = 24
	sess.attributeInstanceLocked(attrMovementSpeed).Modifiers = []attributeModifier{
		{ID: "boost", Name: "Boost", Amount: 0.05, Operation: attributeAdd},
	}
	sess.attributeInstanceLocked(attrArmor).Modifiers = []attributeModifier{
		{ID: equipmentAttributeModifierID("chest", attrArmor), Name: "Chest", Amount: 8, Operation: attributeAdd},
	}
	sess.attributeInstanceLocked(attrAttackDamage).Base = 3
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = sess.storedAttributesLocked()
	}
	sess.stateMu.Unlock()
}

func BenchmarkOptR510_AttributeModifierProtocolID(b *testing.B) {
	const uuidStr = "550e8400-e29b-41d4-a716-446655440000"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if id, ok := attributeModifierProtocolID(uuidStr); !ok || len(id) == 0 {
			b.Fatalf("unexpected result: %q %v", id, ok)
		}
	}
}

func BenchmarkOptR510_EffectParticles(b *testing.B) {
	sess := &session{entityID: 1}
	sess.effects[registry.MobEffectSpeed] = mobEffectInstance{active: true, duration: 200, amplifier: 1, visible: true, showIcon: true}
	sess.effects[registry.MobEffectRegeneration] = mobEffectInstance{active: true, duration: 200, amplifier: 0, ambient: true, visible: true, showIcon: true}
	m := &mob{ID: 2}
	m.Effects = sess.effects
	b.Run("Session", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = sess.effectParticlesMetadataPacket()
		}
	})
	b.Run("Mob", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = m.effectParticlesMetadataPacket()
		}
	})
}

func BenchmarkOptR510_TickXPOrbs(b *testing.B) {
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer srv.worldFor(world.DimensionOverworld).Close()
	spawnX, spawnY, spawnZ := srv.spawnPositionFor(world.DimensionOverworld)
	players := make([]*session, 4)
	for i := range players {
		p := &session{entityID: int32(100 + i)}
		p.joined.Store(true)
		p.gameMode.Store(uint32(config.GameModeSurvival))
		p.setPlayerPosition(spawnX+float64(i*40), spawnY, spawnZ, 0, 0)
		players[i] = p
	}
	srv.entityMu.Lock()
	for i := int32(1); i <= 64; i++ {
		srv.xpOrbs[i] = &xpOrb{
			ID:             i,
			Dim:            world.DimensionOverworld,
			Value:          5,
			Count:          1,
			X:              spawnX + float64(i%4)*40 + 5.5,
			Y:              spawnY,
			Z:              spawnZ + float64(i%5) - 2.0,
			FollowPlayerID: int32(100 + i%4),
		}
	}
	srv.entityMu.Unlock()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.tickXPOrbs(players)
		// Reset position to stay in follow range without despawning/pickup
		srv.entityMu.Lock()
		for id, orb := range srv.xpOrbs {
			orb.X = spawnX + float64(id%4)*40 + 5.5
			orb.Y = spawnY
			orb.Z = spawnZ + float64(id%5) - 2.0
			orb.VelX, orb.VelY, orb.VelZ = 0, 0, 0
			orb.AgeTicks = 2
		}
		srv.entityMu.Unlock()
	}
}

func BenchmarkOptR510_MaceSmashKnockbackNearby(b *testing.B) {
	srv := &Server{mobs: make(map[int32]*mob, 64)}
	target := &mob{ID: 1, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	srv.mobs[1] = target
	for i := int32(2); i <= 64; i++ {
		srv.mobs[i] = &mob{
			ID:   i,
			Dim:  world.DimensionOverworld,
			Kind: mobZombie,
			X:    float64(i * 2),
			Y:    64,
			Z:    float64(i % 7),
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = srv.maceSmashKnockbackNearby(target, 0, 0, 6.0)
	}
}
