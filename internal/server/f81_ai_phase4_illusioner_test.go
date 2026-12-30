//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func setupIllusionerSpellTest(t *testing.T, name string, difficulty config.Difficulty) (*Server, *session, *mob) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	t.Cleanup(func() { conn.Close() })
	instance.difficulty.Store(uint32(difficulty))
	player := findSession(t, instance, name)
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	player.setPlayerPosition(px, py, pz, 0, 0)
	illu := instance.addMob(world.DimensionOverworld, mobIllusioner, px+6, py, pz)
	if illu == nil {
		t.Fatal("生成幻术师失败")
	}
	return instance, player, illu
}

func tickIllusionerTest(instance *Server, count int) {
	for i := 0; i < count; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
}

func TestPhase4IllusionerSpells(t *testing.T) {
	instance, player, illu := setupIllusionerSpellTest(t, "Phase4Illu", config.DifficultyHard)

	// 第一次施法必须是高优先级的镜像隐身（DISAPPEAR id 4），而不是失明。
	tickIllusionerTest(instance, 1)
	instance.entityMu.Lock()
	if illu.illusionerState().SpellID != illusionerSpellMirrorID || illu.illusionerState().SpellCastTicks != 20 ||
		illu.illusionerState().SpellWarmup != 10 || illu.illusionerState().MirrorCooldown != 340 {
		instance.entityMu.Unlock()
		t.Fatalf("初始镜像施法状态异常: id=%d cast=%d warmup=%d cd=%d",
			illu.illusionerState().SpellID, illu.illusionerState().SpellCastTicks, illu.illusionerState().SpellWarmup, illu.illusionerState().MirrorCooldown)
	}
	if illu.Effects[registry.MobEffectInvisibility].active {
		instance.entityMu.Unlock()
		t.Fatal("镜像施法在 warmup 前就进入隐身")
	}
	latePackets := mobMetadataPackets(illu)
	instance.entityMu.Unlock()
	foundSpell := false
	for _, packet := range latePackets {
		if index, serializer := entityMetadataPacketFields(t, packet); index == protocol.EntityMetadataSpellCastingIndex && serializer == 0 {
			foundSpell = true
		}
	}
	if !foundSpell {
		t.Fatal("迟到跟踪元数据缺少 DATA_SPELL_CASTING_ID（索引 17，Byte）")
	}

	// warmup adjustedTickDelay(20)=10，第 10 个后续 tick 生效。
	tickIllusionerTest(instance, 10)
	instance.entityMu.Lock()
	invis := illu.Effects[registry.MobEffectInvisibility]
	shared := mobSharedFlags(illu)
	castTicks := illu.illusionerState().SpellCastTicks
	instance.entityMu.Unlock()
	if !invis.active || invis.duration < illusionerMirrorInvisibilityTicks-1 {
		t.Fatalf("镜像隐身未在 warmup 后生效: %+v", invis)
	}
	if shared&entitySharedFlagInvisible == 0 {
		t.Fatal("隐身效果生效后共享 flags 缺少 invisible 位，客户端不会渲染镜像")
	}
	if castTicks <= 0 {
		t.Fatal("施法总时长提前结束")
	}

	// 施法总时长 20 tick 后清除 DATA_SPELL_CASTING_ID。
	tickIllusionerTest(instance, 10)
	instance.entityMu.Lock()
	if illu.illusionerState().SpellID != 0 || illu.illusionerState().SpellCastTicks != 0 {
		instance.entityMu.Unlock()
		t.Fatalf("施法结束后未清理状态: id=%d cast=%d", illu.illusionerState().SpellID, illu.illusionerState().SpellCastTicks)
	}
	instance.entityMu.Unlock()

	// Hard 难度下，同一目标在镜像施法结束后应转入失明（BLINDNESS id 5）。
	tickIllusionerTest(instance, 1)
	instance.entityMu.Lock()
	if illu.illusionerState().SpellID != illusionerSpellBlindnessID ||
		illu.illusionerState().BlindnessCooldown != 180 ||
		illu.illusionerState().LastBlindTargetID != int32(player.entityID) {
		instance.entityMu.Unlock()
		t.Fatalf("失明施法未启动或字段异常: id=%d cd=%d last=%d player=%d",
			illu.illusionerState().SpellID, illu.illusionerState().BlindnessCooldown, illu.illusionerState().LastBlindTargetID, player.entityID)
	}
	instance.entityMu.Unlock()
	if player.hasEffect(registry.MobEffectBlindness) {
		t.Fatal("失明在 warmup 前就生效")
	}
	tickIllusionerTest(instance, 10)
	if !player.hasEffect(registry.MobEffectBlindness) {
		t.Fatal("失明施法 warmup 后未施加失明")
	}

	instance.entityMu.Lock()
	mobCount := len(instance.mobs)
	instance.entityMu.Unlock()
	if mobCount != 1 {
		t.Fatalf("原版镜像是客户端渲染偏移，服务端不应生成假分身实体；当前 mob 数=%d", mobCount)
	}
}

func TestPhase4IllusionerBlindnessRequiresHard(t *testing.T) {
	instance, player, illu := setupIllusionerSpellTest(t, "Phase4IlluNormal", config.DifficultyNormal)

	tickIllusionerTest(instance, 30) // 完成 20 tick 镜像施法并越过失明可启动时刻
	instance.entityMu.Lock()
	if illu.illusionerState().SpellID == illusionerSpellBlindnessID || illu.illusionerState().LastBlindTargetID != 0 {
		instance.entityMu.Unlock()
		t.Fatalf("Normal 难度不应启动失明: id=%d last=%d", illu.illusionerState().SpellID, illu.illusionerState().LastBlindTargetID)
	}
	instance.entityMu.Unlock()
	if player.hasEffect(registry.MobEffectBlindness) {
		t.Fatal("Normal 难度不应施加失明")
	}

	// 隐身期间即使冷却归零，镜像法术也不能重叠施放。
	instance.entityMu.Lock()
	illu.illusionerState().MirrorCooldown = 0
	instance.entityMu.Unlock()
	tickIllusionerTest(instance, 1)
	instance.entityMu.Lock()
	if illu.illusionerState().SpellID == illusionerSpellMirrorID {
		instance.entityMu.Unlock()
		t.Fatal("隐身效果仍激活时不应重复施放镜像")
	}
	illu.Effects[registry.MobEffectInvisibility].active = false
	instance.entityMu.Unlock()
	tickIllusionerTest(instance, 1)
	instance.entityMu.Lock()
	restarted := illu.illusionerState().SpellID == illusionerSpellMirrorID
	instance.entityMu.Unlock()
	if !restarted {
		t.Fatal("隐身结束后镜像冷却归零应重新施放")
	}
}
