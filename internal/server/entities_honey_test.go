//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// resetHoneyTestHealth 把玩家生命恢复到满值并清除受伤无敌帧，避免连续落地
// 断言互相抑制。
func resetHoneyTestHealth(player *session) {
	player.stateMu.Lock()
	player.health = maxPlayerHealth
	player.dead.Store(false)
	player.lastHurt = time.Time{}
	player.stateMu.Unlock()
}

// honeyLandingDamage 让玩家从落点上方 drop 格落到 (x, landY, z)，落点方块为
// state，返回本次落地实际扣除的生命值。landY 取方块形状顶面：蜂蜜块的碰撞
// 形状顶面比整方块低 1/16（y=15/16），与客户端落地高度一致。
func honeyLandingDamage(t *testing.T, instance *Server, player *session, x, z float64, surfaceY int, drop float64, state uint16) float32 {
	t.Helper()
	w := instance.testWorld()
	if !w.SetBlock(int(math.Floor(x)), surfaceY, int(math.Floor(z)), state) {
		t.Fatal("无法设置落点方块")
	}
	landY, _, ok := w.SurfaceBelow(playerBox(x, float64(surfaceY+1), z), 1.0)
	if !ok {
		t.Fatal("落点没有支撑面")
	}
	resetHoneyTestHealth(player)
	player.resetFallState()
	player.setPlayerPosition(x, landY+drop, z, 0, 0)
	player.updateFallState(w, x, landY+drop, z)
	player.updateFallState(w, x, landY, z)
	health, _, _ := player.healthStatus()
	return maxPlayerHealth - health
}

// TestHoneyBlockFallDamageReduction 验证落到蜂蜜块上按原版减免 80% 摔落伤害：
// 1.21.11 jar 的 HoneyBlock.fallOn 把 fallDistance 与 0.2F 一起传给
// causeFallDamage（与干草堆同级，不是粘液块式的完全免疫）。普通方块（石头）
// 用同样的下落高度做对照，仍按每格 1 点结算，短距离下落则完全无伤害。
func TestHoneyBlockFallDamageReduction(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "HoneyFall")
	defer conn.Close()
	player := findSession(t, instance, "HoneyFall")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	processBarrier(t, conn)

	surfaceY := int(math.Floor(y)) - 1
	honey := registry.BlockStateIDs["minecraft:honey_block"]

	// 用同一落点的石头对照计算基础摔落伤害，避免把蜂蜜块 15/16 顶面
	// 引入的落点取整误差写死成具体数字；蜂蜜块应恰好是石头的 0.2 倍。
	stoneHigh := honeyLandingDamage(t, instance, player, x, z, surfaceY, 20, world.StoneBlock)
	honeyHigh := honeyLandingDamage(t, instance, player, x, z, surfaceY, 20, honey)
	if stoneHigh <= 0 {
		t.Fatalf("石头高落下基础伤害 = %v, want > 0", stoneHigh)
	}
	if math.Abs(float64(honeyHigh-stoneHigh*0.2)) > 1e-3 {
		t.Fatalf("蜂蜜块高落下伤害 = %v, want %v（石头 %v 的 0.2 倍）",
			honeyHigh, stoneHigh*0.2, stoneHigh)
	}
	stoneLow := honeyLandingDamage(t, instance, player, x, z, surfaceY, 5, world.StoneBlock)
	honeyLow := honeyLandingDamage(t, instance, player, x, z, surfaceY, 5, honey)
	if math.Abs(float64(honeyLow-stoneLow*0.2)) > 1e-3 {
		t.Fatalf("蜂蜜块低落下伤害 = %v, want %v（石头 %v 的 0.2 倍）",
			honeyLow, stoneLow*0.2, stoneLow)
	}

}

// TestHoneyBlockSlideResetsFallDistance 验证贴着蜂蜜块侧面下滑时下落距离被
// 重置（原版 HoneyBlock.doSlideMovement 会 resetFallDistance）：
//   - 沿蜂蜜块墙从 12.5 格高处一路下滑到地面不掉血；
//   - 同样高度的自由落体（普通方块对照）按原版结算；
//   - 滑到一半离开蜂蜜块后继续下落，摔落伤害恢复正常。
func TestHoneyBlockSlideResetsFallDistance(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "HoneySlide")
	defer conn.Close()
	player := findSession(t, instance, "HoneySlide")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	processBarrier(t, conn)

	w := instance.testWorld()
	surfaceX, surfaceZ := int(math.Floor(x)), int(math.Floor(z))
	surfaceY := int(math.Floor(y)) - 1
	ground := float64(surfaceY + 1)
	if !w.SetBlock(surfaceX, surfaceY, surfaceZ, world.StoneBlock) {
		t.Fatal("无法设置地面方块")
	}
	// 蜂蜜块墙：与玩家脚底所在列相邻的东侧一格，从地面向上 13 格。
	honey := registry.BlockStateIDs["minecraft:honey_block"]
	wallX := surfaceX + 1
	if !w.SetBlock(wallX, surfaceY, surfaceZ, world.StoneBlock) {
		t.Fatal("无法设置墙底方块")
	}
	const wallHeight = 13
	for by := surfaceY + 1; by <= surfaceY+wallHeight; by++ {
		if !w.SetBlock(wallX, by, surfaceZ, honey) {
			t.Fatalf("无法在 y=%d 放置蜂蜜块", by)
		}
	}
	// 贴墙位置：玩家碰撞盒东侧正好贴住蜂蜜块墙（宽度 0.6）。
	slideX := float64(wallX) - 0.3
	// 离开蜂蜜块的位置：碰撞盒与墙之间留出 0.4 格。
	awayX := float64(wallX - 1)

	// fallStep 推进一次下落跟踪：垂直速度为 -0.5 格/tick，满足蜂蜜块下滑的
	// 速度门槛（原版要求下一 tick 下落快于 0.08 格）。
	fallStep := func(atX, atY float64) {
		player.setPlayerPosition(atX, atY, z, 0, 0)
		player.physicsMu.Lock()
		player.verticalVelocity = -0.5
		player.physicsMu.Unlock()
		player.updateFallState(w, atX, atY, z)
	}
	land := func(atX float64) float32 {
		player.setPlayerPosition(atX, ground, z, 0, 0)
		player.updateFallState(w, atX, ground, z)
		health, _, _ := player.healthStatus()
		return maxPlayerHealth - health
	}

	t.Run("沿蜂蜜块下滑不掉血", func(t *testing.T) {
		resetHoneyTestHealth(player)
		player.resetFallState()
		for _, atY := range []float64{ground + 12.5, ground + 8.5, ground + 4.5, ground + 0.5} {
			fallStep(slideX, atY)
			// 下滑期间下落起点始终贴住当前高度（原版 resetFallDistance）。
			if math.Abs(player.fallStartY-atY) > 1e-9 {
				t.Fatalf("y=%v 下滑后下落起点 = %v, want %v", atY, player.fallStartY, atY)
			}
		}
		if damage := land(slideX); damage != 0 {
			t.Fatalf("下滑到地面伤害 = %v, want 0", damage)
		}
	})

	t.Run("同样高度自由落体照常受伤", func(t *testing.T) {
		resetHoneyTestHealth(player)
		player.resetFallState()
		fallStep(awayX, ground+12.5)
		// 离开蜂蜜块：下落起点保持 12.5 格不变。
		if math.Abs(player.fallStartY-(ground+12.5)) > 1e-9 {
			t.Fatalf("自由落体下落起点 = %v, want %v", player.fallStartY, ground+12.5)
		}
		if damage, want := land(awayX), float32(math.Ceil(12.5-fallDamageThreshold)); math.Abs(float64(damage-want)) > 1e-3 {
			t.Fatalf("自由落体伤害 = %v, want %v", damage, want)
		}
	})

	t.Run("离开蜂蜜块后恢复正常摔落伤害", func(t *testing.T) {
		resetHoneyTestHealth(player)
		player.resetFallState()
		fallStep(slideX, ground+12.5)
		fallStep(slideX, ground+8.5)
		if math.Abs(player.fallStartY-(ground+8.5)) > 1e-9 {
			t.Fatalf("下滑后下落起点 = %v, want %v", player.fallStartY, ground+8.5)
		}
		// 离开蜂蜜块再落 8.5 格：从下滑结束的位置重新累计。
		fallStep(awayX, ground+8.5)
		if math.Abs(player.fallStartY-(ground+8.5)) > 1e-9 {
			t.Fatalf("离开蜂蜜块后下落起点 = %v, want %v", player.fallStartY, ground+8.5)
		}
		if damage, want := land(awayX), float32(math.Ceil(8.5-fallDamageThreshold)); math.Abs(float64(damage-want)) > 1e-3 {
			t.Fatalf("离开蜂蜜块后伤害 = %v, want %v", damage, want)
		}
	})
}
