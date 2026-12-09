//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// slimeBlockState 返回黏液块默认状态 ID。
func slimeBlockState(t *testing.T) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs["minecraft:slime_block"]
	if !ok {
		t.Fatal("缺少 minecraft:slime_block 状态 ID")
	}
	return state
}

// setupLandingArena 在出生点铺一块 3×3 的 platform 方块（上方清空 12 格），
// 返回平台中心的 x/z 与平台顶面高度（即玩家站立时的脚底 y）。
func setupLandingArena(t *testing.T, instance *Server, platform uint16) (x, z, topY float64) {
	t.Helper()
	w := instance.testWorld()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	bx, by, bz := int(math.Floor(spawnX)), int(math.Floor(spawnY))-1, int(math.Floor(spawnZ))
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if !w.SetBlock(bx+dx, by, bz+dz, platform) {
				t.Fatalf("设置平台方块失败 (%d,%d,%d)", bx+dx, by, bz+dz)
			}
			for dy := 1; dy <= 12; dy++ {
				w.SetBlock(bx+dx, by+dy, bz+dz, world.AirBlock)
			}
		}
	}
	return spawnX, spawnZ, float64(by + 1)
}

// startServerPhysicsFall 把玩家放到 startY 并切换到“无位置包”的服务端重力
// 补算状态（与服务端在客户端静默时的推进条件一致）。
func startServerPhysicsFall(t *testing.T, player *session, x, startY, z float64) {
	t.Helper()
	player.setPlayerPosition(x, startY, z, 0, 0)
	player.fallStartY = startY
	player.airborne.Store(true)
	player.physicsMu.Lock()
	player.verticalVelocity = 0
	player.lastPhysicsMove = time.Time{}
	player.physicsMu.Unlock()
}

// serverPhysicsVelocity 返回服务端记录的垂直速度。
func serverPhysicsVelocity(player *session) float64 {
	player.physicsMu.Lock()
	defer player.physicsMu.Unlock()
	return player.verticalVelocity
}

// TestSlimeBlockBounceVelocity 验证原版 SlimeBlock.bounceUp 的速度规则：
// 生物反弹系数 1.0（向下速度取反），向上运动不变，潜行抑制反弹。
func TestSlimeBlockBounceVelocity(t *testing.T) {
	if got := slimeBlockBounceVelocity(-0.42, false); math.Abs(got-0.42) > 1e-9 {
		t.Fatalf("向下速度 -0.42 反射 = %v, want 0.42", got)
	}
	if got := slimeBlockBounceVelocity(-1.96, false); math.Abs(got-1.96) > 1e-9 {
		t.Fatalf("终端速度 -1.96 反射 = %v, want 1.96", got)
	}
	// 潜行中的生物被 LivingEntity.isSuppressingBounce 抑制，不反弹。
	if got := slimeBlockBounceVelocity(-0.42, true); got != -0.42 {
		t.Fatalf("潜行反射 = %v, want -0.42（原速度）", got)
	}
	// 已向上运动时不受影响。
	if got := slimeBlockBounceVelocity(0.3, false); got != 0.3 {
		t.Fatalf("向上运动反射 = %v, want 0.3", got)
	}
}

// TestServerPhysicsBouncesOnSlimeBlock 验证服务端重力补算路径：玩家从 6 格
// 高处落到黏液块上时按原版系数反弹（垂直速度取反），落地不造成摔落伤害，
// 反弹后继续上升。
func TestServerPhysicsBouncesOnSlimeBlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "survival"
	instance, conn := joinServer(t, cfg, "SlimeBounce")
	defer conn.Close()
	player := findSession(t, instance, "SlimeBounce")
	x, z, topY := setupLandingArena(t, instance, slimeBlockState(t))

	startServerPhysicsFall(t, player, x, topY+6, z)
	healthBefore, _, _ := player.healthStatus()

	lastVy := 0.0
	bounced := false
	for i := 0; i < 40 && !bounced; i++ {
		instance.tickPlayerGravity([]*session{player})
		vy := serverPhysicsVelocity(player)
		if vy > 0 {
			// 反弹速度 = -(落地前垂直速度)：原版反弹取碰撞前的
			// deltaMovement，本服务的碰撞前速度是 (上一 tick 速度 - 重力) × 0.98。
			want := -((lastVy - player.playerGravity()) * playerVerticalDrag)
			if math.Abs(vy-want) > 1e-9 {
				t.Fatalf("反弹速度 = %v, want %v", vy, want)
			}
			if vy < 0.5 {
				t.Fatalf("6 格落差的反弹速度 = %v, want > 0.5", vy)
			}
			bounced = true
			break
		}
		lastVy = vy
	}
	if !bounced {
		t.Fatal("服务端重力补算在黏液块上没有反弹")
	}
	_, landY, _, _, _ := player.playerPosition()
	if math.Abs(landY-topY) > 1e-6 {
		t.Fatalf("落点 y = %v, want %v", landY, topY)
	}
	if health, _, _ := player.healthStatus(); health != healthBefore {
		t.Fatalf("黏液块落地后生命 = %v, want %v（不应受到摔落伤害）", health, healthBefore)
	}
	// 反弹后应继续上升（服务端补算向上推进）。
	for i := 0; i < 3; i++ {
		instance.tickPlayerGravity([]*session{player})
	}
	if _, risenY, _, _, _ := player.playerPosition(); risenY <= landY+0.5 {
		t.Fatalf("反弹后 y = %v, want > %v", risenY, landY+0.5)
	}
}

// TestServerPhysicsStoneLandingNoBounce 是普通方块对照：同样从 6 格高处
// 落到石头平台时不反弹、不上升。摔落伤害的落点对照见
// TestSlimeBlockLandingFallDamage（服务端补算路径每次回拉会重新开始下落
// 统计，该路径的伤害数值不作为对照依据）。
func TestServerPhysicsStoneLandingNoBounce(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "survival"
	instance, conn := joinServer(t, cfg, "StoneLanding")
	defer conn.Close()
	player := findSession(t, instance, "StoneLanding")
	x, z, topY := setupLandingArena(t, instance, world.StoneBlock)

	startServerPhysicsFall(t, player, x, topY+6, z)
	landed := false
	for i := 0; i < 40; i++ {
		instance.tickPlayerGravity([]*session{player})
		if vy := serverPhysicsVelocity(player); vy > 0 {
			t.Fatalf("普通方块上不应反弹：垂直速度 = %v", vy)
		}
		if _, y, _, _, _ := player.playerPosition(); math.Abs(y-topY) < 1e-6 {
			landed = true
			break
		}
	}
	if !landed {
		t.Fatal("玩家没有落到石头平台上")
	}
	// 落地后继续推进：位置不再上升（黏液块上则会反弹上升）。
	for i := 0; i < 3; i++ {
		instance.tickPlayerGravity([]*session{player})
	}
	if _, y, _, _, _ := player.playerPosition(); y > topY+1e-6 {
		t.Fatalf("石头平台落地后 y = %v, want %v", y, topY)
	}
}

// TestSlimeBlockLandingFallDamage 对比同一落差落在黏液块与石头上的摔落
// 伤害：原版 SlimeBlock 不造成摔落伤害（0），石头按 ceil(6-3)=3 点结算。
func TestSlimeBlockLandingFallDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "SlimeDamage")
	defer conn.Close()
	player := findSession(t, instance, "SlimeDamage")
	w := instance.testWorld()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	blockX, blockY, blockZ := int(math.Floor(spawnX)), int(math.Floor(spawnY))-1, int(math.Floor(spawnZ))
	processBarrier(t, conn)

	check := func(surface uint16, wantDamage float32) {
		t.Helper()
		if !w.SetBlock(blockX, blockY, blockZ, surface) {
			t.Fatal("设置落点方块失败")
		}
		player.stateMu.Lock()
		player.health = maxPlayerHealth
		player.dead.Store(false)
		player.lastHurt = time.Time{}
		player.stateMu.Unlock()
		player.resetFallState()
		// 下落 6 格：先在空中一帧建立下落起点，再在落点结算。
		player.updateFallState(w, spawnX, float64(blockY+7), spawnZ)
		player.updateFallState(w, spawnX, float64(blockY+1), spawnZ)
		health, _, _ := player.healthStatus()
		if got := maxPlayerHealth - health; math.Abs(float64(got-wantDamage)) > 1e-3 {
			t.Fatalf("落点状态 %d 的摔落伤害 = %v, want %v", surface, got, wantDamage)
		}
	}
	check(slimeBlockState(t), 0)
	check(world.StoneBlock, 3)
}

// expectBounceSurvives 发送 /list 屏障并断言在收到回复前没有位置回拉
// （防飞行把反弹上升判成飞行）也没有摔落伤害包。
func expectBounceSurvives(t *testing.T, conn net.Conn) {
	t.Helper()
	sendChatCommand(t, conn, "/list")
	deadline := time.Now().Add(playPacketTimeout)
	for {
		if time.Now().After(deadline) {
			t.Fatal("未收到 /list 回复")
		}
		id, payload := readCompressedPacket(t, conn)
		switch {
		case id == 0x2B:
			replyKeepAlive(t, conn, payload)
		case id == protocol.PlayPacketIDSynchronizePlayerPos:
			t.Fatal("黏液块反弹的上升被回拉了")
		case id == protocol.PlayPacketIDDamageEvent:
			t.Fatal("落在黏液块上不应造成摔落伤害")
		case id == 0x77 && bytes.Contains(payload, []byte("当前有")):
			return
		}
	}
}

// dropOntoPlatform 先用服务端状态把玩家放到平台上方 6 格，再逐包下落到平台
// 顶面（网络上的上升会被悬空上升限制拒绝，所以起点直接写服务端状态）。
func dropOntoPlatform(t *testing.T, conn net.Conn, player *session, x, z, topY float64) {
	t.Helper()
	player.setPlayerPosition(x, topY+6, z, 0, 0)
	player.updateFallState(player.playerWorld(), x, topY+6, z)
	for dy := 5; dy >= 0; dy-- {
		sendPlayerPosition(t, conn, x, topY+float64(dy), z, dy == 0)
	}
}

// TestSlimeBlockBounceRiseNotResynced 验证客户端权威路径：落在黏液块上后
// 原版反弹的上升（5 tick 共 2 格，超过 maxJumpRise=1.3）不会被防飞行回拉，
// 落地也不结算摔落伤害。
func TestSlimeBlockBounceRiseNotResynced(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "SlimeRise")
	defer conn.Close()
	player := findSession(t, instance, "SlimeRise")
	x, z, topY := setupLandingArena(t, instance, slimeBlockState(t))
	processBarrier(t, conn)

	dropOntoPlatform(t, conn, player, x, z, topY)
	for i := 1; i <= 5; i++ {
		sendPlayerPosition(t, conn, x, topY+0.4*float64(i), z, false)
	}
	expectBounceSurvives(t, conn)
}

// TestSlimeBlockSneakLandingDoesNotBounce 验证潜行不弹（原版
// LivingEntity.isSuppressingBounce）：潜行落地不产生反弹，越界的上升会被
// 防飞行回拉；服务端反弹判定同样被抑制。
func TestSlimeBlockSneakLandingDoesNotBounce(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "SlimeSneak")
	defer conn.Close()
	player := findSession(t, instance, "SlimeSneak")
	x, z, topY := setupLandingArena(t, instance, slimeBlockState(t))
	sendPlayerInput(t, conn, protocol.PlayerInputShift)
	processBarrier(t, conn)

	if _, ok := player.slimeBlockLandingBounce(instance.testWorld(), x, topY, z, -1.5); ok {
		t.Fatal("潜行时不应产生黏液块反弹")
	}
	dropOntoPlatform(t, conn, player, x, z, topY)
	for i := 1; i <= 5; i++ {
		sendPlayerPosition(t, conn, x, topY+0.4*float64(i), z, false)
	}
	// 没有反弹预算：累计上升超过 maxJumpRise 后必须回拉。
	expectResyncPosition(t, conn)
}
