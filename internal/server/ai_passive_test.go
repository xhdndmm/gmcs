//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase3PassiveFamilyGoalRegistered(t *testing.T) {
	if len(passiveLandKinds) == 0 {
		t.Fatal("passiveLandKinds 为空")
	}
	for _, kind := range passiveLandKinds {
		stats := mobKinds[kind]
		if !stats.passive || stats.flying || stats.aquatic || stats.stationary {
			t.Fatalf("%s 不是可迁移的通用被动陆生生物: %+v", stats.name, stats)
		}
		spec := mobAISpecs[kind]
		if spec.tick == nil {
			t.Fatalf("%s 未注册 Goal/Selector", stats.name)
		}
		if len(spec.targetGoals) != 0 {
			t.Fatalf("%s 不应有 target goal（被动生物不索敌），got %d", stats.name, len(spec.targetGoals))
		}
		if len(spec.goals) != 1 {
			t.Fatalf("%s behavior selector 数量 = %d, want 1", stats.name, len(spec.goals))
		}
		flags := spec.goals[0].goal.Flags()
		if flags&(goalMove|goalLook|goalJump) != goalMove|goalLook|goalJump || flags&goalTarget != 0 {
			t.Fatalf("%s behavior flags = %#x, want move|look|jump", stats.name, flags)
		}
	}
}

func TestPhase3SpecialPassiveGoalRegistered(t *testing.T) {
	groups := []struct {
		name  string
		kinds []mobKind
	}{
		{"aquatic", aquaticPassiveKinds},
		{"fox", []mobKind{mobFox}},
		{"sniffer", []mobKind{mobSniffer}},
		{"armadillo", []mobKind{mobArmadillo}},
		{"villager", []mobKind{mobVillager}},
		{"bat", []mobKind{mobBat}},
		{"happy_ghast", []mobKind{mobHappyGhast}},
		{"tameable", []mobKind{mobCat, mobOcelot, mobParrot}},
	}
	for _, group := range groups {
		for _, kind := range group.kinds {
			stats := mobKinds[kind]
			if !stats.passive {
				t.Fatalf("%s/%s 不是被动生物", group.name, stats.name)
			}
			spec := mobAISpecs[kind]
			if spec.tick == nil {
				t.Fatalf("%s/%s 未注册 Goal/Selector", group.name, stats.name)
			}
			if len(spec.targetGoals) != 0 {
				t.Fatalf("%s/%s 不应有 target goal，got %d", group.name, stats.name, len(spec.targetGoals))
			}
			if len(spec.goals) != 1 {
				t.Fatalf("%s/%s behavior selector 数量 = %d, want 1", group.name, stats.name, len(spec.goals))
			}
		}
	}
}

func TestPhase3PassiveTargetNameCleared(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PassiveTarget")
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "PassiveTarget")
	px, py, pz, _, _ := player.playerPosition()
	m := instance.addMob(world.DimensionOverworld, mobCow, px+4, py, pz)
	if m == nil {
		t.Fatal("生成牛失败")
	}
	instance.entityMu.Lock()
	m.TargetName = "ShouldClear"
	instance.entityMu.Unlock()

	instance.tickMobs(instance.playerSnapshot())

	instance.entityMu.Lock()
	target := m.TargetName
	instance.entityMu.Unlock()
	if target != "" {
		t.Fatalf("被动生物 TargetName = %q, want empty", target)
	}
}
