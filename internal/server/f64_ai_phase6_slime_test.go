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

func TestPhase6SlimeBrainRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobSlime, mobMagmaCube} {
		spec := mobAISpecs[kind]
		if spec.brain == nil || len(spec.brain.activities) != 2 ||
			spec.brain.activities[0].activity != brainActivityFight ||
			spec.brain.activities[1].activity != brainActivityIdle {
			t.Fatalf("%s Brain 注册异常: %+v", mobKinds[kind].name, spec.brain)
		}
	}
}

func TestPhase6SlimeMagmaSizeHealthAndMetadata(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Slime")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	slime := instance.addMobSized(world.DimensionOverworld, mobSlime, px, py, pz, 2)
	magma := instance.addMobSized(world.DimensionOverworld, mobMagmaCube, px+3, py, pz, 1)
	if slime == nil || magma == nil {
		t.Fatal("生成史莱姆/岩浆怪失败")
	}
	instance.entityMu.Lock()
	slimeSize, slimeHealth := slime.Size, slime.Health
	magmaSize, magmaHealth := magma.Size, magma.Health
	slimePackets := mobMetadataPackets(slime)
	instance.entityMu.Unlock()
	if slimeSize != 2 || slimeHealth != 4 {
		t.Fatalf("Slime size/health = %d/%v, want 2/4", slimeSize, slimeHealth)
	}
	if magmaSize != 1 || magmaHealth != 4 {
		t.Fatalf("MagmaCube size/health = %d/%v, want 1/4", magmaSize, magmaHealth)
	}
	want := protocol.EncodeEntityMetadataVarInt(slime.ID, protocol.EntityMetadataSlimeSizeIndex, 2)
	found := false
	for _, p := range slimePackets {
		if string(p) == string(want) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Slime 元数据缺少 DATA_SIZE=2")
	}
	if slimeAttackDamage(slime) != 2 || slimeAttackDamage(magma) != 3 {
		t.Fatalf("体型伤害异常: slime=%v magma=%v", slimeAttackDamage(slime), slimeAttackDamage(magma))
	}
}

func TestPhase6SlimeJumpAndSplit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6SlimeJump")
	defer conn.Close()
	player := findSession(t, instance, "Phase6SlimeJump")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	slime := instance.addMobSized(world.DimensionOverworld, mobSlime, px+5, py, pz, 2)
	if slime == nil {
		t.Fatal("生成史莱姆失败")
	}
	startY := slime.Y
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := slime.AI.brainActivity
	jumpTicks := slime.SlimeJumpTicks
	y := slime.Y
	instance.entityMu.Unlock()
	if act != brainActivityFight {
		t.Fatalf("Slime Activity = %v, want fight", act)
	}
	if jumpTicks <= 0 || y <= startY {
		t.Fatalf("Slime 未起跳: jumpTicks=%d y=%v start=%v", jumpTicks, y, startY)
	}
	// 杀死大史莱姆应分裂出 2 只 size=1、health=1 的小史莱姆。
	instance.entityMu.Lock()
	slime.Dead = true
	slime.Health = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	small := 0
	for _, m := range instance.mobs {
		if m.Kind == mobSlime && m.Size == 1 && !m.Dead && m.Health == 1 {
			small++
		}
	}
	instance.entityMu.Unlock()
	if small < 2 {
		t.Fatalf("Slime 分裂小个体数量 = %d, want >=2 (size1 health1)", small)
	}
}
