//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 钟（minecraft:bell）的右键敲响。
//
// 原版 BellBlockEntity：收到方块事件后，若 32 格内存在袭击者
// （#minecraft:raiders）则共鸣，给 48 格内的袭击者施加 3 秒发光；同时播放
// block.bell.use / block.bell.resonate 并让客户端播放摆动动画。本实现直接
// 广播 Block Action（事件 ID 1）与音效，并在服务端给袭击者施加 60 tick 发光。
// 未实现钟的“村民回家/袭击提示”等更完整的袭击联动（gmcs 的袭击系统是
// 最小垂直切片，见 raid.go），也不限制连点频率（原版摆动动画可以重复触发）。
const (
	bellRingRadius     = 48.0
	bellResonateRadius = 32.0
	bellGlowingTicks   = 60
	bellRingEventID    = 1
	bellRingEventParam = 0
	maxBellGlowTargets = 64

	r1908BellRingRadiusSq     = bellRingRadius * bellRingRadius
	r1908BellResonateRadiusSq = bellResonateRadius * bellResonateRadius
)

type r1908BellSoundTable struct {
	useID      int32
	useOK      bool
	resonateID int32
	resonateOK bool
}

var r1908BellSounds = sync.OnceValue(func() r1908BellSoundTable {
	var t r1908BellSoundTable
	if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.bell.use"); ok {
		t.useID = id
		t.useOK = true
	}
	if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.bell.resonate"); ok {
		t.resonateID = id
		t.resonateOK = true
	}
	return t
})

// bellGlowTarget 是一个待广播发光的袭击者。
type bellGlowTarget struct {
	id       int32
	effect   []byte
	metadata []byte
}

// tryUseBell 处理右键钟：敲响并让附近袭击者发光。不是钟时返回 false。
// 与原版一致：只有 32 格内存在袭击者时才触发共鸣，随后给 48 格内的全部
// 袭击者施加 3 秒发光。
func (s *Server) tryUseBell(player *session, w *world.World, dim world.Dimension, x, y, z int, current uint16) bool {
	if s == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if player != nil && (player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator)) {
		return false
	}
	name, ok := registry.BlockNameByState(current)
	if !ok || name != "minecraft:bell" {
		return false
	}
	if player != nil {
		player.awardCustomStat(protocol.CustomStatBellRing, 1)
	}
	bx, by, bz := float64(x)+0.5, float64(y)+0.5, float64(z)+0.5
	sounds := r1908BellSounds()
	// 音效与方块事件先广播，客户端看到摆动与听到声音不依赖实体效果。
	if sounds.useOK {
		s.writeToNearbyPlayers(protocol.EncodeSoundEffect(sounds.useID, protocol.SoundCategoryBlock,
			bx, by, bz, 1, 1, 0),
			dim, bx, bz, nil)
	}
	players := s.playerSnapshot()
	s.broadcastToNearby(dim, protocol.EncodeBlockAction(x, y, z, bellRingEventID, bellRingEventParam, int32(current)),
		bx, bz, players)

	var candidatesBuf [maxBellGlowTargets]*mob
	candidateCount := 0
	resonated := false
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != dim {
			continue
		}
		if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
			continue
		}
		typeID, ok := s.mobTypeIDs[m.Kind]
		if !ok || !registry.EntityTypeInTag("minecraft:raiders", typeID) {
			continue
		}
		dx, dy, dz := m.X-bx, m.Y-by, m.Z-bz
		distSq := dx*dx + dy*dy + dz*dz
		if !isFiniteFloat64(distSq) || distSq > r1908BellRingRadiusSq {
			continue
		}
		if distSq <= r1908BellResonateRadiusSq {
			resonated = true
		}
		if candidateCount < maxBellGlowTargets {
			candidatesBuf[candidateCount] = m
			candidateCount++
		}
	}
	var targetsBuf [maxBellGlowTargets]bellGlowTarget
	targetCount := 0
	if resonated {
		for i := 0; i < candidateCount; i++ {
			m := candidatesBuf[i]
			applyMobEffectInstance(&m.Effects, registry.MobEffectGlowing, bellGlowingTicks, 0)
			m.Glowing = true
			targetsBuf[targetCount] = bellGlowTarget{
				id:       m.ID,
				effect:   mobEffectPacket(m.ID, registry.MobEffectGlowing, m.Effects[registry.MobEffectGlowing]),
				metadata: protocol.EncodeEntityMetadataByte(m.ID, 0, mobSharedFlags(m)),
			}
			targetCount++
		}
	}
	s.entityMu.Unlock()
	if resonated && sounds.resonateOK {
		s.writeToNearbyPlayers(protocol.EncodeSoundEffect(sounds.resonateID, protocol.SoundCategoryBlock,
			bx, by, bz, 1, 1, 0),
			dim, bx, bz, nil)
	}
	for i := 0; i < targetCount; i++ {
		target := targetsBuf[i]
		s.broadcastToNearby(dim, target.effect, bx, bz, players)
		s.broadcastToNearby(dim, target.metadata, bx, bz, players)
	}
	// 带不祥之兆的玩家敲钟时在钟的位置触发最小袭击（原版由村庄判定触发）。
	s.tryStartRaidFromBell(player, dim, x, y, z)
	return true
}
