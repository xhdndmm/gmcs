//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 鸣骇者心脏（minecraft:creaking_heart）：鸣骇者与心脏绑定，心脏方块被破坏时
// 对应鸣骇者立即死亡（原版 CreakingHeartBlockEntity 持有 creaking 关联，心脏
// 破坏后鸣骇者随之消失）。
//
// 已知近似（见 docs/TODO.md）：
//   - 绑定在鸣骇者生成时按 16 格内最近的心脏方块建立（原版由心脏方块实体在
//     夜晚唤醒/绑定鸣骇者），绑定关系不随 entities.json 持久化；
//   - 一个心脏只记录最近绑定的鸣骇者，不限制同区域多个鸣骇者；
//   - 心脏的 creaking_heart_state/natural 方块状态不写回世界（本仓库没有
//     生成这两种属性的状态表），客户端看不到 awake/dormant 外观变化；
//   - 鸣骇者受到的伤害不转嫁到心脏（原版伤害由心脏吸收，心脏破坏前鸣骇者
//     无法被杀死）。

const (
	// creakingHeartBindRadius 是鸣骇者生成时寻找心脏方块的水平/垂直半径。
	creakingHeartBindRadius = 16
)

// bindCreakingHeart 把新生成的鸣骇者绑定到半径内最近的 Creaking Heart 方块。
// 找不到心脏时不做任何处理（鸣骇者仍按普通生物存活）。
func (s *Server) bindCreakingHeart(m *mob) {
	bestDistance := math.MaxFloat64
	var bestKey containerKey
	found := false
	s.scanSculkBlocks(m.Dim, m.X, m.Y, m.Z, creakingHeartBindRadius,
		func(pos [3]int, kind sculkBlockKind, _ uint16) {
			if kind != sculkBlockCreakingHeart {
				return
			}
			dx := float64(pos[0]) + 0.5 - m.X
			dy := float64(pos[1]) + 0.5 - m.Y
			dz := float64(pos[2]) + 0.5 - m.Z
			distance := dx*dx + dy*dy + dz*dz
			if distance >= bestDistance {
				return
			}
			bestDistance = distance
			bestKey = containerKey{dim: m.Dim, x: pos[0], y: pos[1], z: pos[2]}
			found = true
		})
	if !found {
		return
	}
	s.entityMu.Lock()
	m.HasHeart = true
	m.HeartDim = bestKey.dim
	m.HeartX, m.HeartY, m.HeartZ = bestKey.x, bestKey.y, bestKey.z
	if s.creakingHearts == nil {
		s.creakingHearts = make(map[containerKey]int32)
	}
	s.creakingHearts[bestKey] = m.ID
	s.entityMu.Unlock()
}

// releaseCreakingHeart 在心脏方块被破坏时结算绑定的鸣骇者：标记死亡并广播
// 死亡动画/音效（与生物正常死亡的广播一致），然后清除绑定。
func (s *Server) releaseCreakingHeart(dim world.Dimension, pos [3]int) {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.entityMu.Lock()
	creakingID, ok := s.creakingHearts[key]
	if !ok {
		s.entityMu.Unlock()
		return
	}
	delete(s.creakingHearts, key)
	creaking := s.mobs[creakingID]
	if creaking == nil || creaking.Kind != mobCreaking || !creaking.HasHeart ||
		creaking.HeartX != pos[0] || creaking.HeartY != pos[1] || creaking.HeartZ != pos[2] ||
		creaking.Dim != dim || creaking.Dead {
		s.entityMu.Unlock()
		return
	}
	creaking.HasHeart = false
	creaking.Health = 0
	creaking.Dead = true
	creaking.DeadTicks = 0
	x, z := creaking.X, creaking.Z
	s.entityMu.Unlock()
	s.broadcastToNearby(dim, protocol.EncodeEntityEvent(creakingID, protocol.EntityEventDeath), x, z, s.playerSnapshot())
	s.broadcastToNearby(dim,
		protocol.EncodeEntitySoundEffect(s.mobDeathSound(mobCreaking), protocol.SoundCategoryHostile, creakingID, 1, 1, 0),
		x, z, s.playerSnapshot())
}
