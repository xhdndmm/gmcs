//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 玩家近战（1.9+ 攻击冷却）与原版 Player.attack 的数值口径。
//
// 对照 1.21.11 Player.attack：
//   - 基础伤害 = attack_damage 属性值（玩家基础 1 + 主手武器修饰符）；
//   - 蓄力比例 h = clamp((attackStrengthTicker + 0.5) / attackStrengthDelay, 0, 1)，
//     其中 attackStrengthDelay = 20 / attack_speed；
//   - 基础伤害 *= 0.2 + h² × 0.8；
//   - 附魔伤害加成（锋利/亡灵杀手/节肢杀手）按 h 缩放后追加；
//   - 暴击要求 h > 0.9（并满足下落、非攀爬、非游泳等条件），基础伤害 ×1.5；
//   - 横扫要求 h > 0.9、着地、未疾跑、未暴击，伤害 = (1 + 基础伤害 ×
//     sweeping_damage_ratio) × h，范围为主目标碰撞盒向外膨胀 1×0.25×1。

const (
	// attackChargeFullTicks 是新建会话的攻击蓄力初值：登录后首次攻击视为
	// 满蓄力（客户端进入世界时攻击指示条是满的）。
	attackChargeFullTicks = 1000
	// attackChargeMaxTicks 是蓄力计数的封顶值，避免 int32 长期累加溢出。
	attackChargeMaxTicks = 10000
	// attackChargeCritThreshold 是暴击/横扫要求的蓄力比例（原版 0.9）。
	attackChargeCritThreshold = 0.9
)

// attackStrengthDelay 返回持物时的攻击冷却时长（tick，原版
// getCurrentItemAttackStrengthDelay = 20 / attack_speed）。
func attackStrengthDelay(held item.Stack) float32 {
	speed := registry.ItemAttackSpeed(held.ItemID)
	if speed <= 0 {
		// 攻速属性被压到 0 时原版也会得到无穷大的冷却；这里退化为 20 tick，
		// 避免除零产生 NaN 伤害。
		return 20
	}
	return 20 / speed
}

// attackStrengthScale 返回持物时的蓄力比例 h ∈ [0,1]（原版
// getAttackStrengthScale(0.5)，即在当前 tick 的 0.5 tick 处采样）。
func (s *session) attackStrengthScale(held item.Stack) float32 {
	if !s.hasAttacked.Load() {
		// 尚未进行过任何攻击（刚登录的玩家或测试构造的会话）按满蓄力处理，
		// 与客户端进入世界时攻击指示条为满一致。
		return 1
	}
	delay := attackStrengthDelay(held)
	if delay <= 0 {
		return 1
	}
	ticker := float32(s.attackChargeTicks.Load())
	scale := (ticker + 0.5) / delay
	if scale < 0 {
		return 0
	}
	if scale > 1 {
		return 1
	}
	return scale
}

// resetAttackCharge 在攻击结算后清零蓄力计数（原版
// Player.resetAttackStrengthTicker）。
func (s *session) resetAttackCharge() {
	s.hasAttacked.Store(true)
	s.attackChargeTicks.Store(0)
}

// tickPlayerAttackCharge 推进全部在线玩家的攻击蓄力计数（每 tick 一次）。
func (s *Server) tickPlayerAttackCharge(players []*session) {
	for _, player := range players {
		if player == nil || !player.isJoined() {
			continue
		}
		if player.attackChargeTicks.Load() >= attackChargeMaxTicks {
			continue
		}
		player.attackChargeTicks.Add(1)
	}
}

// playerCorpseTicks 是玩家死亡后尸体实体在观察者客户端上保留的 tick 数
// （原版 LivingEntity 在 deathTime 达到 20 时移除实体）。
const playerCorpseTicks = 20

// tickPlayerCorpses 推进死亡玩家的尸体倒计时：到点后通知同维度玩家移除
// 该实体并从跟踪集里清理，避免“死亡玩家模型永久直立”或一直占着跟踪集。
func (s *Server) tickPlayerCorpses(players []*session) {
	for _, player := range players {
		if player == nil {
			continue
		}
		remaining := player.corpseTicks.Load()
		if remaining <= 0 {
			continue
		}
		if remaining > 1 {
			player.corpseTicks.Store(remaining - 1)
			continue
		}
		player.corpseTicks.Store(0)
		s.broadcastPlayerRemove(player)
		s.untrackEntityEverywhere(player.entityID)
	}
}

// tickPlayerArrowCount 每 20 tick 递减插在玩家身上的箭数量并同步元数据
// （原版 LivingEntity.tick：arrowCount > 0 && tickCount % 20 == 0）。
func (s *Server) tickPlayerArrowCount(players []*session) {
	if s.worldAge.Load()%20 != 0 {
		return
	}
	for _, player := range players {
		if player == nil || !player.isJoined() {
			continue
		}
		for {
			current := player.arrowCount.Load()
			if current <= 0 {
				break
			}
			if player.arrowCount.CompareAndSwap(current, current-1) {
				s.broadcastPlayerArrowCount(player, current-1)
				break
			}
		}
	}
}

// addPlayerArrowCount 递增玩家的插箭数量并广播元数据（原版
// AbstractArrow.onHitEntity → LivingEntity.setArrowCount）。
func (s *Server) addPlayerArrowCount(player *session) {
	if player == nil {
		return
	}
	count := player.arrowCount.Add(1)
	s.broadcastPlayerArrowCount(player, count)
}

// broadcastPlayerArrowCount 把插箭数量同步给同维度附近玩家（含自己）。
func (s *Server) broadcastPlayerArrowCount(player *session, count int32) {
	packet := protocol.EncodeEntityMetadataVarInt(player.entityID, protocol.EntityMetadataArrowCountIndex, count)
	x, _, z, _, _ := player.playerPosition()
	s.writeToNearbyPlayers(packet, player.dimensionID(), x, z, nil)
}

// applyPlayerKnockback 沿 (dx, dz) 方向给玩家施加击退：向客户端发送
// Set Entity Motion（原版 LivingEntity.knockback 的 delta movement，
// 水平强度 = strength，竖直 0.4 格/tick）。方向向量长度过小时按原版
// 不施加击退。
func (s *Server) applyPlayerKnockback(target *session, dx, dz, strength float64) {
	if target == nil || strength <= 0 {
		return
	}
	length := math.Hypot(dx, dz)
	if length < 1e-3 {
		return
	}
	// 击退抗性属性：玩家默认 0（gmcs 尚未提供 knockback_resistance 属性，
	// 因此这里不额外衰减）。
	target.tryWrite(protocol.EncodeEntityVelocity(target.entityID,
		dx/length*strength, 0.4, dz/length*strength))
}
