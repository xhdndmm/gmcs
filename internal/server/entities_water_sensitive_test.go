//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/world"
)

// 本文件验证水敏感生物（功能 S10.91）：
//   - 末影人/烈焰人/雪傀儡在水中受到 1 点溺水伤害，非水敏感生物（僵尸）不受影响；
//   - 末影人受到溺水伤害后传送到附近位置；
//   - 雪傀儡在无降水群系（沙漠）中受到 on_fire 融化伤害，在降雪/降雨群系中不融化。
//
// 测试直接调用 tickMobEnvironment（调用方持 entityMu），与 mob_fire_test.go 一致；
// 使用雪傀儡测试服务器（平坦测试世界、关闭天气），避免降雨与地形随机性干扰。

// waterSensitiveTestPool 铺一列石质地面并在脚部与头部放水，返回脚部 Y。
func waterSensitiveTestPool(t *testing.T, instance *Server, x, z int) int {
	t.Helper()
	groundY := snowPad(t, instance, x, z)
	w := instance.testWorld()
	if !w.SetBlock(x, groundY+1, z, world.WaterBlock) ||
		!w.SetBlock(x, groundY+2, z, world.WaterBlock) {
		t.Fatalf("(%d,%d) 放置水失败", x, z)
	}
	return groundY + 1
}

// TestWaterSensitiveMobsTakeDrownDamage 验证只有水敏感生物在水里受到溺水伤害。
func TestWaterSensitiveMobsTakeDrownDamage(t *testing.T) {
	instance := newSnowGolemTestServer(t)
	w := instance.testWorld()
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	tests := []struct {
		name      string
		kind      mobKind
		sensitive bool
	}{
		{"enderman", mobEnderman, true},
		{"blaze", mobBlaze, true},
		{"snow_golem", mobSnowGolem, true},
		{"zombie", mobZombie, false},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, z := baseX+i*3, baseZ
			feetY := waterSensitiveTestPool(t, instance, x, z)
			m := instance.addMob(world.DimensionOverworld, tt.kind,
				float64(x)+0.5, float64(feetY), float64(z)+0.5)
			if m == nil {
				t.Fatal("addMob 失败")
			}
			instance.entityMu.Lock()
			before := m.Health
			env, _ := instance.tickMobEnvironment(w, m)
			after := m.Health
			instance.entityMu.Unlock()
			if tt.sensitive {
				if after >= before {
					t.Fatalf("水中 %s 生命值未下降：%v -> %v", tt.name, before, after)
				}
				if len(env.packets) == 0 {
					t.Fatal("溺水伤害未产生广播包")
				}
				return
			}
			if after != before {
				t.Fatalf("非水敏感 %s 不应受到溺水伤害：%v -> %v", tt.name, before, after)
			}
		})
	}
}

// TestEndermanTeleportsAfterWaterDamage 验证末影人被水伤害后传送离开原位置，
// 并更新环境快照的 x/z（供移动广播/音效追踪使用）。
func TestEndermanTeleportsAfterWaterDamage(t *testing.T) {
	instance := newSnowGolemTestServer(t)
	w := instance.testWorld()
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, z := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	feetY := waterSensitiveTestPool(t, instance, x, z)
	m := instance.addMob(world.DimensionOverworld, mobEnderman,
		float64(x)+0.5, float64(feetY), float64(z)+0.5)
	if m == nil {
		t.Fatal("addMob 失败")
	}
	instance.entityMu.Lock()
	startX, startY, startZ := m.X, m.Y, m.Z
	before := m.Health
	env, _ := instance.tickMobEnvironment(w, m)
	after := m.Health
	endX, endY, endZ := m.X, m.Y, m.Z
	envX, envZ := env.x, env.z
	instance.entityMu.Unlock()
	if after >= before {
		t.Fatalf("末影人受到水伤害后生命值未下降：%v -> %v", before, after)
	}
	// 一帧环境结算不会移动生物，位置变化只能来自溺水后的传送。
	if moved := math.Hypot(math.Hypot(endX-startX, endZ-startZ), endY-startY); moved <= 0.5 {
		t.Fatalf("末影人未在溺水后传送（移动 %v 格）", moved)
	}
	if envX != endX || envZ != endZ {
		t.Fatalf("环境快照位置 = (%v, %v), want (%v, %v)", envX, envZ, endX, endZ)
	}
}

// TestSnowGolemMeltsInDryBiome 验证雪傀儡只在无降水群系（沙漠）中融化，
// 降雪（雪原）与降雨（平原）群系中不融化。
func TestSnowGolemMeltsInDryBiome(t *testing.T) {
	instance := newSnowGolemTestServer(t)
	w := instance.testWorld()
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	tests := []struct {
		name  string
		biome uint16
		melts bool
	}{
		{"desert", world.BiomeDesert, true},
		{"snowy_plains", world.BiomeSnowyPlains, false},
		{"plains", world.BiomePlains, false},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, z := baseX+i*3, baseZ
			feetY := snowPad(t, instance, x, z) + 1
			setColumnBiome(t, instance, x, z, tt.biome)
			m := instance.addMob(world.DimensionOverworld, mobSnowGolem,
				float64(x)+0.5, float64(feetY), float64(z)+0.5)
			if m == nil {
				t.Fatal("addMob 失败")
			}
			instance.entityMu.Lock()
			before := m.Health
			_, _ = instance.tickMobEnvironment(w, m)
			after := m.Health
			instance.entityMu.Unlock()
			if tt.melts {
				if after >= before {
					t.Fatalf("沙漠中的雪傀儡未融化：%v -> %v", before, after)
				}
				return
			}
			if after != before {
				t.Fatalf("%s 群系的雪傀儡不应融化：%v -> %v", tt.name, before, after)
			}
		})
	}
}
