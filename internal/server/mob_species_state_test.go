//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"unsafe"
)

func TestMobSpeciesSubStructsLazyAndCompact(t *testing.T) {
	cow := &mob{Kind: mobCow}
	if cow.phantom != nil || cow.illusioner != nil || cow.dolphin != nil ||
		cow.sniffer != nil || cow.bee != nil || cow.ravager != nil {
		t.Fatalf("ordinary mob should not allocate species-specific sub-structs")
	}

	// 按需初始化且幂等
	p := cow.phantomState()
	p.Flags = 3
	if cow.phantomState().Flags != 3 {
		t.Fatalf("phantomState not persisted")
	}
	b := cow.beeState()
	b.Nectar = true
	if !cow.beeState().Nectar {
		t.Fatalf("beeState not persisted")
	}
	d := cow.dolphinState()
	d.GraceCooldown = 10
	if cow.dolphinState().GraceCooldown != 10 {
		t.Fatalf("dolphinState not persisted")
	}
	s := cow.snifferState()
	s.Cooldown = 20
	if cow.snifferState().Cooldown != 20 {
		t.Fatalf("snifferState not persisted")
	}
	il := cow.illusionerState()
	il.MirrorCooldown = 30
	if cow.illusionerState().MirrorCooldown != 30 {
		t.Fatalf("illusionerState not persisted")
	}
	rv := cow.ravagerState()
	rv.RoarTick = 5
	if cow.ravagerState().RoarTick != 5 {
		t.Fatalf("ravagerState not persisted")
	}

	t.Logf("sizeof(mob) = %d bytes", unsafe.Sizeof(mob{}))
}
