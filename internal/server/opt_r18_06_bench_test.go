package server

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

func BenchmarkR1806DragonNodesFor(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = dragonNodesFor(nil)
	}
}

func BenchmarkR1806DragonFindPath(b *testing.B) {
	var d dragonEntity
	d.ensureDragonNodes(nil)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = d.dragonFindPath(0, i%dragonNodeCount, 0)
	}
}

func BenchmarkR1806FindDragonPathPoints(b *testing.B) {
	var d dragonEntity
	d.ensureDragonNodes(nil)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = d.findDragonPathPoints(0, i%dragonNodeCount, nil, 0)
	}
}

func BenchmarkR1806MobEquipmentPacketAlways(b *testing.B) {
	weapons := r1806MobWeaponStacks()
	armor := r1806MobArmorStacks()
	m := &mob{ID: 42}
	m.Equipment[protocol.EquipmentMainHand] = weapons.ironSword
	m.Equipment[protocol.EquipmentHead] = armor[4][0]
	m.Equipment[protocol.EquipmentChest] = armor[4][1]
	m.Equipment[protocol.EquipmentLegs] = armor[4][2]
	m.Equipment[protocol.EquipmentFeet] = armor[4][3]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = mobEquipmentPacketAlways(m)
	}
}

func BenchmarkR1806MobHoldsTrident(b *testing.B) {
	m := &mob{ID: 7}
	m.Equipment[protocol.EquipmentMainHand] = r1806MobWeaponStacks().trident
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = mobHoldsTrident(m)
	}
}

func BenchmarkR1806EndermanDefaultCarriedState(b *testing.B) {
	state, ok := registry.BlockStateWithProps("minecraft:grass_block", map[string]string{"snowy": "true"})
	if !ok {
		state = registry.BlockStateIDs["minecraft:grass_block"]
	}
	_ = endermanDefaultCarriedState(state)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = endermanDefaultCarriedState(state)
	}
}

func BenchmarkR1806SilverfishInfestedHostOf(b *testing.B) {
	state := registry.BlockStateIDs["minecraft:infested_stone"]
	_, _ = silverfishInfestedHostOf(state)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = silverfishInfestedHostOf(state)
	}
}

func BenchmarkR1806RiptideSegmentDistSq(b *testing.B) {
	var acc float64
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		acc += r1304SegmentDistanceSq(0, 64, 0, 1, 0, 0, 5, 2.5, 64.2, 0.4)
	}
	_ = acc
}
