//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// frozenMobState 是一次保存/重载前后需要逐字段核对的生物状态。
type frozenMobState struct {
	ticksFrozen int
	health      float32
	fireTicks   int
	glowing     bool
	customName  string
}

// TestMobFreezeTicksPersistence 验证 TicksFrozen 随 entities.json 保存并在
// 重启后恢复，且恢复时既有实体字段（生命/着火/发光/自定义名）不丢。
func TestMobFreezeTicksPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	spawnX, spawnY, spawnZ := first.spawnPositionFor(world.DimensionOverworld)
	// 140 是完全冻结（mobFreezeTicksRequired），37 是冻结中，0 是未冻结。
	saved := make(map[string]frozenMobState, 3)
	for i, ticksFrozen := range []int{mobFreezeTicksRequired, 37, 0} {
		m := first.addMob(world.DimensionOverworld, mobZombie, spawnX+float64(i+1), spawnY, spawnZ+1)
		if m == nil {
			t.Fatal("addMob 返回 nil")
		}
		m.TicksFrozen = ticksFrozen
		m.Health = 20 - float32(i)
		m.FireTicks = i * 20
		m.Glowing = i%2 == 0
		m.CustomName = fmt.Sprintf("FrozenMob%d", ticksFrozen)
		saved[hex.EncodeToString(m.UUID[:])] = frozenMobState{
			ticksFrozen: ticksFrozen,
			health:      m.Health,
			fireTicks:   m.FireTicks,
			glowing:     m.Glowing,
			customName:  m.CustomName,
		}
	}
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	// 模拟重启：用同一世界目录新建服务器。
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	second.entityMu.Lock()
	restored := make(map[string]*mob, len(second.mobs))
	for _, m := range second.mobs {
		restored[hex.EncodeToString(m.UUID[:])] = m
	}
	second.entityMu.Unlock()
	if len(restored) != len(saved) {
		t.Fatalf("恢复的生物数 = %d，期望 %d", len(restored), len(saved))
	}
	for uuid, want := range saved {
		got := restored[uuid]
		if got == nil {
			t.Fatalf("UUID %s 的生物未被恢复", uuid)
		}
		if got.TicksFrozen != want.ticksFrozen {
			t.Fatalf("TicksFrozen = %d，期望 %d", got.TicksFrozen, want.ticksFrozen)
		}
		if got.Health != want.health {
			t.Fatalf("Health = %v，期望 %v", got.Health, want.health)
		}
		if got.FireTicks != want.fireTicks {
			t.Fatalf("FireTicks = %d，期望 %d", got.FireTicks, want.fireTicks)
		}
		if got.Glowing != want.glowing {
			t.Fatalf("Glowing = %v，期望 %v", got.Glowing, want.glowing)
		}
		if got.CustomName != want.customName {
			t.Fatalf("CustomName = %q，期望 %q", got.CustomName, want.customName)
		}
	}
}

// TestMobFreezeTicksPersistenceClampsOutOfRange 验证越界的 ticks_frozen 在载入时
// 被限幅到 0–mobFreezeTicksRequired，缺少该字段的旧记录按 0 恢复。
func TestMobFreezeTicksPersistenceClampsOutOfRange(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	content := []byte(`{
		"mobs":[
			{"type":"minecraft:zombie","uuid":"00000000000000000000000000000001","x":100,"y":64,"z":0,"health":20,"ticks_frozen":1000},
			{"type":"minecraft:zombie","uuid":"00000000000000000000000000000002","x":101,"y":64,"z":0,"health":20,"ticks_frozen":-50},
			{"type":"minecraft:zombie","uuid":"00000000000000000000000000000003","x":102,"y":64,"z":0,"health":20,"ticks_frozen":140},
			{"type":"minecraft:zombie","uuid":"00000000000000000000000000000004","x":103,"y":64,"z":0,"health":20}
		]
	}`)
	if err := os.WriteFile(filepath.Join(cfg.WorldDir, entityFileName), content, 0o644); err != nil {
		t.Fatal(err)
	}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	want := map[string]int{
		"00000000000000000000000000000001": mobFreezeTicksRequired,
		"00000000000000000000000000000002": 0,
		"00000000000000000000000000000003": mobFreezeTicksRequired,
		"00000000000000000000000000000004": 0,
	}
	instance.entityMu.Lock()
	restored := make(map[string]*mob, len(instance.mobs))
	for _, m := range instance.mobs {
		restored[hex.EncodeToString(m.UUID[:])] = m
	}
	instance.entityMu.Unlock()
	if len(restored) != len(want) {
		t.Fatalf("恢复的生物数 = %d，期望 %d", len(restored), len(want))
	}
	for uuid, wantTicks := range want {
		got := restored[uuid]
		if got == nil {
			t.Fatalf("UUID %s 的生物未被恢复", uuid)
		}
		if got.TicksFrozen != wantTicks {
			t.Fatalf("UUID %s 的 TicksFrozen = %d，期望 %d", uuid, got.TicksFrozen, wantTicks)
		}
	}
}
