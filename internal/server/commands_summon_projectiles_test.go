//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
)

// TestSummonProjectileEntities 验证 /summon 支持常见投射物类型、Motion NBT
// 以及类型对应标记（雪球/末影珍珠/龙火球/风弹）。
func TestSummonProjectileEntities(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, "/summon minecraft:arrow 4 70 4 {Motion:[0.5,0.1,-0.2]}")
	instance.entityMu.Lock()
	var arrow *arrowEntity
	for _, a := range instance.arrows {
		arrow = a
	}
	instance.entityMu.Unlock()
	if arrow == nil {
		t.Fatal("未生成 arrow")
	}
	wantArrowType, _ := registry.StaticEntryID("minecraft:entity_type", "minecraft:arrow")
	if arrow.TypeID != wantArrowType || arrow.VelX != 0.5 || arrow.VelY != 0.1 || arrow.VelZ != -0.2 {
		t.Fatalf("arrow 属性 = type:%d vel:(%v,%v,%v)", arrow.TypeID, arrow.VelX, arrow.VelY, arrow.VelZ)
	}

	cases := []struct {
		cmd   string
		check func(*arrowEntity) bool
		desc  string
	}{
		{"/summon minecraft:snowball 5 70 5", func(a *arrowEntity) bool { return a.Snowball }, "snowball 标记"},
		{"/summon minecraft:ender_pearl 6 70 6", func(a *arrowEntity) bool { return a.EnderPearl }, "ender_pearl 标记"},
		{"/summon minecraft:dragon_fireball 7 70 7", func(a *arrowEntity) bool { return a.DragonFireball && a.Flame }, "dragon_fireball 标记"},
		{"/summon minecraft:wind_charge 8 70 8", func(a *arrowEntity) bool { return a.WindCharge }, "wind_charge 标记"},
		{"/summon minecraft:wither_skull 9 70 9", func(a *arrowEntity) bool { return a.WitherSkull }, "wither_skull 标记"},
	}
	for _, tc := range cases {
		buffer.Reset()
		instance.handleCommand(player, tc.cmd)
		instance.entityMu.Lock()
		var found *arrowEntity
		for _, a := range instance.arrows {
			if tc.check(a) {
				found = a
				break
			}
		}
		instance.entityMu.Unlock()
		if found == nil {
			t.Fatalf("%s 未找到（输出 %q）", tc.desc, sessionOutputText(t, buffer.Bytes()))
		}
	}
}
