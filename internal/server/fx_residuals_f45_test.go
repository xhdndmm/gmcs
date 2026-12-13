//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F45 音效/粒子残差测试：每项独立断言服务端实际广播的 Sound Effect /
// Level Particles 包，不依赖客户端。测试名、helper 与文件均使用 f45Fx 前缀。

// f45FxPacket 是缓冲中的一个完整 Play 包。
type f45FxPacket struct {
	id      int32
	payload []byte
}

// f45FxNewSession 构造一个已加入、带独立写缓冲的测试会话并刷新玩家快照。
func f45FxNewSession(t *testing.T, instance *Server, name string, uuidByte byte) (*session, *lockedBytesBuffer) {
	t.Helper()
	buffer := &lockedBytesBuffer{}
	player := newOfflineTestSession(t, instance, name, uuidByte, buffer)
	instance.mu.Lock()
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	t.Cleanup(func() {
		instance.mu.Lock()
		if instance.players[player.uuid] == player {
			delete(instance.players, player.uuid)
		}
		instance.publishPlayersSnapshotLocked()
		instance.mu.Unlock()
	})
	return player, buffer
}

// f45FxNewListener 构造一个只用于接收广播的已加入会话。
func f45FxNewListener(t *testing.T, instance *Server, x, y, z float64) (*session, *lockedBytesBuffer) {
	t.Helper()
	player, buffer := f45FxNewSession(t, instance, "F45FxListener", 0xF5)
	player.setPlayerPosition(x, y, z, 0, 0)
	return player, buffer
}

// f45FxPackets 读取缓冲中的全部完整包。
func f45FxPackets(t *testing.T, buffer *lockedBytesBuffer) []f45FxPacket {
	t.Helper()
	reader := bytes.NewReader(buffer.Bytes())
	var packets []f45FxPacket
	for {
		payload, err := protocol.ReadPacketWithCompression(reader, compressionThreshold)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return packets
			}
			t.Fatalf("读取数据包失败：%v", err)
		}
		id, _, err := protocol.DecodeVarInt(payload)
		if err != nil {
			t.Fatalf("解析包 ID 失败：%v", err)
		}
		packets = append(packets, f45FxPacket{id: id, payload: payload})
	}
}

// f45FxDecodeSoundID 解析 Sound Effect 包的音效 ID（协议存 ID+1）。
func f45FxDecodeSoundID(t *testing.T, payload []byte) int32 {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload) // 包 ID
	if err != nil {
		t.Fatalf("解析包 ID 失败：%v", err)
	}
	id, _, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析音效 ID 失败：%v", err)
	}
	return id - 1
}

// f45FxDecodeParticleID 解析无参数 Level Particles 包的粒子类型 ID。
func f45FxDecodeParticleID(t *testing.T, payload []byte) int32 {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload) // 包 ID
	if err != nil {
		t.Fatalf("解析包 ID 失败：%v", err)
	}
	if _, offset, err = protocol.DecodeBool(payload, offset); err != nil { // force
		t.Fatalf("解析 force 失败：%v", err)
	}
	if _, offset, err = protocol.DecodeBool(payload, offset); err != nil { // alwaysShow
		t.Fatalf("解析 alwaysShow 失败：%v", err)
	}
	for i := 0; i < 3; i++ {
		if _, offset, err = protocol.DecodeFloat64(payload, offset); err != nil {
			t.Fatalf("解析粒子坐标失败：%v", err)
		}
	}
	for i := 0; i < 4; i++ {
		if _, offset, err = protocol.DecodeFloat32(payload, offset); err != nil {
			t.Fatalf("解析粒子偏移/速度失败：%v", err)
		}
	}
	if _, offset, err = protocol.DecodeInt32(payload, offset); err != nil {
		t.Fatalf("解析粒子数量失败：%v", err)
	}
	id, _, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析粒子类型失败：%v", err)
	}
	return id
}

// f45FxFirstSoundID 返回缓冲中第一个 Sound Effect 包的音效 ID。
func f45FxFirstSoundID(t *testing.T, buffer *lockedBytesBuffer) int32 {
	t.Helper()
	for _, packet := range f45FxPackets(t, buffer) {
		if packet.id == protocol.PlayPacketIDSoundEffect {
			return f45FxDecodeSoundID(t, packet.payload)
		}
	}
	t.Fatal("没有收到 Sound Effect 包")
	return 0
}

// f45FxFirstParticleID 返回缓冲中第一个 Level Particles 包的粒子 ID。
func f45FxFirstParticleID(t *testing.T, buffer *lockedBytesBuffer) int32 {
	t.Helper()
	for _, packet := range f45FxPackets(t, buffer) {
		if packet.id == protocol.PlayPacketIDLevelParticles {
			return f45FxDecodeParticleID(t, packet.payload)
		}
	}
	t.Fatal("没有收到 Level Particles 包")
	return 0
}

// f45FxExpectedSoundID 返回注册表中的音效 ID（缺失时直接失败）。
func f45FxExpectedSoundID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		t.Fatalf("音效注册表缺少 %s", name)
	}
	return id
}

// f45FxExpectedParticleID 返回注册表中的粒子 ID（缺失时直接失败）。
func f45FxExpectedParticleID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.StaticEntryID("minecraft:particle_type", name)
	if !ok {
		t.Fatalf("粒子注册表缺少 %s", name)
	}
	return id
}

// TestF45FxBlockPlaceSound 验证放置石头方块时广播 block.stone.place。
func TestF45FxBlockPlaceSound(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 8
	groundY := hopperTestPad(t, instance, x, z, 3)
	player, buffer := f45FxNewSession(t, instance, "F45FxPlacer", 0x51)
	player.setPlayerPosition(float64(x)+2.5, float64(groundY+1), float64(z)+0.5, 0, 0)
	player.inventory.Set(0, testStack(t, "minecraft:stone", 1))

	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: groundY, Z: z, Direction: 1,
	})
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:block.stone.place"); got != want {
		t.Fatalf("放置音效 = %d, want %d", got, want)
	}
}

// TestF45FxFootstepSound 验证既有脚步节拍同时广播方块材质脚步音效。
func TestF45FxFootstepSound(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 8
	groundY := hopperTestPad(t, instance, x, z, 3)
	player, buffer := f45FxNewListener(t, instance, float64(x)+0.5, float64(groundY+1), float64(z)+0.5)
	instance.testWorld().SetBlock(x, groundY, z, world.StoneBlock)

	instance.notePlayerStep(player, float64(x)+2.5, float64(groundY+1), float64(z)+0.5,
		float64(x)+0.5, float64(z)+0.5)
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:block.stone.step"); got != want {
		t.Fatalf("脚步音效 = %d, want %d", got, want)
	}
}

// TestF45FxChestOpenSound 验证箱子开启动画同时广播 block.chest.open。
func TestF45FxChestOpenSound(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playContainerOpenCloseSoundF45(world.DimensionOverworld, [3]int{0, 100, 0}, "minecraft:chest", true)
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:block.chest.open"); got != want {
		t.Fatalf("箱子开启音效 = %d, want %d", got, want)
	}
}

// TestF45FxChestCloseSound 验证箱子关闭动画同时广播 block.chest.close。
func TestF45FxChestCloseSound(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playContainerOpenCloseSoundF45(world.DimensionOverworld, [3]int{0, 100, 0}, "minecraft:chest", false)
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:block.chest.close"); got != want {
		t.Fatalf("箱子关闭音效 = %d, want %d", got, want)
	}
}

// TestF45FxFurnaceCrackleSound 验证燃烧中的熔炉按节拍广播
// block.furnace.fire_crackle。
func TestF45FxFurnaceCrackleSound(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	state := &furnaceState{dim: world.DimensionOverworld, pos: [3]int{0, 100, 0},
		kind: registry.CookingSmelting, lit: true}
	instance.gameTicks.Store(0)
	instance.playFurnaceAmbientSoundF45(state)
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:block.furnace.fire_crackle"); got != want {
		t.Fatalf("熔炉环境音 = %d, want %d", got, want)
	}
}

// TestF45FxSnowballHitParticles 验证雪球命中产生 item_snowball 碎片粒子。
func TestF45FxSnowballHitParticles(t *testing.T) {
	particle, ok := snowballHitParticleF45(world.DimensionOverworld, 0.5, 100, 0.5)
	if !ok {
		t.Fatal("缺少 minecraft:item_snowball 粒子注册表项")
	}
	if want := f45FxExpectedParticleID(t, "minecraft:item_snowball"); particle.id != want {
		t.Fatalf("雪球粒子 = %d, want %d", particle.id, want)
	}
	if particle.count <= 0 {
		t.Fatalf("雪球粒子数量 = %d, want > 0", particle.count)
	}
}

// TestF45FxEnchantGlyphParticles 验证附魔台使用后广播 enchant 符文粒子。
func TestF45FxEnchantGlyphParticles(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	state := &enchantingState{dim: world.DimensionOverworld, pos: [3]int{0, 100, 0}}
	instance.playEnchantingGlyphParticlesF45(state)
	if got, want := f45FxFirstParticleID(t, buffer), f45FxExpectedParticleID(t, "minecraft:enchant"); got != want {
		t.Fatalf("附魔台粒子 = %d, want %d", got, want)
	}
}

// TestF45FxPotionBreakSound 验证喷溅药水碎裂广播 splash_potion.break。
func TestF45FxPotionBreakSound(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playPotionBreakSoundF45(world.DimensionOverworld, 0.5, 100, 0.5)
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:entity.splash_potion.break"); got != want {
		t.Fatalf("药水碎裂音效 = %d, want %d", got, want)
	}
}

// TestF45FxPotionBreakParticles 验证喷溅药水碎裂广播 splash 粒子。
func TestF45FxPotionBreakParticles(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playPotionBreakParticlesF45(world.DimensionOverworld, 0.5, 100, 0.5)
	if got, want := f45FxFirstParticleID(t, buffer), f45FxExpectedParticleID(t, "minecraft:splash"); got != want {
		t.Fatalf("药水碎裂粒子 = %d, want %d", got, want)
	}
}

// TestF45FxFishingSplashParticles 验证钓鱼浮标首次入水产生 splash 水花。
func TestF45FxFishingSplashParticles(t *testing.T) {
	particle, ok := fishingWaterEntryParticleF45(world.DimensionOverworld, 0.5, 100, 0.5)
	if !ok {
		t.Fatal("缺少 minecraft:splash 粒子注册表项")
	}
	if want := f45FxExpectedParticleID(t, "minecraft:splash"); particle.id != want {
		t.Fatalf("钓鱼水花粒子 = %d, want %d", particle.id, want)
	}
	if particle.count <= 0 {
		t.Fatalf("钓鱼水花粒子数量 = %d, want > 0", particle.count)
	}
}

// TestF45FxCrossbowLoadingStartSound 验证弩开始装填广播 loading_start。
func TestF45FxCrossbowLoadingStartSound(t *testing.T) {
	instance := newHopperTestServer(t)
	player, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playCrossbowLoadingSoundF45(player, fxCrossbowLoadingStartF45)
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:item.crossbow.loading_start"); got != want {
		t.Fatalf("弩装填音效 = %d, want %d", got, want)
	}
}

// TestF45FxShieldBreakSound 验证盾牌耐久耗尽广播 item.shield.break。
func TestF45FxShieldBreakSound(t *testing.T) {
	instance := newHopperTestServer(t)
	player, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playShieldBreakSoundF45(player)
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:item.shield.break"); got != want {
		t.Fatalf("盾牌破损音效 = %d, want %d", got, want)
	}
}

// TestF45FxEndermanTeleportParticles 验证末影人传送入口返回 portal 粒子包。
func TestF45FxEndermanTeleportParticles(t *testing.T) {
	payload := endermanTeleportParticlePacketF45(1.5, 100, 2.5)
	if payload == nil {
		t.Fatal("缺少 minecraft:portal 粒子注册表项")
	}
	if got, want := f45FxDecodeParticleID(t, payload), f45FxExpectedParticleID(t, "minecraft:portal"); got != want {
		t.Fatalf("末影人传送粒子 = %d, want %d", got, want)
	}
}

// TestF45FxExperienceBottleBreakSound 验证附魔之瓶碎裂广播经验瓶音效。
func TestF45FxExperienceBottleBreakSound(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playExperienceBottleBreakSoundF45(experienceBottleBreak{
		dim: world.DimensionOverworld, x: 0.5, y: 100, z: 0.5,
	})
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:entity.experience_bottle.throw"); got != want {
		t.Fatalf("附魔之瓶碎裂音效 = %d, want %d", got, want)
	}
}

// TestF45FxExperienceBottleBreakParticles 验证附魔之瓶碎裂广播 item_slime 粒子。
func TestF45FxExperienceBottleBreakParticles(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playExperienceBottleBreakParticlesF45(experienceBottleBreak{
		dim: world.DimensionOverworld, x: 0.5, y: 100, z: 0.5,
	})
	if got, want := f45FxFirstParticleID(t, buffer), f45FxExpectedParticleID(t, "minecraft:item_slime"); got != want {
		t.Fatalf("附魔之瓶碎裂粒子 = %d, want %d", got, want)
	}
}

// TestF45FxFireAmbientSound 验证火焰计划刻广播 block.fire.ambient。
func TestF45FxFireAmbientSound(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playFireAmbientSoundF45(world.DimensionOverworld, [3]int{0, 100, 0})
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:block.fire.ambient"); got != want {
		t.Fatalf("火焰环境音 = %d, want %d", got, want)
	}
}

// TestF45FxCampfireCrackleSound 验证点燃营火广播 block.campfire.crackle。
func TestF45FxCampfireCrackleSound(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	state := &campfireState{dim: world.DimensionOverworld, pos: [3]int{0, 100, 0}, lit: true}
	instance.playCampfireCrackleSoundF45(state)
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:block.campfire.crackle"); got != want {
		t.Fatalf("营火噼啪音效 = %d, want %d", got, want)
	}
}

// TestF45FxCampfireSmokeParticles 验证点燃营火广播 cosy smoke 粒子。
func TestF45FxCampfireSmokeParticles(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	state := &campfireState{dim: world.DimensionOverworld, pos: [3]int{0, 100, 0}, lit: true}
	instance.playCampfireSmokeParticlesF45(state)
	if got, want := f45FxFirstParticleID(t, buffer), f45FxExpectedParticleID(t, "minecraft:campfire_cosy_smoke"); got != want {
		t.Fatalf("营火烟雾粒子 = %d, want %d", got, want)
	}
}

// TestF45FxPortalAmbientSound 验证下界传送门环境音广播。
func TestF45FxPortalAmbientSound(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.gameTicks.Store(0)
	instance.playPortalAmbientSoundF45(world.DimensionOverworld, 0.5, 100, 0.5)
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:block.portal.ambient"); got != want {
		t.Fatalf("传送门环境音 = %d, want %d", got, want)
	}
}

// TestF45FxRespawnAnchorDepleteSound 验证重生锚最后一点充能消耗时广播 deplete。
func TestF45FxRespawnAnchorDepleteSound(t *testing.T) {
	instance := newHopperTestServer(t)
	_, buffer := f45FxNewListener(t, instance, 0.5, 100, 0.5)
	instance.playRespawnAnchorDepleteSoundF45(world.DimensionOverworld, [3]int{0, 100, 0})
	if got, want := f45FxFirstSoundID(t, buffer), f45FxExpectedSoundID(t, "minecraft:block.respawn_anchor.deplete"); got != want {
		t.Fatalf("重生锚耗尽音效 = %d, want %d", got, want)
	}
}
