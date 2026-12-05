//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// tripwireState 构造完整属性的绊线状态。
func tripwireState(t *testing.T, east, west, powered bool) uint16 {
	t.Helper()
	state, ok := registry.BlockStateWithProps(tripwireName, map[string]string{
		"attached": "false", "disarmed": "false",
		"east": boolString(east), "north": "false", "powered": boolString(powered),
		"south": "false", "west": boolString(west),
	})
	if !ok {
		t.Fatal("tripwire state missing")
	}
	return state
}

// TestTripwirePowersAndReleases 验证实体踩上绊线后线路与两端绊线钩通电，
// 离开 10 tick 后整条线路释放。
func TestTripwirePowersAndReleases(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TripwirePlayer")
	player := testPlayer(t, instance)
	w := instance.testWorld()

	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	for x := baseX - 2; x <= baseX+5; x++ {
		w.SetBlock(x, y, baseZ, world.AirBlock)
	}
	hookLeft, ok := registry.BlockStateWithProps(tripwireHookName, map[string]string{
		"attached": "true", "facing": "east", "powered": "false",
	})
	if !ok {
		t.Fatal("left hook state missing")
	}
	hookRight, ok := registry.BlockStateWithProps(tripwireHookName, map[string]string{
		"attached": "true", "facing": "west", "powered": "false",
	})
	if !ok {
		t.Fatal("right hook state missing")
	}
	w.SetBlock(baseX-1, y, baseZ, hookLeft)
	w.SetBlock(baseX+3, y, baseZ, hookRight)
	w.SetBlock(baseX, y, baseZ, tripwireState(t, true, true, false))
	w.SetBlock(baseX+1, y, baseZ, tripwireState(t, true, true, false))
	w.SetBlock(baseX+2, y, baseZ, tripwireState(t, true, true, false))

	player.setPlayerPosition(float64(baseX+1)+0.5, float64(y), float64(baseZ)+0.5, 0, 0)
	for x := baseX; x <= baseX+2; x++ {
		name, props := blockProps(t, instance, x, y, baseZ)
		if name != tripwireName || props["powered"] != "true" {
			t.Fatalf("wire %d after step = %s %v, want powered=true", x, name, props)
		}
	}
	for _, x := range []int{baseX - 1, baseX + 3} {
		name, props := blockProps(t, instance, x, y, baseZ)
		if name != tripwireHookName || props["powered"] != "true" {
			t.Fatalf("hook %d after step = %s %v, want powered=true", x, name, props)
		}
		if signal := instance.blockOwnSignal(w, [3]int{x, y, baseZ}, w.BlockAt(x, y, baseZ), "up"); signal != 15 {
			t.Fatalf("hook %d signal = %d, want 15", x, signal)
		}
	}

	player.setPlayerPosition(float64(baseX+12)+0.5, float64(y), float64(baseZ)+0.5, 0, 0)
	for i := 0; i < tripwireUpdateDelay+1; i++ {
		instance.tickRedstone()
	}
	for x := baseX; x <= baseX+2; x++ {
		name, props := blockProps(t, instance, x, y, baseZ)
		if name != tripwireName || props["powered"] != "false" {
			t.Fatalf("wire %d after release = %s %v, want powered=false", x, name, props)
		}
	}
	for _, x := range []int{baseX - 1, baseX + 3} {
		name, props := blockProps(t, instance, x, y, baseZ)
		if name != tripwireHookName || props["powered"] != "false" {
			t.Fatalf("hook %d after release = %s %v, want powered=false", x, name, props)
		}
	}
}
