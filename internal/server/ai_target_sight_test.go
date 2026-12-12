//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/world"
)

// 生物“最近玩家”索敌的视线判定回归测试。
//
// 覆盖 tickMobs 玩家扫描循环里的三种情形：
//   - 普通敌对生物（僵尸）被实心墙挡住时不获得玩家目标，移除墙后下一 tick
//     立即获得目标（近似原版 NearestAttackableTargetGoal 的 mustSee）；
//   - HurtByName（原版 HurtByTargetGoal 的简化）不受视线限制，仍能隔墙锁定
//     攻击者；
//   - 最近的玩家被挡住时继续检查更远但可见的玩家，且已有保留目标的优先级
//     高于“普通最近可见玩家”。

// aiTargetSightTestPlayer 构造一个位于 (x, y, z) 的已加入轻量会话；
// 与 trialChamberTestPlayer 相同，但允许指定名字，便于断言选中了哪名玩家。
func aiTargetSightTestPlayer(instance *Server, name string, x, y, z float64) *session {
	player := &session{writer: &bytes.Buffer{}}
	player.server = instance
	player.name = name
	player.joined.Store(true)
	player.setPlayerPosition(x, y, z, 0, 0)
	return player
}

// aiTargetSightClearPad 在测试世界里清出一块石台平地（上方全为空气），返回可
// 站立的脚部 Y。测试世界由 testGenerator 生成（y=64 草地 + 空气），清场后
// 视线只受本文件显式放置的方块影响。
func aiTargetSightClearPad(t *testing.T, instance *Server, centerX, centerZ, halfX, halfZ int) float64 {
	t.Helper()
	gameWorld := instance.testWorld()
	topY, ok := gameWorld.GroundY(centerX, centerZ)
	if !ok {
		t.Fatalf("测试世界在 (%d,%d) 没有地面", centerX, centerZ)
	}
	floorY := int(topY)
	for dx := -halfX; dx <= halfX; dx++ {
		for dz := -halfZ; dz <= halfZ; dz++ {
			gameWorld.SetBlock(centerX+dx, floorY, centerZ+dz, world.StoneBlock)
			for dy := 1; dy <= 4; dy++ {
				gameWorld.SetBlock(centerX+dx, floorY+dy, centerZ+dz, world.AirBlock)
			}
		}
	}
	return float64(floorY + 1)
}

// aiTargetSightWall 在眼睛层放置/移除一堵 5 格宽、2 格高的墙。spanX 为 true 时
// 墙沿 x 展开（占据 z = centerZ 一列），否则沿 z 展开（占据 x = centerX 一列）；
// 两种朝向都覆盖两个眼睛之间的整段水平视线。
func aiTargetSightWall(t *testing.T, instance *Server, centerX, centerZ, eyeY int, spanX, present bool) {
	t.Helper()
	state := world.AirBlock
	if present {
		state = world.StoneBlock
	}
	for offset := -2; offset <= 2; offset++ {
		x, z := centerX, centerZ
		if spanX {
			x += offset
		} else {
			z += offset
		}
		for dy := 0; dy < 2; dy++ {
			if !instance.testWorld().SetBlock(x, eyeY+dy, z, state) {
				t.Fatalf("无法在 (%d,%d,%d) 设置遮挡方块", x, eyeY+dy, z)
			}
		}
	}
}

// aiTargetSightTarget 返回生物当前的玩家目标名（空字符串表示没有目标）。
func aiTargetSightTarget(instance *Server, m *mob) string {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.TargetName
}

// TestAiTargetSightBlocksZombieThroughWall 验证普通僵尸不能隔墙锁定玩家：
// 眼睛高度有实心方块时不获得目标，移除遮挡后的下一 tick 立即获得目标。
func TestAiTargetSightBlocksZombieThroughWall(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.worldAge.Store(worldNightStart) // 避免白天亡灵燃烧干扰断言
	const baseX, baseZ = 8, 8
	feetY := aiTargetSightClearPad(t, instance, baseX, baseZ, 8, 4)
	player := aiTargetSightTestPlayer(instance, "Walled", float64(baseX)+0.5, feetY, float64(baseZ)+0.5)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, float64(baseX)+4.5, feetY, float64(baseZ)+0.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	eyeY := int(math.Floor(feetY + mobEyeHeight))
	aiTargetSightWall(t, instance, baseX+2, baseZ, eyeY, false, true)

	instance.tickMobs([]*session{player})
	if target := aiTargetSightTarget(instance, zombie); target != "" {
		t.Fatalf("僵尸隔墙锁定了玩家：target = %q, want 空", target)
	}

	// 同一 tick 之后移除遮挡：下一 tick 视线通畅，立即索敌。
	aiTargetSightWall(t, instance, baseX+2, baseZ, eyeY, false, false)
	instance.tickMobs([]*session{player})
	if target := aiTargetSightTarget(instance, zombie); target != player.name {
		t.Fatalf("移除遮挡后的目标 = %q, want %q", target, player.name)
	}
}

// TestAiTargetSightHurtByNameKeepsThroughWall 验证 HurtByName（原版
// HurtByTargetGoal 的近似）不受视线限制：被玩家近战攻击后即使隔着墙也保持
// 对该玩家的目标。
func TestAiTargetSightHurtByNameKeepsThroughWall(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.worldAge.Store(worldNightStart)
	const baseX, baseZ = 8, 8
	feetY := aiTargetSightClearPad(t, instance, baseX, baseZ, 8, 4)
	player := aiTargetSightTestPlayer(instance, "Bruiser", float64(baseX)+0.5, feetY, float64(baseZ)+0.5)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, float64(baseX)+4.5, feetY, float64(baseZ)+0.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	eyeY := int(math.Floor(feetY + mobEyeHeight))
	aiTargetSightWall(t, instance, baseX+2, baseZ, eyeY, false, true)
	// 与原版 getLastHurtByMob 对应的字段；伤害路径统一写入 200 tick 的仇恨窗口。
	instance.entityMu.Lock()
	zombie.HurtByName = player.name
	zombie.HurtByTicks = 200
	instance.entityMu.Unlock()

	instance.tickMobs([]*session{player})
	if target := aiTargetSightTarget(instance, zombie); target != player.name {
		t.Fatalf("受击后隔墙丢失攻击者目标：target = %q, want %q", target, player.name)
	}
}

// TestAiTargetSightSkipsWalledNearestPlayer 验证目标选择仍取“最近的可见玩家”：
// 最近的玩家被墙挡住时改用更远但可见的玩家；同时已有保留目标（TargetName）
// 的优先级高于普通最近可见玩家。
func TestAiTargetSightSkipsWalledNearestPlayer(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.worldAge.Store(worldNightStart)
	const baseX, baseZ = 8, 8
	feetY := aiTargetSightClearPad(t, instance, baseX, baseZ+5, 8, 8)
	// near 在僵尸南侧 3 格（最近但被墙挡住），far 在北侧 6 格（可见）。
	near := aiTargetSightTestPlayer(instance, "Walled", float64(baseX)+0.5, feetY, float64(baseZ)+0.5)
	far := aiTargetSightTestPlayer(instance, "Visible", float64(baseX)+0.5, feetY, float64(baseZ)+9.5)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, float64(baseX)+0.5, feetY, float64(baseZ)+3.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	eyeY := int(math.Floor(feetY + mobEyeHeight))
	aiTargetSightWall(t, instance, baseX, baseZ+2, eyeY, true, true)

	instance.tickMobs([]*session{near, far})
	if target := aiTargetSightTarget(instance, zombie); target != far.name {
		t.Fatalf("目标 = %q, want 更远但可见的 %q", target, far.name)
	}

	// 移除墙：far 仍是“保留目标”，不会被更近的 near 抢走（原版 TargetGoal
	// 在同一目标仍有效时保持）。
	aiTargetSightWall(t, instance, baseX, baseZ+2, eyeY, true, false)
	instance.tickMobs([]*session{near, far})
	if target := aiTargetSightTarget(instance, zombie); target != far.name {
		t.Fatalf("保留目标被抢走：target = %q, want %q", target, far.name)
	}
}
