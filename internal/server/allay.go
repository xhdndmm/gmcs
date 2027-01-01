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

var (
	jukeboxPlayingOnce  sync.Once
	jukeboxPlayingState uint16
	jukeboxPlayingOK    bool
)

func cachedJukeboxPlayingState() (uint16, bool) {
	jukeboxPlayingOnce.Do(func() {
		jukeboxPlayingState, jukeboxPlayingOK = jukeboxState(true)
	})
	return jukeboxPlayingState, jukeboxPlayingOK
}

// Allay 复制：玩家在 Allay 跳舞（3 格内有正在播放的唱片机）且它不在复制冷却
// 中时，给它紫水晶碎片会让它复制出一只新的 Allay，两者都进入复制冷却。
// 对应原版 Allay.mobInteract 的紫水晶碎片分支。
//
// 反编译依据（1.21.11 server.jar，官方混淆映射 k）：Allay.java 的
// DUPLICATION_COOLDOWN_TICKS=6000、NUM_OF_DUPLICATION_HEARTS=3、
// MAX_NOTEBLOCK_DISTANCE=1024；AllayAi.java 的
// ITEM_PICKUP_COOLDOWN_TICKS 由 GoAndGiveItemsToTarget 投出物品后设为 60，
// DISTANCE_TO_WANTED_ITEM=32。
//
// 已知近似（见 docs/TODO.md）：
//   - “跳舞”只按 3 格内的唱片机 has_record=true 判定（见 jukeboxPlayingNear），
//     不建模歌曲播放结束与音符盒音乐；DATA_DANCING 元数据在状态变化时同步
//     （allayDancingUpdate）；
//   - 复制冷却与爱心数量按反编译常量 6000/3；DATA_CAN_DUPLICATE（索引 17）
//     随冷却进入/结束及生成/迟到跟踪同步；
//   - 复制时只广播爱心粒子，不发送专属音效（注册表没有 allay 复制音效条目）；
//   - 取物/投递见 allay_delivery.go：空手时选择附近最近的掉落物作为目标，
//     逐 tick 沿三维空气路径飞过去，进入 1.25 格后才拾取；携带物品时只把
//     同类堆叠当作合并目标（原版 wantsToPickUp），携带 40 tick 后优先交给
//     8 格内能放下物品的玩家，liked_player 排在其他玩家之前；剩余部分落到
//     安全检查通过的地面。liked_player 只保存 UUID 记忆，不落盘（原版
//     Allay 的 NBT 只保存 listener 与 DuplicationCooldown）。

const (
	// mobDanceMusicRadius 是 Allay 与鹦鹉检测唱片机音乐的水平/垂直半径（原版
	// JukeboxSongPlayer 通知 3 格内的 Allay/Parrot，两者共用同一距离）。
	mobDanceMusicRadius = 3
	// maxJukeboxScanRadius 限制 jukeboxPlayingNear 的扫描半径，避免超大半径导致 DoS。
	maxJukeboxScanRadius = 16
	// allayDuplicationCooldownTicks 是复制后的冷却 tick；原版
	// Allay.DUPLICATION_COOLDOWN_TICKS = 6000（5 分钟）。
	allayDuplicationCooldownTicks = 6000
	// allayDuplicationHeartParticles 是复制时广播的爱心粒子数量；原版
	// Allay.NUM_OF_DUPLICATION_HEARTS = 3，handleEntityEvent(18) 播放 3 次。
	allayDuplicationHeartParticles = 3
)

// jukeboxPlayingNear 报告 (x, y, z) 周围 radius 格（三个轴）内是否有正在
// 播放的唱片机（has_record=true）。Allay 与鹦鹉的跳舞判定共用该扫描。
func (s *Server) jukeboxPlayingNear(dim world.Dimension, x, y, z float64, radius int) bool {
	if s == nil || radius < 0 || !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return false
	}
	if radius > maxJukeboxScanRadius {
		radius = maxJukeboxScanRadius
	}
	w := s.worldFor(dim)
	if w == nil || radius < 0 {
		return false
	}
	playing, ok := cachedJukeboxPlayingState()
	if !ok {
		return false
	}
	centerX, centerY, centerZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	// 按 7×7 列批量读取（每列一次 LoadedColumn），替代 343 次逐格
	// BlockAtNoLoad；半径固定为 3，栈上缓冲避免分配。
	var column [2*mobDanceMusicRadius + 1]uint16
	if radius != mobDanceMusicRadius {
		buf := make([]uint16, 2*radius+1)
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				n := w.LoadedColumn(centerX+dx, centerY-radius, centerY+radius, centerZ+dz, buf)
				for i := 0; i < n; i++ {
					if buf[i] == playing {
						return true
					}
				}
			}
		}
		return false
	}
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			n := w.LoadedColumn(centerX+dx, centerY-radius, centerY+radius, centerZ+dz, column[:])
			for i := 0; i < n; i++ {
				if column[i] == playing {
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
	if s == nil || m == nil {
		return false
	}
	return s.jukeboxPlayingNear(m.Dim, m.X, m.Y, m.Z, mobDanceMusicRadius)
}

// allayDancingMetadata 返回 Allay DATA_DANCING 的 Set Entity Data 包。
func allayDancingMetadata(id int32, dancing bool) []byte {
	return protocol.EncodeEntityMetadataBool(id, protocol.EntityMetadataAllayDancingIndex, dancing)
}

// allayCanDuplicateMetadata 返回 Allay DATA_CAN_DUPLICATE 的 Set Entity Data 包。
func allayCanDuplicateMetadata(id int32, canDuplicate bool) []byte {
	return protocol.EncodeEntityMetadataBool(id, protocol.EntityMetadataAllayCanDuplicateIndex, canDuplicate)
}

// allayCanDuplicateUpdate 在复制冷却状态变化时返回 DATA_CAN_DUPLICATE 包。
// 调用方必须持有 entityMu。
func (s *Server) allayCanDuplicateUpdate(m *mob) []byte {
	if s == nil || m == nil || m.Kind != mobAllay {
		return nil
	}
	canDuplicate := m.DuplicationCooldown <= 0
	if m.AllayCanDuplicate == canDuplicate {
		return nil
	}
	m.AllayCanDuplicate = canDuplicate
	return allayCanDuplicateMetadata(m.ID, canDuplicate)
}

// allayDancingUpdate 比较 Allay 当前跳舞状态与最近一次同步给客户端的状态；
// 变化时更新 m.AllayDancing 并返回待广播的元数据包，否则返回 nil。
// 调用方必须持有 entityMu。
func (s *Server) allayDancingUpdate(m *mob) []byte {
	if s == nil || m == nil || m.Kind != mobAllay {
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
	if s == nil || source == nil {
		return nil
	}
	s.entityMu.Lock()
	if source.Kind != mobAllay || source.Dead || source.DuplicationCooldown > 0 ||
		!isFiniteFloat64(source.X) || !isFiniteFloat64(source.Y) || !isFiniteFloat64(source.Z) {
		s.entityMu.Unlock()
		return nil
	}
	source.DuplicationCooldown = allayDuplicationCooldownTicks
	dim, x, y, z := source.Dim, source.X, source.Y, source.Z
	s.entityMu.Unlock()
	duplicate := s.addMob(dim, mobAllay, x+0.6, y, z+0.6)
	if duplicate == nil {
		s.entityMu.Lock()
		source.DuplicationCooldown = 0
		s.entityMu.Unlock()
		return nil
	}
	s.entityMu.Lock()
	duplicate.DuplicationCooldown = allayDuplicationCooldownTicks
	var canDuplicatePackets [2]pendingPacket
	packetCount := 0
	for _, target := range [2]*mob{source, duplicate} {
		if packet := s.allayCanDuplicateUpdate(target); packet != nil {
			canDuplicatePackets[packetCount] = pendingPacket{
				dim: dim, x: target.X, z: target.Z, packet: packet,
			}
			packetCount++
		}
	}
	s.entityMu.Unlock()
	players := s.playerSnapshot()
	for i := 0; i < packetCount; i++ {
		pending := canDuplicatePackets[i]
		s.broadcastToNearby(pending.dim, pending.packet, pending.x, pending.z, players)
	}
	if particleID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:heart"); ok {
		s.broadcastToNearby(dim,
			protocol.EncodeLevelParticles(x, y+1, z, 0.5, 0.5, 0.5, 0,
				allayDuplicationHeartParticles, particleID, false),
			x, z, players)
	}
	return duplicate
}

// allayIsLikedPlayer 报告 player 是否是 Allay 的 liked_player。对应原版
// Allay.isLikedPlayer（Brain LIKED_PLAYER 记忆中的 UUID 比较）；liked player
// 对 Allay 的近战伤害会被 hurtServer 直接拒绝。
func allayIsLikedPlayer(m *mob, player *session) bool {
	return m != nil && player != nil && m.AllayLikedPlayerSet &&
		m.AllayLikedPlayer == player.uuid
}

// allayHeldEquipmentMetadata 返回把 AllayHeld 同步到主手装备槽的 Set Equipment
// 包。原版 Allay.mobInteract 用 setItemInHand(MAIN_HAND, stack) 把携带物品
// 放进 EquipmentSlot.MAINHAND，客户端据此渲染手持物品；gmcs 的 AllayHeld 与
// 通用 Equipment 分离，因此携带变化时单独补发主手槽（空堆栈即清除）。
func allayHeldEquipmentMetadata(m *mob) []byte {
	if m == nil {
		return nil
	}
	entries := [1]protocol.EquipmentSlotEntry{
		{Slot: protocol.EquipmentMainHand, Data: m.AllayHeld.AppendSlot(nil)},
	}
	return protocol.EncodeSetEquipment(m.ID, entries[:])
}

// tickAllayDuplicationCooldown 递减 Allay 的复制冷却（由 tickMobs 每 tick 调用，
// 调用方必须持有 entityMu）。
func (m *mob) tickAllayDuplicationCooldown() {
	if m != nil && m.Kind == mobAllay && m.DuplicationCooldown > 0 {
		m.DuplicationCooldown--
	}
}
