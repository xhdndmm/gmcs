//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "testing"

// TestPotionColor 按 1.21.11 PotionContents.getColor() 的语义核对混色：
// 单效果药水 = 0xFF alpha + 效果的 24 位 RGB（官方 ARGB.assemble 约定，
// 字节码核对过 b(255, r, g, b)）；等级提升不改变单效果平均；无效果药水
// 回退水色（客户端 jar 常量 -13083194 = 0xFF385DC6）。
func TestPotionColor(t *testing.T) {
	slownessRaw, ok := MobEffectColors[MobEffectSlowness]
	if !ok {
		t.Fatal("MobEffectColors 缺少 slowness 颜色")
	}
	// minecraft:slowness 原始色 0x8BAFE0，组装后 0xFF8BAFE0。
	slownessAssembled := int32(uint32(0xFF)<<24 | uint32(slownessRaw))
	if slownessRaw != 9154528 {
		t.Fatalf("slowness 原始色 = %d，want 9154528（客户端 jar 反射值）", slownessRaw)
	}
	cases := []struct {
		name     string
		potionID int32
		want     int32
	}{
		{"slowness", PotionSlowness, slownessAssembled},
		{"long_slowness", PotionLongSlowness, slownessAssembled},
		// strong 版本是 amplifier=1 的同一效果，加权平均后颜色不变。
		{"strong_slowness", PotionStrongSlowness, slownessAssembled},
	}
	for _, c := range cases {
		if got := PotionColor(c.potionID); got != c.want {
			t.Errorf("%s：PotionColor = %d，want %d", c.name, got, c.want)
		}
	}
	// 无效果药水与水回退水色（原版 PotionContents.getColor() 的空效果分支）。
	for _, id := range []int32{PotionWater, PotionMundane, PotionThick, PotionAwkward} {
		if got := PotionColor(id); got != potionWaterColor {
			t.Errorf("potion %d：PotionColor = %d，want 水色 %d", id, got, potionWaterColor)
		}
	}
}
