//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestWorldSeedChangePoliciesRejectRebuildBlend(t *testing.T) {
	// 1. reject（默认）：种子不同时拒绝启动
	dirReject := t.TempDir()
	if err := writeLevelStateSeed(filepath.Join(dirReject, levelFileName), levelState{WorldSeed: 111}); err != nil {
		t.Fatalf("write level.json: %v", err)
	}
	if _, err := handleWorldSeedChange(dirReject, 222, config.WorldSeedPolicyReject); err == nil {
		t.Fatal("expected reject policy to return error on seed mismatch")
	}

	// 2. rebuild：清理各维度 region 文件、更新 level.json 种子并允许重建
	dirRebuild := t.TempDir()
	if err := writeLevelStateSeed(filepath.Join(dirRebuild, levelFileName), levelState{WorldSeed: 111, WorldAge: 500}); err != nil {
		t.Fatalf("write level.json: %v", err)
	}
	dummyRegion := filepath.Join(dirRebuild, "region", "r.0.0.mca")
	if err := os.MkdirAll(filepath.Dir(dummyRegion), 0o755); err != nil {
		t.Fatalf("mkdir region: %v", err)
	}
	if err := os.WriteFile(dummyRegion, []byte("old-chunk-data"), 0o644); err != nil {
		t.Fatalf("write dummy region: %v", err)
	}
	changed, err := handleWorldSeedChange(dirRebuild, 222, config.WorldSeedPolicyRebuild)
	if err != nil || !changed {
		t.Fatalf("rebuild policy = (%v, %v), want (true, nil)", changed, err)
	}
	if _, statErr := os.Stat(dummyRegion); !os.IsNotExist(statErr) {
		t.Fatalf("rebuild policy should remove old region file, statErr=%v", statErr)
	}
	// 新种子已写回 level.json，再次校验应直接通过
	if err := checkWorldSeed(dirRebuild, 222); err != nil {
		t.Fatalf("checkWorldSeed after rebuild: %v", err)
	}

	// 3. blend：保留旧区块文件、更新种子并在 newServer 启动时开启 SeamBlending
	dirBlend := t.TempDir()
	if err := writeLevelStateSeed(filepath.Join(dirBlend, levelFileName), levelState{WorldSeed: 111}); err != nil {
		t.Fatalf("write level.json: %v", err)
	}
	keepRegion := filepath.Join(dirBlend, "region", "r.0.0.mca")
	if err := os.MkdirAll(filepath.Dir(keepRegion), 0o755); err != nil {
		t.Fatalf("mkdir region: %v", err)
	}
	if err := os.WriteFile(keepRegion, []byte("keep-old"), 0o644); err != nil {
		t.Fatalf("write keep region: %v", err)
	}

	cfg := config.Default()
	cfg.WorldDir = dirBlend
	cfg.WorldSeed = 333
	cfg.WorldSeedChangePolicy = config.WorldSeedPolicyBlend
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer with blend policy failed: %v", err)
	}
	w := s.worldFor(world.DimensionOverworld)
	defer w.Close()

	if !w.SeamBlending() {
		t.Fatal("expected Overworld SeamBlending() == true after blend seed change")
	}
	if _, statErr := os.Stat(keepRegion); statErr != nil {
		t.Fatalf("blend policy should preserve existing region file: %v", statErr)
	}
}
