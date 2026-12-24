//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func p3PosePacketInEnvs(envs []mobEnvironment, want []byte) bool {
	for _, env := range envs {
		for _, packet := range env.packets {
			if bytes.Equal(packet, want) {
				return true
			}
		}
	}
	return false
}

func TestP3BreezePoseAndWindChargeSpread(t *testing.T) {
	instance, player := joinP1Server(t, "P3Breeze")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	w := instance.testWorld()
	m := instance.addMob(world.DimensionOverworld, mobBreeze, px+6, py, pz)
	if m == nil {
		t.Fatal("failed to spawn breeze")
	}
	instance.entityMu.Lock()
	m.LeapCooldown = 0
	m.ShootCooldown = 30
	instance.entityMu.Unlock()
	stats := mobKinds[mobBreeze]
	step := func() *aiContext {
		ctx := instance.resetAIContext(m, w, nil, stats)
		ctx.senses.nearest = player
		ctx.senses.nearestDistance = 20
		breezeFightTick(ctx)
		return ctx
	}
	instance.entityMu.Lock()
	ctx := step()
	instance.entityMu.Unlock()
	if m.BreezePose != breezePoseInhaling {
		t.Fatalf("breeze charge pose = %d, want INHALING", m.BreezePose)
	}
	wantInhale := protocol.EncodeEntityMetadataPose(m.ID, protocol.EntityMetadataPoseIndex, breezePoseInhaling)
	if !p3PosePacketInEnvs(ctx.q.envs, wantInhale) {
		t.Fatal("breeze inhale pose packet was not emitted")
	}
	instance.entityMu.Lock()
	for i := 0; i < breezeLongJumpInhaleTicks; i++ {
		step()
	}
	instance.entityMu.Unlock()
	if m.BreezePose != breezePoseLongJumping {
		t.Fatalf("breeze jump pose = %d, want LONG_JUMPING", m.BreezePose)
	}
	// 射击阶段：目标 10 格视线通畅，风弹携带散布参数。
	m.BreezeJumpTicks = 0
	m.BreezeJumpCharge = 0
	m.BreezePose = breezePoseStanding
	m.ShootCooldown = 0
	player.setPlayerPosition(float64(int(px))+10.5, py, float64(int(pz))+0.5, 0, 0)
	instance.entityMu.Lock()
	ctx = instance.resetAIContext(m, w, nil, stats)
	ctx.senses.nearest = player
	ctx.senses.nearestDistance = 10
	breezeFightTick(ctx)
	instance.entityMu.Unlock()
	if len(ctx.q.arrows) != 1 || ctx.q.arrows[0].spread != breezeWindChargeSpread {
		t.Fatalf("breeze wind charge spread = %+v", ctx.q.arrows)
	}
}

func TestP3WardenPoseTransitions(t *testing.T) {
	instance, _ := joinP1Server(t, "P3Warden")
	w := instance.testWorld()
	m := instance.addMob(world.DimensionOverworld, mobWarden, 8.5, 70, 8.5)
	if m == nil {
		t.Fatal("failed to spawn warden")
	}
	instance.entityMu.Lock()
	m.WardenEmergeTicks = 1
	ctx := instance.resetAIContext(m, w, nil, mobKinds[mobWarden])
	wardenIdleTick(ctx)
	instance.entityMu.Unlock()
	if m.WardenPose != wardenPoseEmerging {
		t.Fatalf("warden emerge pose = %d, want EMERGING", m.WardenPose)
	}
	want := protocol.EncodeEntityMetadataPose(m.ID, protocol.EntityMetadataPoseIndex, wardenPoseEmerging)
	if !p3PosePacketInEnvs(ctx.q.envs, want) {
		t.Fatal("warden emerge pose packet was not emitted")
	}
	instance.entityMu.Lock()
	m.WardenEmergeTicks = 0
	m.WardenSniffCooldown = 0
	ctx = instance.resetAIContext(m, w, nil, mobKinds[mobWarden])
	wardenIdleTick(ctx)
	instance.entityMu.Unlock()
	if m.WardenPose != wardenPoseSniffing {
		t.Fatalf("warden sniff pose = %d, want SNIFFING", m.WardenPose)
	}
}
