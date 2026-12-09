//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
)

// 末影人传送：受到箭矢/投掷物伤害后传送到附近的安全位置；未被激怒且没有
// 目标时也会按随机刻概率传送（近似原版的瞬移行为）。
//
// 数值均为近似值，尚未与原版服务端逐项对照验证：
//   - 落点水平偏移取 ±endermanTeleportRange（原版 Enderman.teleport 使用
//     ±32 格随机偏移）；垂直方向由 mobGroundY 的搜索窗口判定，要求落点与
//     当前位置的高度差不超过同一范围。
//   - 每次传送最多尝试 endermanTeleportAttempts 个落点（近似原版
//     LivingEntity.randomTeleport 的有限次尝试）。
//   - endermanRandomTeleportChance 是随机刻传送概率的分母；原版没有对应的
//     随机刻常量，这里按“平均约 30 秒传送一次”取值。
const (
	endermanTeleportRange        = 32
	endermanTeleportAttempts     = 10
	endermanRandomTeleportChance = 600
)

// teleportEnderman 把末影人随机传送到附近的安全位置；附近没有可用落点时
// 保持原位并返回 false。调用方必须持有 entityMu。
func (s *Server) teleportEnderman(m *mob) bool {
	if m == nil {
		return false
	}
	w := s.worldFor(m.Dim)
	if w == nil {
		return false
	}
	offsets := uint64(2*endermanTeleportRange + 1)
	for attempt := 0; attempt < endermanTeleportAttempts; attempt++ {
		dx := int(s.nextRandom()%offsets) - endermanTeleportRange
		dz := int(s.nextRandom()%offsets) - endermanTeleportRange
		newX, newZ := m.X+float64(dx), m.Z+float64(dz)
		if !s.insideBorder(newX, newZ) {
			continue
		}
		groundY, ok := s.mobGroundY(w, m, int(math.Floor(newX)), int(math.Floor(newZ)),
			m.Y+endermanTeleportRange)
		if !ok || math.Abs(groundY-m.Y) > endermanTeleportRange {
			continue
		}
		m.X, m.Y, m.Z = newX, groundY, newZ
		return true
	}
	return false
}

// tickEndermanTeleport 结算末影人一帧的传送判定，返回本次传送需要广播的
// 传送音效（teleported 为 false 时不广播）。调用方必须持有 entityMu。
//
// 箭矢/投掷物的伤害在 tickMobs 之外的投射物结算里完成（见 damageMob），
// 因此这里用“生命值比上一帧下降 + 存在伤害来源（HurtByName/HurtByMobID）”
// 近似“刚被箭矢或投掷物击中”：环境伤害（着火/岩浆/溺水/仙人掌）不会写入
// 伤害来源，因此不会触发传送。近战路径已经在 handleAttack 内完成传送并同步
// PrevHealth，不会在这里重复触发。传送不改写 HurtByName/HurtByTicks 与
// TargetName，仇恨得以保留。
func (s *Server) tickEndermanTeleport(m *mob) (env mobEnvironment, teleported bool) {
	if m == nil || m.Kind != mobEnderman || m.Dead {
		return mobEnvironment{}, false
	}
	hurt := m.Health < m.PrevHealth && (m.HurtByName != "" || m.HurtByMobID != 0)
	m.PrevHealth = m.Health
	switch {
	case hurt:
		// 原版：被玩家伤害后敌视玩家。
		if m.HurtByName != "" {
			m.Angry = true
		}
	case m.Angry || m.TargetName != "":
		return mobEnvironment{}, false
	case s.nextRandom()%endermanRandomTeleportChance != 0:
		return mobEnvironment{}, false
	}
	if !s.teleportEnderman(m) {
		return mobEnvironment{}, false
	}
	return mobEnvironment{
		dim:  m.Dim,
		kind: m.Kind,
		x:    m.X,
		z:    m.Z,
		packets: [][]byte{protocol.EncodeEntitySoundEffect(s.soundEndermanTeleport,
			protocol.SoundCategoryHostile, m.ID, 1, 1, 0)},
	}, true
}
