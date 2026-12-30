//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"testing"

	"gmcs/internal/config"
)

// TestCommandStatePersists 验证 /tag 与 /scoreboard 状态跨服务器重启保留。
func TestCommandStatePersists(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	first.scoreboardMu.Lock()
	first.objectives = map[string]*scoreboardObjective{
		"points": {name: "points", criteria: "dummy", display: "Points"},
	}
	first.scores = map[string]map[string]int32{
		"points": {"Alice": 7},
	}
	team := newScoreboardTeam("red")
	team.display = "Red Team"
	team.prefix = "[R] "
	team.color = 12
	team.options = 1
	team.nametagVisibility = 2
	team.collisionRule = 1
	team.members["Alice"] = struct{}{}
	first.teams = map[string]*scoreboardTeam{"red": team}
	first.scoreboardMu.Unlock()
	uuid := [16]byte{1, 2, 3, 4}
	first.setEntityTags(uuid, []string{"alpha", "beta"})
	if err := first.closeWorlds(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	second.scoreboardMu.Lock()
	if objective := second.objectives["points"]; objective == nil || objective.display != "Points" {
		t.Fatalf("objective = %+v", objective)
	}
	if got := second.scores["points"]["Alice"]; got != 7 {
		t.Fatalf("score = %d, want 7", got)
	}
	restoredTeam := second.teams["red"]
	if restoredTeam == nil {
		second.scoreboardMu.Unlock()
		t.Fatal("team was not restored")
	}
	if restoredTeam.display != "Red Team" || restoredTeam.prefix != "[R] " ||
		restoredTeam.color != 12 || restoredTeam.options != 1 ||
		restoredTeam.nametagVisibility != 2 || restoredTeam.collisionRule != 1 {
		second.scoreboardMu.Unlock()
		t.Fatalf("restored team = %+v", restoredTeam)
	}
	if _, ok := restoredTeam.members["Alice"]; !ok {
		second.scoreboardMu.Unlock()
		t.Fatal("team member was not restored")
	}
	second.scoreboardMu.Unlock()
	tags := second.entityTagsOf(uuid)
	if len(tags) != 2 || tags[0] != "alpha" || tags[1] != "beta" {
		t.Fatalf("tags = %v", tags)
	}
}

// TestCommandStateRemovesEmptyFile 验证清空记分板/队伍后旧 command_state.json
// 会被删除，避免重启时“复活”已删除状态。
func TestCommandStateRemovesEmptyFile(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	instance.scoreboardMu.Lock()
	instance.teams = map[string]*scoreboardTeam{"red": newScoreboardTeam("red")}
	instance.scoreboardMu.Unlock()
	if err := instance.saveCommandState(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(instance.commandStatePath()); err != nil {
		t.Fatalf("command_state.json not written: %v", err)
	}
	instance.scoreboardMu.Lock()
	instance.teams = nil
	instance.objectives = nil
	instance.scores = nil
	instance.scoreboardDisplay = nil
	instance.scoreboardMu.Unlock()
	instance.tagMu.Lock()
	instance.entityTags = nil
	instance.tagMu.Unlock()
	if err := instance.saveCommandState(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(instance.commandStatePath()); !os.IsNotExist(err) {
		t.Fatalf("command_state.json still exists: %v", err)
	}
	_ = instance.closeWorlds()
}

func TestCommandStatePersistsScheduledFunctions(t *testing.T) {
	worldDir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = worldDir
	s1, err := New(cfg)
	if err != nil {
		t.Fatalf("New s1: %v", err)
	}
	s1.scheduledMu.Lock()
	s1.scheduledFunctions = []scheduledFunction{
		{dueTick: 240, target: "demo:tick_job", executor: "Admin"},
		{dueTick: 120, target: "#demo:startup", executor: "Builder"},
	}
	s1.scheduledMu.Unlock()
	if err := s1.saveCommandState(); err != nil {
		t.Fatalf("saveCommandState: %v", err)
	}

	s2, err := New(cfg)
	if err != nil {
		t.Fatalf("New s2: %v", err)
	}
	if err := s2.loadCommandState(); err != nil {
		t.Fatalf("loadCommandState: %v", err)
	}
	s2.scheduledMu.Lock()
	got := append([]scheduledFunction(nil), s2.scheduledFunctions...)
	s2.scheduledMu.Unlock()
	if len(got) != 2 {
		t.Fatalf("restored scheduledFunctions len = %d, want 2", len(got))
	}
	if got[0].dueTick != 120 || got[0].target != "#demo:startup" || got[0].executor != "Builder" {
		t.Fatalf("scheduled[0] = %+v, want dueTick=120 #demo:startup Builder", got[0])
	}
	if got[1].dueTick != 240 || got[1].target != "demo:tick_job" || got[1].executor != "Admin" {
		t.Fatalf("scheduled[1] = %+v, want dueTick=240 demo:tick_job Admin", got[1])
	}
}
