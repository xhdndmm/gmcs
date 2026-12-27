//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestEyeOfEnderSpawnsFliesAndDropsOrShatters(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.WorldSeed = 4321
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	if instance.eyeOfEnderTypeID == 0 {
		t.Skip("eye_of_ender entity type missing in registry")
	}

	buf := &bytes.Buffer{}
	player := &session{server: instance, writer: buf, name: "Steve", uuid: [16]byte{1}}
	player.setPlayerPosition(0.5, 64, 0.5, 0, 0)
	player.joined.Store(true)
	instance.mu.Lock()
	instance.players[player.uuid] = player
	instance.mu.Unlock()

	eyeStack, err := item.FromName("minecraft:ender_eye", 2)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, eyeStack)
	instance.useEnderEye(player)

	if got := player.inventory.Get(0).Count; got != 1 {
		t.Fatalf("expected 1 ender_eye left after throw, got %d", got)
	}
	instance.entityMu.Lock()
	if len(instance.eyeOfEnders) != 1 {
		instance.entityMu.Unlock()
		t.Fatalf("expected 1 eye_of_ender entity, got %d", len(instance.eyeOfEnders))
	}
	var spawned *eyeOfEnderEntity
	for _, e := range instance.eyeOfEnders {
		spawned = e
	}
	spawned.SurviveAfterDeath = true
	startX, startZ := spawned.X, spawned.Z
	instance.entityMu.Unlock()

	// 推进 10 tick 应朝目标移动。
	for i := 0; i < 10; i++ {
		instance.tickEyeOfEnders([]*session{player})
	}
	instance.entityMu.Lock()
	movedDist := math.Hypot(spawned.X-startX, spawned.Z-startZ)
	instance.entityMu.Unlock()
	if movedDist < 0.5 {
		t.Fatalf("eye_of_ender barely moved after 10 ticks: dist=%.3f", movedDist)
	}

	// 推进至超过 80 tick：应移除实体并生成 1 个 ender_eye 掉落物。
	for i := 0; i < 80; i++ {
		instance.tickEyeOfEnders([]*session{player})
	}
	instance.entityMu.Lock()
	remEyes := len(instance.eyeOfEnders)
	foundDrop := false
	enderEyeID, _ := registry.ItemID("minecraft:ender_eye")
	for _, it := range instance.items {
		if it.Stack.ItemID == enderEyeID {
			foundDrop = true
			break
		}
	}
	instance.entityMu.Unlock()
	if remEyes != 0 {
		t.Fatalf("expected 0 eye_of_ender after 90 ticks, got %d", remEyes)
	}
	if !foundDrop {
		t.Fatal("expected surviving eye_of_ender to drop minecraft:ender_eye item")
	}

	// 碎裂路径（SurviveAfterDeath=false）：不掉落物品并广播 2003 粒子事件。
	buf.Reset()
	shatterEye := instance.spawnEyeOfEnder(world.DimensionOverworld, 10, 66, 10, 50, 64, 10, false)
	if shatterEye == nil {
		t.Fatal("spawnEyeOfEnder returned nil")
	}
	instance.entityMu.Lock()
	itemsBefore := len(instance.items)
	shatterEye.Life = eyeOfEnderLifeMax
	instance.entityMu.Unlock()
	instance.tickEyeOfEnders([]*session{player})
	instance.entityMu.Lock()
	itemsAfter := len(instance.items)
	instance.entityMu.Unlock()
	if itemsAfter != itemsBefore {
		t.Fatalf("shattering eye_of_ender should not spawn drop: before=%d after=%d", itemsBefore, itemsAfter)
	}
	// 验证输出缓冲中含 WorldEvent 2003。
	var sawWorldEvent2003 bool
	for _, pkt := range decodePacketFrames(t, buf.Bytes()) {
		r := bytes.NewReader(pkt)
		id, err := protocol.ReadVarInt(r)
		if err != nil || id != int32(protocol.PlayPacketIDWorldEvent) {
			continue
		}
		var ev [4]byte
		if _, err := r.Read(ev[:]); err == nil && int32(binary.BigEndian.Uint32(ev[:])) == worldEventEyeOfEnderShatter {
			sawWorldEvent2003 = true
			break
		}
	}
	if !sawWorldEvent2003 {
		t.Fatal("expected WorldEvent 2003 on eye_of_ender shatter")
	}
}

func TestAreaEffectCloudCustomParticlesAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Op"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })

	buf := &bytes.Buffer{}
	player := &session{server: instance, writer: buf, name: "Op", uuid: [16]byte{2}}
	player.setPlayerPosition(8, 70, 8, 0, 0)

	// 1. 简单无负载粒子 minecraft:flame
	instance.handleCommand(player, `/summon minecraft:area_effect_cloud 8 70 8 {Radius:3.0f,Duration:200,custom_particle:"minecraft:flame"}`)
	// 2. 复合粒子 minecraft:dust（RGB + scale）
	instance.handleCommand(player, `/summon minecraft:area_effect_cloud 9 70 8 {Radius:3.0f,Duration:200,custom_particle:{type:"minecraft:dust",color:16711680,scale:1.5f}}`)
	// 3. 复合粒子 minecraft:entity_effect（ARGB color）
	instance.handleCommand(player, `/summon minecraft:area_effect_cloud 10 70 8 {Radius:3.0f,Duration:200,custom_particle:{type:"minecraft:entity_effect",color:65280}}`)
	// 4. 未知粒子应报错
	buf.Reset()
	instance.handleCommand(player, `/summon minecraft:area_effect_cloud 11 70 8 {custom_particle:"minecraft:nonexistent_particle"}`)
	if out := sessionOutputText(t, buf.Bytes()); !strings.Contains(out, "未知粒子类型") {
		t.Fatalf("expected unknown particle error, got %q", out)
	}

	instance.entityMu.Lock()
	if len(instance.areaEffectClouds) != 3 {
		instance.entityMu.Unlock()
		t.Fatalf("expected 3 area_effect_cloud entities, got %d", len(instance.areaEffectClouds))
	}
	flameCloud := instance.areaEffectClouds[0]
	dustCloud := instance.areaEffectClouds[1]
	effectCloud := instance.areaEffectClouds[2]
	instance.entityMu.Unlock()

	if flameCloud.spawnParticle != "minecraft:flame" {
		t.Fatalf("flameCloud.spawnParticle = %q", flameCloud.spawnParticle)
	}
	if dustCloud.spawnParticle != "minecraft:dust" || dustCloud.particleColor != 16711680 || dustCloud.particleScale != 1.5 {
		t.Fatalf("dustCloud unexpected fields: %+v", dustCloud)
	}
	if effectCloud.spawnParticle != "minecraft:entity_effect" || effectCloud.particleColor != 65280 {
		t.Fatalf("effectCloud unexpected fields: %+v", effectCloud)
	}

	// 验证编码长度差异：flame 不含附加字节，entity_effect 多 4 字节，dust 多 8 字节。
	flamePkt := dragonBreathCloudParticlePacket(flameCloud)
	effectPkt := dragonBreathCloudParticlePacket(effectCloud)
	dustPkt := dragonBreathCloudParticlePacket(dustCloud)
	if len(flamePkt) == 0 || len(effectPkt) == 0 || len(dustPkt) == 0 {
		t.Fatalf("empty particle packets: flame=%d effect=%d dust=%d", len(flamePkt), len(effectPkt), len(dustPkt))
	}
	if len(dustPkt) <= len(flamePkt) {
		t.Fatalf("expected dust packet (%d) longer than flame packet (%d)", len(dustPkt), len(flamePkt))
	}

	// 验证持久化保存/重载保留自定义粒子字段。
	if err := instance.saveEntities(); err != nil {
		t.Fatalf("saveEntities: %v", err)
	}
	instance.entityMu.Lock()
	instance.areaEffectClouds = nil
	instance.entityMu.Unlock()
	if err := instance.loadEntitiesFor(world.DimensionOverworld); err != nil {
		t.Fatalf("loadEntities: %v", err)
	}
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if len(instance.areaEffectClouds) != 3 {
		t.Fatalf("expected 3 clouds after reload, got %d", len(instance.areaEffectClouds))
	}
	if instance.areaEffectClouds[1].spawnParticle != "minecraft:dust" ||
		instance.areaEffectClouds[1].particleColor != 16711680 ||
		instance.areaEffectClouds[1].particleScale != 1.5 {
		t.Fatalf("reloaded dust cloud lost custom particle fields: %+v", instance.areaEffectClouds[1])
	}
}

func TestRaidCaptainEquipsOminousBanner(t *testing.T) {
	banner, ok := ominousBannerStack()
	if !ok || banner.Count <= 0 {
		t.Fatal("ominousBannerStack failed")
	}
	whiteBannerID, err := registry.ItemID("minecraft:white_banner")
	if err != nil || banner.ItemID != whiteBannerID {
		t.Fatalf("expected white_banner ID %d, got %d", whiteBannerID, banner.ItemID)
	}
	if banner.CustomName != "Ominous Banner" {
		t.Fatalf("expected CustomName Ominous Banner, got %q", banner.CustomName)
	}

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })

	raid := &raidState{
		ID: 1, Dim: world.DimensionOverworld, CenterX: 0.5, CenterY: 64, CenterZ: 0.5, Wave: 1,
	}
	instance.raidMu.Lock()
	if instance.raids == nil {
		instance.raids = make(map[int32]*raidState)
	}
	instance.raids[raid.ID] = raid
	instance.raidMu.Unlock()
	instance.spawnRaidWave(raid, 1)

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var foundCaptain bool
	for _, m := range instance.mobs {
		if m.RaidCaptain {
			foundCaptain = true
			head := m.Equipment[protocol.EquipmentHead]
			if head.ItemID != whiteBannerID || head.CustomName != "Ominous Banner" {
				t.Fatalf("raid captain head slot = %+v, want Ominous Banner", head)
			}
		}
	}
	if !foundCaptain {
		t.Fatal("no raid captain spawned in wave 1")
	}
}

func decodePacketFrames(t *testing.T, data []byte) [][]byte {
	t.Helper()
	var frames [][]byte
	r := bytes.NewReader(data)
	for r.Len() > 0 {
		length, err := protocol.ReadVarInt(r)
		if err != nil || int(length) <= 0 || int(length) > r.Len() {
			break
		}
		frame := make([]byte, int(length))
		if _, err := r.Read(frame); err != nil {
			break
		}
		// 跳过 WritePacketWithCompression 的 dataLength=0 前缀（若存在）。
		if len(frame) > 1 && frame[0] == 0 {
			frame = frame[1:]
		}
		frames = append(frames, frame)
	}
	return frames
}
