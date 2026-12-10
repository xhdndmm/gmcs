//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 末影龙火球命中后留下的龙息区域云。
//
// 原版 DragonFireball 命中后生成一片 AreaEffectCloud（粒子 DRAGON_BREATH），
// 云内生物持续受到龙息伤害，并可用玻璃瓶收集龙之吐息。本实现只做服务端侧
// 的可玩近似：
//   - 火球命中（箭矢从 s.arrows 移除且未达寿命上限）时在命中点生成云；
//   - 每 dragonBreathInterval（20）tick 对云内玩家结算一次龙息伤害，数值复用
//     栖息阶段龙息的 dragonBreathDamage（2 点），伤害类型沿用 magic；
//     该数值按项目内既有龙息实现取齐，未与 jar 逐行校验；
//   - 半径按 dragonBreathCloudShrinkPerTick 每 tick 线性收缩，
//     dragonBreathCloudDuration（600 tick = 30 秒）后移除；
//   - 不发送客户端实体，因此没有 DRAGON_BREATH 粒子；与项目内其他范围效果
//     （栖息龙息、滞留药水云）一致，只对玩家结算伤害。
//
// 云的存活依附于末影龙状态（dragonEntity.BreathClouds），龙被移除时云随之消失。

const (
	// dragonBreathCloudRadius/Duration 是原版龙火球效果云的初始半径与持续
	// tick 数（资料值，未逐行比对 jar）。
	dragonBreathCloudRadius   = 3.0
	dragonBreathCloudDuration = 600
	// dragonBreathCloudShrinkPerTick 是半径的线性收缩量：600 tick 收缩到 0。
	dragonBreathCloudShrinkPerTick = -dragonBreathCloudRadius / dragonBreathCloudDuration
)

// dragonBreathCloud 是一片龙息区域云；字段由 Server.entityMu 保护。
type dragonBreathCloud struct {
	dim     world.Dimension
	x, y, z float64
	radius  float64
	// remaining 是剩余存活 tick，nextTick 是距下一次伤害结算的 tick。
	remaining int
	nextTick  int
	// ownerID 是造成该云的火球射手（末影龙实体 ID），作为伤害来源。
	ownerID int32
}

// dragonFireballTrack 是一枚仍在飞行的末影龙火球。箭矢从投射物表消失且
// 未达寿命上限时视为命中，并在它最后的位置生成龙息云；lastSeen 记录最后
// 一次在投射物表看到它的游戏刻，用于排除“空闲卸载清空投射物表”这类丢失。
type dragonFireballTrack struct {
	id       int32
	arrow    *arrowEntity
	lastSeen int64
}

// tickDragonBreath 推进末影龙的龙息云：先收缩/结算已有云，再把本 tick 命中
// 的火球转成新的云（未能确认命中的火球只丢弃跟踪）。由 tick() 在 tickArrows
// 之后调用。
func (s *Server) tickDragonBreath(players []*session) {
	s.entityMu.Lock()
	dragon := s.dragon
	if dragon == nil || (len(dragon.Fireballs) == 0 && len(dragon.BreathClouds) == 0) {
		s.entityMu.Unlock()
		return
	}
	// 1. 收缩并结算已有云；本 tick 新建的云从下一 tick 开始计时，避免刚命中就
	// 掉一次血。
	activeClouds := dragon.BreathClouds[:0]
	steps := make([]dragonBreathCloud, 0, len(dragon.BreathClouds))
	for _, cloud := range dragon.BreathClouds {
		cloud.remaining--
		cloud.radius += dragonBreathCloudShrinkPerTick
		if cloud.remaining <= 0 {
			continue
		}
		cloud.nextTick--
		if cloud.nextTick <= 0 {
			cloud.nextTick = dragonBreathInterval
			steps = append(steps, *cloud)
		}
		activeClouds = append(activeClouds, cloud)
	}
	dragon.BreathClouds = activeClouds

	// 2. 结算龙火球：箭矢已从投射物表移除、上一 tick 仍在飞、且未达寿命上限
	// 才视为命中；寿命到期中途消散与投射物表被清空都不生成云。
	now := s.gameTicks.Load()
	activeFireballs := dragon.Fireballs[:0]
	var newClouds []*dragonBreathCloud
	for _, track := range dragon.Fireballs {
		if _, flying := s.arrows[track.id]; flying {
			track.lastSeen = now
			activeFireballs = append(activeFireballs, track)
			continue
		}
		if now-track.lastSeen > 1 || track.arrow.AgeTicks > arrowLifetimeTicks {
			continue
		}
		// 箭矢对象在从投射物表移除后仍保留命中位置（tickArrows 命中时已把
		// 坐标裁剪到碰撞点）。
		newClouds = append(newClouds, &dragonBreathCloud{
			dim: track.arrow.Dim, x: track.arrow.X, y: track.arrow.Y, z: track.arrow.Z,
			radius:    dragonBreathCloudRadius,
			remaining: dragonBreathCloudDuration,
			nextTick:  dragonBreathInterval,
			ownerID:   dragon.ID,
		})
	}
	dragon.Fireballs = activeFireballs
	dragon.BreathClouds = append(dragon.BreathClouds, newClouds...)
	s.entityMu.Unlock()
	for _, cloud := range steps {
		s.applyDragonBreathCloud(cloud, players)
	}
}

// applyDragonBreathCloud 对云内玩家结算一次龙息伤害。范围取“以云心为球心、
// 当前半径为半径”的球体（原版用方形碰撞盒，属近似），并随半径收缩而缩小。
func (s *Server) applyDragonBreathCloud(cloud dragonBreathCloud, players []*session) {
	if cloud.radius <= 0 {
		return
	}
	for _, player := range players {
		if !player.isJoined() || player.dimensionID() != cloud.dim || player.isDead() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		dx, dy, dz := px-cloud.x, py-cloud.y, pz-cloud.z
		if math.Sqrt(dx*dx+dy*dy+dz*dz) > cloud.radius {
			continue
		}
		position := [3]float64{cloud.x, cloud.y, cloud.z}
		s.damagePlayer(player, dragonBreathDamage, "dragon breath", cloud.ownerID, s.magicDamageTypeID, &position)
	}
}

// dragonBreathBottleShrink 是每次用玻璃瓶收集龙息时云半径的缩减量。
// 原版 AreaEffectCloud 被玻璃瓶采集时半径减 1；半径降到 0 以下时移除。
const dragonBreathBottleShrink = 1.0

// collectDragonBreath 尝试用玻璃瓶收集玩家所在位置的龙息云，返回是否成功。
// 成功时调用方负责把玻璃瓶替换为龙之吐息。云半径每次减少 1，缩到 <= 0 时
// 从世界的云列表移除（原版 AreaEffectCloud 的玻璃瓶采集行为）。
func (s *Server) collectDragonBreath(player *session) bool {
	if player == nil {
		return false
	}
	x, y, z, _, _ := player.playerPosition()
	dim := player.dimensionID()
	s.entityMu.Lock()
	dragon := s.dragon
	if dragon == nil {
		s.entityMu.Unlock()
		return false
	}
	collected := false
	active := dragon.BreathClouds[:0]
	for _, cloud := range dragon.BreathClouds {
		if collected || cloud.dim != dim {
			active = append(active, cloud)
			continue
		}
		dx, dy, dz := x-cloud.x, y-cloud.y, z-cloud.z
		if math.Sqrt(dx*dx+dy*dy+dz*dz) > cloud.radius {
			active = append(active, cloud)
			continue
		}
		collected = true
		cloud.radius -= dragonBreathBottleShrink
		if cloud.radius > 0 {
			active = append(active, cloud)
		}
	}
	dragon.BreathClouds = active
	s.entityMu.Unlock()
	return collected
}
