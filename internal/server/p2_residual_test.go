//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestP2FishingBobberDriftsWithWaterCurrent(t *testing.T) {
	instance := newFluidLevelServer(t, "P2BobberFlow")
	w := instance.testWorld()
	x, y, z := fluidBase(t, instance)
	w.SetBlock(x, y, z, mustFluidState(t, waterBlockName, 3))
	w.SetBlock(x+1, y, z, mustFluidState(t, waterBlockName, 2))
	player := findSession(t, instance, "P2BobberFlow")
	rod, _ := item.FromName("minecraft:fishing_rod", 1)
	player.inventory.Set(player.selectedHotbarSlot(), rod)
	bobber := &arrowEntity{
		ID: 901, Dim: world.DimensionOverworld, OwnerID: player.entityID,
		X: float64(x) + 0.3, Y: float64(y) + 0.15, Z: float64(z) + 0.5,
		Fishing: true, FishingInWater: true, NoDrop: true,
	}
	var moves []arrowMove
	var removals []arrowRemoval
	var sounds []fishingSound
	var particles []fishingParticle
	instance.entityMu.Lock()
	instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
	instance.entityMu.Unlock()
	if bobber.X <= float64(x)+0.3 {
		t.Fatalf("bobber did not drift with water current: x=%v", bobber.X)
	}
	if len(moves) == 0 {
		t.Fatal("floating bobber drift did not emit network movement")
	}
}

func TestP2FishingBobberRisesInBubbleColumn(t *testing.T) {
	instance := newFluidLevelServer(t, "P2BobberBubble")
	w := instance.testWorld()
	x, y, z := fishingTestPool(t, instance)
	bubble := registry.BlockStateIDs["minecraft:bubble_column"]
	w.SetBlock(x, y, z, bubble)
	player := findSession(t, instance, "P2BobberBubble")
	rod, _ := item.FromName("minecraft:fishing_rod", 1)
	player.inventory.Set(player.selectedHotbarSlot(), rod)
	bobber := &arrowEntity{
		ID: 902, Dim: world.DimensionOverworld, OwnerID: player.entityID,
		X: float64(x) + 0.5, Y: float64(y) + 0.4, Z: float64(z) + 0.5,
		Fishing: true, FishingInWater: true, NoDrop: true,
	}
	var moves []arrowMove
	var removals []arrowRemoval
	var sounds []fishingSound
	var particles []fishingParticle
	instance.entityMu.Lock()
	instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
	instance.entityMu.Unlock()
	if bobber.Y <= float64(y)+0.4 {
		t.Fatalf("bobber did not rise in bubble column: y=%v", bobber.Y)
	}
}

func TestP2BoatDriftsWithWaterCurrent(t *testing.T) {
	instance := newFluidLevelServer(t, "P2BoatFlow")
	w := instance.testWorld()
	x, y, z := fluidBase(t, instance)
	for dx := -2; dx <= 3; dx++ {
		w.SetBlock(x+dx, y-1, z, world.StoneBlock)
		w.SetBlock(x+dx, y, z, world.AirBlock)
	}
	w.SetBlock(x, y, z, mustFluidState(t, waterBlockName, 3))
	w.SetBlock(x+1, y, z, mustFluidState(t, waterBlockName, 2))
	v := &vehicle{
		ID: 903, UUID: newEntityUUID(), Kind: vehicleBoat,
		ItemName: "minecraft:oak_boat", Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(y) + 0.1, Z: float64(z) + 0.5,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	instance.tickVehicles(instance.playerSnapshot())
	if v.X <= float64(x)+0.5 {
		t.Fatalf("boat did not drift with water current: x=%v", v.X)
	}
}

func TestP2ExplosionDestroysVehicleAndDismountsPassenger(t *testing.T) {
	instance := newFluidLevelServer(t, "P2BoatExplode")
	w := instance.testWorld()
	player := findSession(t, instance, "P2BoatExplode")
	x, y, z := fluidBase(t, instance)
	w.SetBlock(x, y, z, world.AirBlock)
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	v := &vehicle{
		ID: 904, UUID: newEntityUUID(), Kind: vehicleBoat,
		ItemName: "minecraft:oak_boat", Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5,
		Passenger: player,
	}
	player.mountedVehicle.Store(v.ID)
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	instance.explode(world.DimensionOverworld, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 2, 1, "TNT", false)
	instance.entityMu.Lock()
	_, still := instance.vehicles[v.ID]
	instance.entityMu.Unlock()
	if still {
		t.Fatal("boat survived center explosion")
	}
	if player.mountedVehicle.Load() != 0 {
		t.Fatalf("passenger still mounted after exploding boat: %d", player.mountedVehicle.Load())
	}
	foundDrop := false
	instance.entityMu.Lock()
	for _, drop := range instance.items {
		if name, ok := registry.ItemName(drop.Stack.ItemID); ok && name == "minecraft:oak_boat" {
			foundDrop = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !foundDrop {
		t.Fatal("exploded boat did not drop item")
	}
}

func TestP2FireworkExplosionEffectsAndDamage(t *testing.T) {
	if got := fireworkEffectExplosionCount([]item.FireworkExplosion{{Shape: 0}}); got != 0 {
		t.Fatalf("empty explosion effects = %d, want 0", got)
	}
	effects := fireworkEffectExplosionCount([]item.FireworkExplosion{
		{Shape: 0, Colors: []int32{0xff0000}},
		{Shape: 1, Trail: true},
		{Shape: 2},
	})
	if effects != 2 {
		t.Fatalf("effect explosions = %d, want 2", effects)
	}
	instance, player := joinP1Server(t, "P2Firework")
	const fx, fy, fz = 8.5, 65.0, 8.5
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, fx+4.5, fy, fz)
	if zombie == nil {
		t.Fatal("failed to spawn zombie")
	}
	instance.entityMu.Lock()
	zombie.Health = 20
	instance.entityMu.Unlock()
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: fx, y: fy, z: fz, ownerID: player.entityID, explosions: 1,
	}, []*session{player})
	instance.entityMu.Lock()
	health := zombie.Health
	instance.entityMu.Unlock()
	wantDamage := float32(7) * float32(1-math.Hypot(4.5, float64(mobBodyHeight(mobZombie))*0.5)/5.0)
	wantHealth := float32(20) - wantDamage
	if math.Abs(float64(health-wantHealth)) > 1e-4 {
		t.Fatalf("near-edge firework damage health=%v, want %v", health, wantHealth)
	}
}

// TestP2FireworkParametersAndRadiusBoundary 验证颜色/淡出/尾迹/闪烁都计入
// 有效爆炸、半径边缘 5 格不造成伤害、0 个有效爆炸不造成伤害。
func TestP2FireworkParametersAndRadiusBoundary(t *testing.T) {
	effects := []item.FireworkExplosion{
		{Colors: []int32{1}}, {FadeColors: []int32{2}}, {Trail: true}, {Twinkle: true}, {},
	}
	if got := fireworkEffectExplosionCount(effects); got != 4 {
		t.Fatalf("effect explosion count = %d, want 4", got)
	}
	instance := newP1TestServer(t)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 13.5, 65, 8.5)
	if zombie == nil {
		t.Fatal("failed to spawn zombie")
	}
	instance.entityMu.Lock()
	zombie.Health = 20
	instance.entityMu.Unlock()
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: 8.5, y: 65, z: 8.5, explosions: 1,
	}, nil)
	instance.entityMu.Lock()
	if zombie.Health != 20 {
		instance.entityMu.Unlock()
		t.Fatalf("firework at radius edge damaged zombie: health=%v", zombie.Health)
	}
	zombie.Health = 20
	instance.entityMu.Unlock()
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: 8.5, y: 65, z: 8.5, explosions: 0,
	}, nil)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if zombie.Health != 20 {
		t.Fatalf("zero firework explosions damaged zombie: health=%v", zombie.Health)
	}
}

func TestP2FireworkProjectileCarriesFullComponentAndJitteredLife(t *testing.T) {
	instance, player := joinP1Server(t, "P2FireworkItem")
	stack, _ := item.FromName("minecraft:firework_rocket", 1)
	stack = stack.WithFireworks(item.FireworkRocket{
		Flight: 1,
		Explosions: []item.FireworkExplosion{{
			Shape: 2, Colors: []int32{0x112233}, Trail: true,
		}},
	})
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, stack)
	instance.useFireworkRocket(player, slot, stack)
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		if a.Firework {
			projectile = a
		}
	}
	instance.entityMu.Unlock()
	if projectile == nil {
		t.Fatal("firework projectile was not spawned")
	}
	if projectile.FireworkLife < 20 || projectile.FireworkLife > 30 {
		t.Fatalf("firework life = %d, want 20..30 for flight=1", projectile.FireworkLife)
	}
	rocket, ok := projectile.ItemStack.Fireworks()
	if !ok || len(rocket.Explosions) != 1 || rocket.Explosions[0].Shape != 2 || !rocket.Explosions[0].Trail {
		t.Fatalf("projectile stack lost fireworks component: %+v ok=%v", rocket, ok)
	}
}

// p2NetworkCapturePlayer 创建一个不走网络的测试玩家，并把写入帧收集到
// bytes.Buffer。publishPlayersSnapshotLocked 使 playerByEntityID 可见。
func p2NetworkCapturePlayer(t *testing.T, instance *Server, name string, entityID int32, x, y, z float64) (*session, *bytes.Buffer) {
	t.Helper()
	player, buffer := newAttributePacketTestPlayer(name, entityID)
	player.server = instance
	player.setPlayerPosition(x, y, z, 0, 0)
	player.markJoined()
	instance.mu.Lock()
	instance.players[player.uuid] = player
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	return player, buffer
}

// p2DrainCapturePackets 解析缓冲区里的全部压缩帧，返回数据包与 ID。
func p2DrainCapturePackets(t *testing.T, buffer *bytes.Buffer) ([][]byte, []int32) {
	t.Helper()
	reader := bytes.NewReader(buffer.Bytes())
	var packets [][]byte
	var ids []int32
	for reader.Len() > 0 {
		packet, err := protocol.ReadPacketWithCompression(reader, compressionThreshold)
		if err != nil {
			t.Fatalf("读取网络帧失败：%v", err)
		}
		id, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析数据包 ID 失败：%v", err)
		}
		packets = append(packets, packet)
		ids = append(ids, id)
	}
	return packets, ids
}

func p2FindPacketID(ids []int32, want int32) int {
	for i, id := range ids {
		if id == want {
			return i
		}
	}
	return -1
}

// TestP2FishingParticleAndSoundNetworkOrder 覆盖浮标入水同一 tick 的网络包
// 顺序：先发 Entity Position Sync 移动包，再发入水音效，最后发水花/气泡
// 粒子；三者缺一不可，且顺序必须与 tickArrows 的统一 flush 一致。
func TestP2FishingParticleAndSoundNetworkOrder(t *testing.T) {
	instance := newP1TestServer(t)
	if !instance.arrowsEnabled {
		t.Skip("当前测试服务器未启用投射物")
	}
	w := instance.testWorld()
	const x, y, z = 4, 64, 4
	if !w.SetBlock(x, y, z, world.WaterBlock) {
		t.Fatal("设置水体失败")
	}
	player, buffer := p2NetworkCapturePlayer(t, instance, "P2FishOrder", 501, float64(x)+0.5, float64(y)+2, float64(z)+0.5)
	rod, err := item.FromName("minecraft:fishing_rod", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), rod)
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
	if !ok {
		t.Skip("缺少 fishing_bobber 实体类型")
	}
	bobber := &arrowEntity{
		ID: 9901, Dim: world.DimensionOverworld, OwnerID: player.entityID,
		X: float64(x) + 0.5, Y: float64(y) + 0.5, Z: float64(z) + 0.5,
		TypeID: typeID, Fishing: true, NoDrop: true,
	}
	instance.entityMu.Lock()
	instance.arrows[bobber.ID] = bobber
	instance.entityMu.Unlock()
	instance.tickArrows([]*session{player})
	packets, ids := p2DrainCapturePackets(t, buffer)
	moveIdx := p2FindPacketID(ids, protocol.PlayPacketIDEntityPositionSync)
	soundIdx := p2FindPacketID(ids, protocol.PlayPacketIDSoundEffect)
	particleIdx := p2FindPacketID(ids, protocol.PlayPacketIDLevelParticles)
	if moveIdx < 0 || soundIdx < 0 || particleIdx < 0 {
		t.Fatalf("入水网络包缺失：ids=%v", ids)
	}
	if !(moveIdx < soundIdx && soundIdx < particleIdx) {
		t.Fatalf("入水包顺序 = move@%d sound@%d particle@%d，want move < sound < particle", moveIdx, soundIdx, particleIdx)
	}
	_ = packets
	if !bobber.FishingInWater {
		t.Fatal("浮标未进入水体，测试未覆盖入水包路径")
	}
}

// TestP2FireworkExpiryNetworkPacketBoundary 覆盖烟花寿命结束时的 Explode
// 网络包边界：半径 0、统计破坏方块数 0、ParticleExplosion 粒子且无方块碎片；
// 随后在同一 tick 移除烟花实体。
func TestP2FireworkExpiryNetworkPacketBoundary(t *testing.T) {
	instance := newP1TestServer(t)
	if !instance.arrowsEnabled || instance.fireworkRocketTypeID == 0 {
		t.Skip("当前测试服务器未启用烟花实体")
	}
	const x, y, z = 4.5, 64.5, 4.5
	player, buffer := p2NetworkCapturePlayer(t, instance, "P2FireworkNet", 502, x, y, z)
	firework := &arrowEntity{
		ID: 9902, Dim: world.DimensionOverworld, TypeID: instance.fireworkRocketTypeID,
		X: x, Y: y, Z: z, Firework: true, FireworkLife: 5, AgeTicks: 4, NoDrop: true,
	}
	instance.entityMu.Lock()
	instance.arrows[firework.ID] = firework
	instance.entityMu.Unlock()
	instance.tickArrows([]*session{player})
	packets, ids := p2DrainCapturePackets(t, buffer)
	explosionIdx := p2FindPacketID(ids, protocol.PlayPacketIDExplosion)
	destroyIdx := p2FindPacketID(ids, protocol.PlayPacketIDEntityDestroy)
	if explosionIdx < 0 || destroyIdx < 0 {
		t.Fatalf("烟花到期网络包缺失：ids=%v", ids)
	}
	if destroyIdx <= explosionIdx {
		t.Fatalf("烟花到期包顺序 = explosion@%d destroy@%d，want explosion before destroy", explosionIdx, destroyIdx)
	}
	packet := packets[explosionIdx]
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	gx, offset, err := protocol.DecodeFloat64(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	gy, offset, err := protocol.DecodeFloat64(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	gz, offset, err := protocol.DecodeFloat64(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if gx != x || gy != y || gz != z {
		t.Fatalf("爆炸中心 = (%v,%v,%v)，want (%v,%v,%v)", gx, gy, gz, x, y, z)
	}
	radius, offset, err := protocol.DecodeFloat32(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	blockCount, offset, err := protocol.DecodeInt32(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if radius != 0 || blockCount != 0 {
		t.Fatalf("烟花爆炸 radius=%v blockCount=%d，want 0/0", radius, blockCount)
	}
	if offset >= len(packet) || packet[offset] != 0 {
		t.Fatalf("playerKnockback 应为 false，payload=%x", packet)
	}
	offset++
	particle, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += n
	if particle != protocol.ParticleExplosion {
		t.Fatalf("烟花爆炸粒子 = %d，want %d", particle, protocol.ParticleExplosion)
	}
	sound, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += n
	if sound <= 1 {
		t.Fatalf("烟花爆炸音效 holder = %d，want >1", sound)
	}
	blockParticles, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += n
	if blockParticles != 0 {
		t.Fatalf("烟花爆炸方块碎片数 = %d，want 0", blockParticles)
	}
	if offset != len(packet) {
		t.Fatalf("烟花 Explode 包尾长度不匹配：解析 %d / 总长度 %d", offset, len(packet))
	}
	destroyPacket := packets[destroyIdx]
	_, destroyOffset, err := protocol.DecodeVarInt(destroyPacket)
	if err != nil {
		t.Fatal(err)
	}
	count, n, err := protocol.DecodeVarInt(destroyPacket[destroyOffset:])
	if err != nil {
		t.Fatal(err)
	}
	destroyOffset += n
	if count != 1 {
		t.Fatalf("移除实体数量 = %d，want 1", count)
	}
	removedID, _, err := protocol.DecodeVarInt(destroyPacket[destroyOffset:])
	if err != nil {
		t.Fatal(err)
	}
	if removedID != firework.ID {
		t.Fatalf("移除实体 ID = %d，want %d", removedID, firework.ID)
	}
}
