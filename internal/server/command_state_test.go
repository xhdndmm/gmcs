//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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
	second.scoreboardMu.Unlock()
	tags := second.entityTagsOf(uuid)
	if len(tags) != 2 || tags[0] != "alpha" || tags[1] != "beta" {
		t.Fatalf("tags = %v", tags)
	}
}
