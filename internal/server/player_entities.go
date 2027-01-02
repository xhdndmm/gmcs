//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 玩家实体同步：让其他玩家看到彼此（Add Entity / Entity Position Sync /
// 头部朝向 / Remove Entities）。皮肤由 Player Info 的档案属性提供；
// 注册表缺少玩家实体类型时整体禁用（其他功能不受影响）。
const playerMoveBroadcastRange = 64

// packetBufferPool 复用广播编码缓冲（稳态零分配）。
var packetBufferPool = sync.Pool{New: func() any {
	b := make([]byte, 0, protocol.EntityPositionSyncMaxSize)
	return &b
}}

// resolvePlayerEntityType 解析玩家实体类型 ID；失败时禁用玩家实体同步。
func (s *Server) resolvePlayerEntityType() {
	if s == nil {
		return
	}
	id, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:player")
	if !ok {
		slog.Warn("缺少玩家实体类型注册表项，玩家实体同步已禁用")
		return
	}
	s.playerTypeID = id
	s.playerEntitiesEnabled = true
}

// playerSpawnPacket 构造把玩家加入世界所需的 Add Entity 包。
func (s *Server) playerSpawnPacket(player *session) []byte {
	if s == nil || player == nil {
		return nil
	}
	x, y, z, yaw, pitch := player.playerPosition()
	if !finitePose(x, y, z, yaw, pitch) {
		return nil
	}
	return protocol.EncodeAddEntity(player.entityID, player.uuid, s.playerTypeID, x, y, z, 0, 0, 0, yaw, pitch)
}

// playerSkinPacket 构造玩家皮肤层显示掩码的实体元数据
// （Avatar 基类索引 16，值来自客户端 Client Information）。
func (s *Server) playerSkinPacket(player *session) []byte {
	if s == nil || player == nil {
		return nil
	}
	return protocol.EncodeEntityMetadataSkinParts(player.entityID, player.skinParts())
}

// writeToNearbyPlayers 把数据包写给指定维度内附近（水平距离 ≤
// playerMoveBroadcastRange）且已完成进入世界的玩家。
// 压缩帧惰性构造：附近有多名玩家时才编码一次并共享同一份只读字节。
func (s *Server) writeToNearbyPlayers(packet []byte, dim world.Dimension, x, z float64, except *session) {
	if s == nil || !finiteFloat(x) || !finiteFloat(z) {
		return
	}
	players := s.playerSnapshot()
	if len(players) == 0 || (len(players) == 1 && players[0] == except) {
		return
	}
	const limitSquared = playerMoveBroadcastRange * playerMoveBroadcastRange
	var pf *protocol.PooledFrame
	for _, player := range players {
		if player == except || !player.isJoined() || player.dimensionID() != dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		dx, dz := px-x, pz-z
		if dx*dx+dz*dz > limitSquared {
			continue
		}
		if pf == nil {
			var err error
			pf, err = protocol.CompressPacketFramePooled(packet, compressionThreshold)
			if err != nil {
				return
			}
		}
		if err := player.writePooledFrameCoalesced(pf.Retain()); err != nil {
			_ = player.conn.Close()
		}
	}
	if pf != nil {
		pf.Release()
	}
}

// broadcastPlayerMove 把玩家的位置与朝向同步给同维度附近玩家（会话读循环调用）。
func (s *Server) broadcastPlayerMove(player *session) {
	if s == nil || player == nil || !s.playerEntitiesEnabled || !player.isJoined() {
		return
	}
	x, y, z, yaw, pitch := player.playerPosition()
	if !finitePose(x, y, z, yaw, pitch) {
		return
	}
	dim := player.dimensionID()
	buf := packetBufferPool.Get().(*[]byte)
	movePacket := protocol.AppendEntityPositionSync((*buf)[:0], player.entityID, x, y, z, 0, 0, 0, yaw, pitch, true)
	*buf = movePacket
	s.writeToNearbyPlayers(movePacket, dim, x, z, player)
	// 身体旋转已经包含在位置同步包里；头部旋转只在偏航角变化时补发。
	// 直走时偏航角通常不变，跳过重复的 Head Rotation 包可明显减少
	// 高频实体广播（尤其多人同屏）的包量和编码 CPU。
	yawBits := math.Float32bits(yaw)
	if !player.lastMoveYawSet.Swap(true) || player.lastMoveYaw.Load() != yawBits {
		player.lastMoveYaw.Store(yawBits)
		headPacket := protocol.AppendEntityHeadRotation((*buf)[:0], player.entityID, yaw)
		*buf = headPacket
		s.writeToNearbyPlayers(headPacket, dim, x, z, player)
	}
	packetBufferPool.Put(buf)
}

// broadcastSwing 广播玩家的挥手动画（攻击挥空时其他玩家也能看到动作）。
// hand 是 InteractionHand（0 主手、1 副手）：原版 Animate 包的动画编号
// 0 = 挥主手、3 = 挥副手，副手必须发 3，否则其他客户端会看到主手动作。
func (s *Server) broadcastSwing(player *session, hand int) {
	if s == nil || player == nil || !s.playerEntitiesEnabled || !player.isJoined() || (hand != 0 && hand != 1) {
		return
	}
	animation := uint8(0)
	if hand == 1 {
		animation = 3
	}
	x, _, z, _, _ := player.playerPosition()
	if !finiteFloat(x) || !finiteFloat(z) {
		return
	}
	s.writeToNearbyPlayers(protocol.EncodeAnimate(player.entityID, animation), player.dimensionID(), x, z, player)
}

// broadcastPlayerRemove 通知同维度的其他玩家移除该玩家实体。
func (s *Server) broadcastPlayerRemove(player *session) {
	if s == nil || player == nil || !s.playerEntitiesEnabled {
		return
	}
	s.broadcastPlayerRemoveFrom(player, player.dimensionID())
}

// broadcastPlayerRemoveFrom 通知指定维度中的其他玩家移除该玩家实体
// （维度切换时用于从旧维度隐藏实体）。
func (s *Server) broadcastPlayerRemoveFrom(player *session, dim world.Dimension) {
	if s == nil || player == nil || !s.playerEntitiesEnabled {
		return
	}
	players := s.playerSnapshot()
	if len(players) == 0 || (len(players) == 1 && players[0] == player) {
		return
	}
	var ids [1]int32
	ids[0] = player.entityID
	packet := protocol.EncodeRemoveEntities(ids[:])
	for _, other := range players {
		if other == player || !other.isJoined() || other.dimensionID() != dim {
			continue
		}
		other.tryWrite(packet)
	}
}

// handlePlayerAttack 处理玩家攻击玩家：距离与视线校验后结算伤害。
func (s *Server) handlePlayerAttack(attacker *session, targetID int32, px, py, pz float64) {
	if s == nil || attacker == nil || !s.playerEntitiesEnabled || !attacker.isJoined() ||
		attacker.isDead() || attacker.gameModeID() == uint8(config.GameModeSpectator) ||
		!finitePosition(px, py, pz) {
		return
	}
	var target *session
	for _, candidate := range s.playerSnapshot() {
		if candidate.entityID == targetID && candidate.isJoined() && candidate.canBeAttacked() &&
			candidate.dimensionID() == attacker.dimensionID() {
			target = candidate
			break
		}
	}
	if target == nil {
		return
	}
	tx, ty, tz, _, _ := target.playerPosition()
	if !attackInReach(attacker, px, py, pz, tx, ty, tz) {
		return
	}
	if !attackPathClear(s.worldFor(attacker.dimensionID()), px, py+mobEyeHeight, pz, tx, ty+mobEyeHeight, tz) {
		return
	}
	attacker.lastAttackEntityID.Store(target.entityID)
	attacker.lastAttackAt.Store(s.worldAge.Load())
	position := [3]float64{px, py + 1, pz}
	attacker.refreshEquipmentSnapshot()
	held := attacker.inventory.Get(attacker.selectedHotbarSlot())
	// 斧头命中格挡中的玩家：仅当来源位于盾牌正面格挡锥内时，本次伤害
	// 被挡住并禁用盾牌 5 秒；背后/侧方/顶底攻击应正常结算伤害。
	if target.blocking.Load() {
		if name, ok := registry.ItemName(held.ItemID); ok && isAxeItemName(name) &&
			target.canBlockDamage(playerMeleeDamage(attacker), s.playerAttackDamageTypeID, &position) {
			target.disableShield()
			return
		}
	}
	// 与原版 Player.attack 一致：基础伤害按攻击冷却蓄力
	// （0.2 + h²·0.8）缩放，附魔加成按 h 缩放，蓄力 > 90% 才可暴击。
	charge := attacker.attackStrengthScale(held)
	damage := playerMeleeDamage(attacker) * (0.2 + charge*charge*0.8)
	crit := charge > attackChargeCritThreshold && attacker.isFalling()
	if crit {
		damage *= playerCritMultiplier
	}
	// 锋利对玩家同样生效（亡灵/节肢杀手只按目标实体类型判定）。
	damage += linearEnchantValue(1, 0.5, enchantLevel(held, enchants().sharpness)) * charge
	attacker.resetAttackCharge()
	if s.damagePlayer(target, damage, attacker.name, attacker.entityID, s.playerAttackDamageTypeID, &position) {
		s.broadcastPacket(protocol.EncodeAnimate(attacker.entityID, 0))
		// 原版 LivingEntity.knockback：0.4 基础击退 + 击退附魔每级 0.5，
		// 方向为攻击者指向目标。
		strength := mobKnockback + 0.5*float64(enchantLevel(held, enchants().knockback))
		s.applyPlayerKnockback(target, tx-px, tz-pz, strength)
	}
}
