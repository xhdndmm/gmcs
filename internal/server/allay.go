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

// Allay 复制：玩家在 Allay 跳舞（3 格内有正在播放的唱片机）且它不在复制冷却
// 中时，给它紫水晶碎片会让它复制出一只新的 Allay，两者都进入复制冷却。
// 对应原版 Allay.mobInteract 的紫水晶碎片分支。
//
// 已知近似（见 docs/TODO.md）：
//   - “跳舞”只按 3 格内的唱片机 has_record=true 判定（见 jukeboxPlayingNear），
//     不建模歌曲播放结束与音符盒音乐；DATA_DANCING 元数据在状态变化时同步
//     （allayDancingUpdate）；
//   - 复制冷却取 3000 tick（约 2.5 分钟），未与反编译常量逐项对拍；
//   - 复制时只广播爱心粒子，不发送专属音效（注册表没有 allay 复制音效条目）；
//   - 取物/投递见 allay_delivery.go：空手时选择附近最近的掉落物作为目标，
//     逐 tick 沿三维空气路径飞过去，进入 1.25 格后才拾取；携带 40 tick 后
//     优先交给 8 格内能放下物品的玩家，剩余部分落到安全检查通过的地面。
//     不使用原版 Brain 的 liked_player/GiveItemToPlayer 行为与寻路。

const (
	// mobDanceMusicRadius 是 Allay 与鹦鹉检测唱片机音乐的水平/垂直半径（原版
	// JukeboxSongPlayer 通知 3 格内的 Allay/Parrot，两者共用同一距离）。
	mobDanceMusicRadius = 3
	// allayDuplicationCooldownTicks 是复制后的冷却 tick（约 2.5 分钟）。
	allayDuplicationCooldownTicks = 3000
	// allayDuplicationHeartParticles 是复制时广播的爱心粒子数量。
	allayDuplicationHeartParticles = 8
)

// jukeboxPlayingNear 报告 (x, y, z) 周围 radius 格（三个轴）内是否有正在
// 播放的唱片机（has_record=true）。Allay 与鹦鹉的跳舞判定共用该扫描。
func (s *Server) jukeboxPlayingNear(dim world.Dimension, x, y, z float64, radius int) bool {
	w := s.worldFor(dim)
	if w == nil {
		return false
	}
	playing, ok := jukeboxState(true)
	if !ok {
		return false
	}
	centerX, centerY, centerZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	for dx := -radius; dx <= radius; dx++ {
		for dy := -radius; dy <= radius; dy++ {
			for dz := -radius; dz <= radius; dz++ {
				state := w.BlockAtNoLoad(centerX+dx, centerY+dy, centerZ+dz)
				if state == playing {
					return true
				}
			}
		}
	}
	return false
}

// allayDancing 报告 Allay 是否正在跳舞：周围 mobDanceMusicRadius 格内有正在播放
// 的唱片机（has_record=true）。
func (s *Server) allayDancing(m *mob) bool {
	return s.jukeboxPlayingNear(m.Dim, m.X, m.Y, m.Z, mobDanceMusicRadius)
}

// allayDancingMetadata 返回 Allay DATA_DANCING 的 Set Entity Data 包。
func allayDancingMetadata(id int32, dancing bool) []byte {
	return protocol.EncodeEntityMetadataBool(id, protocol.EntityMetadataAllayDancingIndex, dancing)
}

// allayDancingUpdate 比较 Allay 当前跳舞状态与最近一次同步给客户端的状态；
// 变化时更新 m.AllayDancing 并返回待广播的元数据包，否则返回 nil。
// 调用方必须持有 entityMu。
func (s *Server) allayDancingUpdate(m *mob) []byte {
	if m == nil || m.Kind != mobAllay {
		return nil
	}
	dancing := s.allayDancing(m)
	if dancing == m.AllayDancing {
		return nil
	}
	m.AllayDancing = dancing
	return allayDancingMetadata(m.ID, dancing)
}

// duplicateAllay 在源 Allay 旁生成一只新的 Allay，并给两只都设置复制冷却。
// 返回新生成的 Allay；生成失败时返回 nil（调用方不应消耗紫水晶碎片）。
func (s *Server) duplicateAllay(source *mob) *mob {
	if source == nil {
		return nil
	}
	s.entityMu.Lock()
	dim, x, y, z := source.Dim, source.X, source.Y, source.Z
	s.entityMu.Unlock()
	duplicate := s.addMob(dim, mobAllay, x+0.6, y, z+0.6)
	if duplicate == nil {
		return nil
	}
	s.entityMu.Lock()
	source.DuplicationCooldown = allayDuplicationCooldownTicks
	duplicate.DuplicationCooldown = allayDuplicationCooldownTicks
	s.entityMu.Unlock()
	if particleID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:heart"); ok {
		s.broadcastToNearby(dim,
			protocol.EncodeLevelParticles(x, y+1, z, 0.5, 0.5, 0.5, 0,
				allayDuplicationHeartParticles, particleID, false),
			x, z, s.playerSnapshot())
	}
	return duplicate
}

// tickAllayDuplicationCooldown 递减 Allay 的复制冷却（由 tickMobs 每 tick 调用，
// 调用方必须持有 entityMu）。
func (m *mob) tickAllayDuplicationCooldown() {
	if m.Kind == mobAllay && m.DuplicationCooldown > 0 {
		m.DuplicationCooldown--
	}
}
