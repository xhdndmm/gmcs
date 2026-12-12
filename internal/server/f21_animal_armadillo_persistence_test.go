//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestF21AnimalArmadilloStatePersistence 验证犰狳蜷缩/窥视状态随 entities.json
// 往返：scared（含 peek 倒计时）、rolling、unrolling、idle 都保持，且重载后
// 的生成/跟踪元数据携带正确的 DATA_STATE。
func TestF21AnimalArmadilloStatePersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	scared := first.addMob(world.DimensionOverworld, mobArmadillo, x+1, y, z+1)
	rolling := first.addMob(world.DimensionOverworld, mobArmadillo, x+2, y, z+1)
	unrolling := first.addMob(world.DimensionOverworld, mobArmadillo, x+3, y, z+1)
	idle := first.addMob(world.DimensionOverworld, mobArmadillo, x+4, y, z+1)
	if scared == nil || rolling == nil || unrolling == nil || idle == nil {
		t.Fatal("生成持久化测试犰狳失败")
	}
	first.entityMu.Lock()
	scared.Baby = false
	scared.PersistenceRequired = true
	scared.ArmadilloState = armadilloScared
	scared.ArmadilloPeekTicks = 123
	rolling.Baby = false
	rolling.PersistenceRequired = true
	rolling.ArmadilloState = armadilloRolling
	unrolling.Baby = false
	unrolling.PersistenceRequired = true
	unrolling.ArmadilloState = armadilloUnrolling
	idle.Baby = false
	idle.PersistenceRequired = true
	idle.ArmadilloState = armadilloIdle
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	type restoredArmadillo struct {
		id        int32
		state     armadilloState
		peekTicks int
		danger    int
		metadata  [][]byte
	}
	find := func(wantX float64) restoredArmadillo {
		second.entityMu.Lock()
		defer second.entityMu.Unlock()
		for _, m := range second.mobs {
			if m.Kind != mobArmadillo || !m.PersistenceRequired || math.Abs(m.X-wantX) > 0.01 {
				continue
			}
			return restoredArmadillo{
				id:        m.ID,
				state:     m.ArmadilloState,
				peekTicks: m.ArmadilloPeekTicks,
				danger:    m.ArmadilloDangerTicks,
				metadata:  mobMetadataPackets(m),
			}
		}
		return restoredArmadillo{state: armadilloState(0xFF)}
	}

	gotScared := find(x + 1)
	if gotScared.state != armadilloScared {
		t.Fatalf("scared 状态恢复 = %d, want %d", gotScared.state, armadilloScared)
	}
	if gotScared.peekTicks != 123 {
		t.Fatalf("scared peek 倒计时恢复 = %d, want 123", gotScared.peekTicks)
	}
	if gotScared.danger != armadilloDangerMemoryTicks {
		t.Fatalf("scared 危险记忆恢复 = %d, want %d", gotScared.danger, armadilloDangerMemoryTicks)
	}
	if !f21AnimalMetadataContains(gotScared.metadata,
		armadilloStateMetadata(gotScared.id, armadilloScared)) {
		t.Fatal("重载后元数据缺少 DATA_STATE=scared")
	}

	gotRolling := find(x + 2)
	if gotRolling.state != armadilloRolling {
		t.Fatalf("rolling 状态恢复 = %d, want %d", gotRolling.state, armadilloRolling)
	}
	if gotRolling.danger != armadilloDangerMemoryTicks {
		t.Fatalf("rolling 危险记忆恢复 = %d, want %d", gotRolling.danger, armadilloDangerMemoryTicks)
	}
	if !f21AnimalMetadataContains(gotRolling.metadata,
		armadilloStateMetadata(gotRolling.id, armadilloRolling)) {
		t.Fatal("重载后元数据缺少 DATA_STATE=rolling")
	}

	gotUnrolling := find(x + 3)
	if gotUnrolling.state != armadilloUnrolling {
		t.Fatalf("unrolling 状态恢复 = %d, want %d", gotUnrolling.state, armadilloUnrolling)
	}
	if gotUnrolling.danger != 0 {
		t.Fatalf("unrolling 危险记忆恢复 = %d, want 0", gotUnrolling.danger)
	}

	gotIdle := find(x + 4)
	if gotIdle.state != armadilloIdle {
		t.Fatalf("idle 状态恢复 = %d, want %d", gotIdle.state, armadilloIdle)
	}
}
