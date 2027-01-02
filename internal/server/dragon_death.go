//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 末影龙死亡动画与击败后流程（对照 26.3 EnderDragon.tickDeath /
// EndDragonFight.setDragonKilled）：
//   - 死亡后 200 tick 内每 tick 上升 0.1 格，第 1 tick 广播实体死亡事件与
//     全局 LevelEvent 1028（龙死亡音效），并持续生成爆炸粒子；
//   - 第 155..200 tick 每 5 tick 发放 floor(xp*0.08)，第 200 tick 补发剩余
//     floor(xp*0.2)（首次击杀 12000，后续 500）；
//   - 第 200 tick 发送 WIN_GAME、移除实体并开始逐阶段构建出口传送门：
//     基座 → 传送门核心 → 龙蛋（仅首次击杀）→ 20 个折跃门。
const dragonDeathAnimationTicks = 200

const (
	dragonDeathXPAwardStartTick = 155
	dragonDeathXPAwardStep      = 5
	dragonDeathPortalStageBase  = 1
	dragonDeathPortalStageCore  = 2
	dragonDeathPortalStageEgg   = 3
	dragonDeathPortalStageGates = 4
)

var (
	dragonExplosionParticleID = sync.OnceValues(func() (int32, bool) {
		return registry.StaticEntryID("minecraft:particle_type", "minecraft:explosion")
	})
	dragonEndGatewayTypeID = sync.OnceValues(func() (int32, bool) {
		return registry.StaticEntryID("minecraft:block_entity_type", "minecraft:end_gateway")
	})
	dragonGatewayOffsets = sync.OnceValue(func() [20][2]int {
		var offsets [20][2]int
		for i := range offsets {
			angle := 2 * math.Pi * float64(i) / 20
			offsets[i][0] = int(math.Round(math.Cos(angle) * 96))
			offsets[i][1] = int(math.Round(math.Sin(angle) * 96))
		}
		return offsets
	})
	r1305EndPortalStateID = sync.OnceValues(func() (uint16, bool) {
		st, ok := registry.BlockStateIDs["minecraft:end_portal"]
		return st, ok
	})
	r1305DragonEggStateID = sync.OnceValues(func() (uint16, bool) {
		st, ok := registry.BlockStateIDs["minecraft:dragon_egg"]
		return st, ok
	})
	r1305EndGatewayStateID = sync.OnceValues(func() (uint16, bool) {
		st, ok := registry.BlockStateIDs["minecraft:end_gateway"]
		return st, ok
	})
)

type dragonBlockUpdate struct {
	x, y, z int
	state   uint16
}

type dragonDeathActions struct {
	packets      [][]byte
	blockUpdates []dragonBlockUpdate
	xpAwards     []int32
	globalEvent  []byte
}

// tickDragonDeathLocked 推进死亡动画或出口传送门构建阶段；调用方持有 entityMu。
func (s *Server) tickDragonDeathLocked(d *dragonEntity, players []*session) dragonDeathActions {
	var actions dragonDeathActions
	if s == nil || d == nil {
		return actions
	}
	if !d.DeathFinished {
		if !isFiniteFloat64(d.X) || !isFiniteFloat64(d.Y) || !isFiniteFloat64(d.Z) {
			d.DeathFinished = true
			return actions
		}
		d.DeathTicks++
		d.Y += 0.1
		// 身体上升时同步移动各部位中心，保持死亡动画期间的 AABB 一致。
		d.Parts.Head.Y += 0.1
		d.Parts.Neck.Y += 0.1
		d.Parts.Body.Y += 0.1
		d.Parts.WingL.Y += 0.1
		d.Parts.WingR.Y += 0.1
		d.Parts.Tail1.Y += 0.1
		d.Parts.Tail2.Y += 0.1
		d.Parts.Tail3.Y += 0.1
		if d.DeathTicks == 1 {
			actions.packets = append(actions.packets, protocol.EncodeEntityEvent(d.ID, protocol.EntityEventDeath))
			actions.globalEvent = protocol.EncodeWorldEvent(1028,
				int(math.Floor(d.X)), int(math.Floor(d.Y)), int(math.Floor(d.Z)), 0, true)
		}
		// 原版每 tick 在龙身附近生成一个 EXPLOSION 粒子（随机偏移）。
		if particleID, ok := dragonExplosionParticleID(); ok {
			fx := float64(s.nextInt(9)-4) * 0.5
			fy := float64(s.nextInt(7)-3) * 0.5
			fz := float64(s.nextInt(9)-4) * 0.5
			actions.packets = append(actions.packets, protocol.EncodeLevelParticles(
				d.X+fx, d.Y+2+fy, d.Z+fz, 0, 0, 0, 0, 1, particleID, false))
		}
		if d.DeathXP > 0 &&
			d.DeathTicks >= dragonDeathXPAwardStartTick && d.DeathTicks < dragonDeathAnimationTicks &&
			d.DeathTicks%dragonDeathXPAwardStep == 0 {
			amount := int32(math.Floor(float64(d.DeathXP) * 0.08))
			if amount > 0 {
				d.DeathXPAwarded += amount
				actions.xpAwards = append(actions.xpAwards, amount)
			}
		}
		if d.DeathTicks >= dragonDeathAnimationTicks {
			remaining := d.DeathXP - d.DeathXPAwarded
			if d.DeathXP <= 0 || remaining < 0 {
				remaining = 0
			}
			if remaining > 0 {
				d.DeathXPAwarded += remaining
				actions.xpAwards = append(actions.xpAwards, remaining)
			}
			d.DeathFinished = true
			s.dragonFightMu.Lock()
			s.dragonKilled = true
			s.dragonPreviouslyKilled = true
			if len(s.dragonGateways) < 20 {
				s.dragonGateways = append(s.dragonGateways, len(s.dragonGateways))
			}
			s.dragonFightMu.Unlock()
			r1806DestroyID := [1]int32{d.ID}
			actions.packets = append(actions.packets,
				protocol.EncodeEntityDestroy(r1806DestroyID[:]),
				protocol.EncodeGameEvent(gameEventWinGame, 0),
			)
			// 首次击杀才需要构建出口传送门、龙蛋与折跃门。
			if d.DeathFirstKill {
				if centerY, ok := endExitPortalY(s.worldFor(world.DimensionEnd)); ok {
					s.dragonPortalStage = dragonDeathPortalStageBase
					s.dragonPortalCenterY = centerY
					s.dragonPortalFirstKill = true
				}
			}
		}
		return actions
	}
	if s.dragonPortalStage <= 0 {
		return actions
	}
	w := s.worldFor(world.DimensionEnd)
	if w == nil {
		s.dragonPortalStage = 0
		return actions
	}
	actions.blockUpdates = append(actions.blockUpdates,
		buildDragonExitPortalStage(w, s.dragonPortalStage, s.dragonPortalCenterY, s.dragonPortalFirstKill)...)
	s.dragonPortalStage++
	if s.dragonPortalStage > dragonDeathPortalStageGates {
		s.dragonPortalStage = 0
	}
	return actions
}

func (s *Server) broadcastDragonDeathActions(actions dragonDeathActions, x, y, z float64, id int32, players []*session) {
	if s == nil || !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return
	}
	if len(actions.globalEvent) > 0 {
		for _, player := range players {
			if player != nil && player.isJoined() {
				player.tryWrite(actions.globalEvent)
			}
		}
	}
	for _, packet := range actions.packets {
		s.broadcastToNearby(world.DimensionEnd, packet, x, z, players)
	}
	for _, update := range actions.blockUpdates {
		s.broadcastBlockUpdate(world.DimensionEnd, update.x, update.y, update.z, int32(update.state))
	}
	if s.rules.doMobLoot.Load() {
		for _, amount := range actions.xpAwards {
			s.spawnXPOrbs(world.DimensionEnd, x, y, z, amount)
		}
	}
	_ = id
}

// buildDragonExitPortalStage 构建出口传送门的一个阶段并返回需要广播的方块更新。
// stage 1 基座与清空、stage 2 3×3 末地传送门、stage 3 龙蛋、stage 4 折跃门。
func buildDragonExitPortalStage(w *world.World, stage, centerY int, firstKill bool) []dragonBlockUpdate {
	if w == nil {
		return nil
	}
	capHint := 0
	switch stage {
	case dragonDeathPortalStageBase:
		capHint = 125
	case dragonDeathPortalStageCore:
		capHint = 9
	case dragonDeathPortalStageEgg:
		capHint = 1
	case dragonDeathPortalStageGates:
		capHint = 20
	}
	updates := make([]dragonBlockUpdate, 0, capHint)
	set := func(x, y, z int, state uint16) {
		if _, ok := world.SectionIndex(y); !ok {
			return
		}
		if w.SetBlock(x, y, z, state) {
			updates = append(updates, dragonBlockUpdate{x: x, y: y, z: z, state: state})
		}
	}
	switch stage {
	case dragonDeathPortalStageBase:
		bedrock := world.BedrockBlock
		air := world.AirBlock
		for dx := -2; dx <= 2; dx++ {
			for dz := -2; dz <= 2; dz++ {
				set(dx, centerY-1, dz, bedrock)
				for dy := 0; dy <= 3; dy++ {
					set(dx, centerY+dy, dz, air)
				}
			}
		}
	case dragonDeathPortalStageCore:
		portalState, ok := r1305EndPortalStateID()
		if !ok {
			return nil
		}
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				set(dx, centerY, dz, portalState)
			}
		}
	case dragonDeathPortalStageEgg:
		if !firstKill {
			return nil
		}
		eggState, ok := r1305DragonEggStateID()
		if !ok {
			return nil
		}
		if _, ok := world.SectionIndex(centerY + 1); !ok {
			return nil
		}
		if w.BlockAtNoLoad(0, centerY+1, 0) != eggState {
			set(0, centerY+1, 0, eggState)
		}
	case dragonDeathPortalStageGates:
		gatewayState, ok := r1305EndGatewayStateID()
		if !ok {
			return nil
		}
		gatewayTypeID, hasGatewayType := dragonEndGatewayTypeID()
		offsets := dragonGatewayOffsets()
		for i := range offsets {
			gx, gz := offsets[i][0], offsets[i][1]
			gy := w.SurfaceY(gx, gz) + 2
			if gy < 64 {
				gy = 64
			}
			if _, ok := world.SectionIndex(gy); !ok {
				continue
			}
			set(gx, gy, gz, gatewayState)
			if hasGatewayType {
				_ = w.SetBlockEntity(gx, gy, gz, world.BlockEntity{
					TypeID:       gatewayTypeID,
					GatewayExit:  [3]int{gx * 4, gy, gz * 4},
					GatewayExact: false,
				})
			}
		}
	}
	return updates
}
