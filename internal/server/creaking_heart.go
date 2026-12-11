//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 鸣骇者心脏（minecraft:creaking_heart）：鸣骇者与心脏绑定，心脏方块被破坏时
// 对应鸣骇者立即死亡（原版 CreakingHeartBlockEntity 持有 creaking 关联，心脏
// 破坏后鸣骇者随之消失）。
//
// 伤害转嫁：鸣骇者本体受到的每次伤害先扣心脏的剩余生命（HeartHealth），
// 心脏生命归零后移除心脏方块，releaseCreakingHeart 随之杀死鸣骇者并清理
// 绑定。心脏存活期间鸣骇者本体不掉血；无限无敌被有限的 HeartHealth 限制。
//
// 已知近似（见 docs/TODO.md）：
//   - 绑定在鸣骇者生成时按 16 格内最近的心脏方块建立（原版由心脏方块实体在
//     夜晚唤醒/绑定鸣骇者），绑定关系与 HeartHealth 都不随 entities.json 持久化；
//   - 一个心脏只记录最近绑定的鸣骇者，不限制同区域多个鸣骇者；
//   - 心脏的 creaking_heart_state/natural 方块状态不写回世界（本仓库没有
//     生成这两种属性的状态表），客户端看不到 awake/dormant 外观变化；
//   - HeartHealth 的数值是近似值、未与原版对拍；近战只转嫁基础伤害
//     （playerMeleeDamage），不叠加暴击/附魔加成；心脏的受击无敌帧未建模，
//     每次命中都会扣生命。

const (
	// creakingHeartBindRadius 是鸣骇者生成时寻找心脏方块的水平/垂直半径。
	creakingHeartBindRadius = 16
	// creakingHeartMaxHealth 是心脏可吸收的伤害总量（近似值，未与原版对拍）。
	// 鸣骇者本体受到的伤害按此折算为心脏生命损失，归零时心脏方块被破坏。
	creakingHeartMaxHealth = 20
)

// creakingHeartStateWith 返回保留 axis/natural、只改 creaking_heart_state 的
// 状态（0 uprooted、1 dormant、2 awake）。reports/blocks.json 的 18 个状态
// 按 axis 外层、state 中层、natural 内层排列。
func creakingHeartStateWith(state uint16, target int) (uint16, bool) {
	if target < 0 || target > 2 {
		return 0, false
	}
	base, ok := registry.BlockStateIDs[creakingHeartBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != creakingHeartBlockName || r.End-r.Start != 17 {
		return 0, false
	}
	if state < r.Start || state > r.End {
		return 0, false
	}
	offset := int(state - r.Start)
	axis := offset / 6
	natural := offset%2 == 0
	next := r.Start + uint16(axis*6+target*2)
	if !natural {
		next++
	}
	return next, true
}

// creakingHeartStateOf 返回 creaking_heart_state（0 uprooted、1 dormant、2 awake）。
func creakingHeartStateOf(state uint16) (int, bool) {
	base, ok := registry.BlockStateIDs[creakingHeartBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != creakingHeartBlockName || r.End-r.Start != 17 {
		return 0, false
	}
	if state < r.Start || state > r.End {
		return 0, false
	}
	return int((state-r.Start)%6) / 2, true
}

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
	m.HeartHealth = creakingHeartMaxHealth
	if s.creakingHearts == nil {
		s.creakingHearts = make(map[containerKey]int32)
	}
	s.creakingHearts[bestKey] = m.ID
	s.entityMu.Unlock()
	if w := s.worldFor(bestKey.dim); w != nil {
		if next, ok := creakingHeartStateWith(w.BlockAtNoLoad(bestKey.x, bestKey.y, bestKey.z), 2); ok &&
			w.SetBlock(bestKey.x, bestKey.y, bestKey.z, next) {
			s.broadcastBlockUpdate(bestKey.dim, bestKey.x, bestKey.y, bestKey.z, int32(next))
		}
	}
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

// absorbCreakingHeartDamageLocked 把鸣骇者本体的一次伤害转嫁给绑定的心脏：
// 扣 HeartHealth，不再扣鸣骇者生命。返回 absorbed 表示伤害被心脏拦截；
// breakNow 表示心脏生命已在本次伤害后归零，调用方应在释放 entityMu 后用
// breakCreakingHeart 或 queueCreakingHeartBreak 移除心脏方块；key 是心脏位置。
// 绑定表缺失（心脏已被其他路径结算）时清除 HasHeart 并返回 absorbed=false，
// 让伤害按普通流程继续，避免退化成无限无敌。调用方必须持有 entityMu。
func (s *Server) absorbCreakingHeartDamageLocked(m *mob, damage float32) (absorbed, breakNow bool, key containerKey) {
	if m == nil || m.Kind != mobCreaking || !m.HasHeart {
		return false, false, containerKey{}
	}
	key = containerKey{dim: m.HeartDim, x: m.HeartX, y: m.HeartY, z: m.HeartZ}
	creakingID, ok := s.creakingHearts[key]
	if !ok || creakingID != m.ID {
		m.HasHeart = false
		return false, false, containerKey{}
	}
	if damage < 0 {
		damage = 0
	}
	m.HeartHealth -= damage
	if m.HeartHealth <= 0 {
		m.HeartHealth = 0
		breakNow = true
	}
	return true, breakNow, key
}

// damageCreakingViaHeart 把一次近战伤害转嫁给鸣骇者绑定的心脏；心脏生命归零
// 时同步移除心脏方块（releaseCreakingHeart 随之杀死鸣骇者）。返回 true 表示
// 伤害被心脏吸收（鸣骇者本体未受伤）。
func (s *Server) damageCreakingViaHeart(creakingID int32, damage float32) bool {
	s.entityMu.Lock()
	m := s.mobs[creakingID]
	absorbed, breakNow, key := s.absorbCreakingHeartDamageLocked(m, damage)
	s.entityMu.Unlock()
	if !absorbed {
		return false
	}
	if breakNow {
		s.breakCreakingHeart(key)
	}
	return true
}

// breakCreakingHeart 在 entityMu 之外移除生命耗尽的心脏方块；方块移除通过
// removeBlockAndBroadcast 触发 releaseCreakingHeart 结算鸣骇者死亡。方块已不在
// 或无法移除时仍直接结算绑定，避免鸣骇者悬空存活。
func (s *Server) breakCreakingHeart(key containerKey) {
	if w := s.worldFor(key.dim); w != nil {
		current := w.BlockAtNoLoad(key.x, key.y, key.z)
		if name, ok := s.blockNameOf(current); ok && name == creakingHeartBlockName {
			if s.removeBlockAndBroadcast(key.dim, w, key.x, key.y, key.z, current) {
				return
			}
		}
	}
	s.releaseCreakingHeart(key.dim, [3]int{key.x, key.y, key.z})
}

// queueCreakingHeartBreak 在持有 entityMu 时登记一次延迟的心脏破坏，避免在
// entityMu 内走会再次加锁的方块破坏/掉落路径。调用方必须持有 entityMu。
func (s *Server) queueCreakingHeartBreak(key containerKey) {
	for _, pending := range s.pendingCreakingHeartBreaks {
		if pending == key {
			return
		}
	}
	s.pendingCreakingHeartBreaks = append(s.pendingCreakingHeartBreaks, key)
}

// drainCreakingHeartBreaks 在 entityMu 之外移除已耗尽生命的心脏方块，由每帧
// tick 末尾调用（见 entity.go tickFrame）。
func (s *Server) drainCreakingHeartBreaks() {
	s.entityMu.Lock()
	if len(s.pendingCreakingHeartBreaks) == 0 {
		s.entityMu.Unlock()
		return
	}
	pending := s.pendingCreakingHeartBreaks
	s.pendingCreakingHeartBreaks = nil
	s.entityMu.Unlock()
	for _, key := range pending {
		s.breakCreakingHeart(key)
	}
}
