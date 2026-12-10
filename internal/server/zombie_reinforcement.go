//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 僵尸增援（原版 Zombie.hurt → Zombie.reinforce 的近似）：僵尸家族（僵尸/
// 尸壳/溺尸/僵尸村民）被玩家近战击中且未死亡时，有 5% 概率在附近生成一只
// 僵尸增援。原版概率随难度变化并需要随机位置/生成检查；这里固定 5%，落点
// 在目标周围 3–6 格内，不保证有完整支撑（地形生成器会在后续 tick 修正）。
func isZombieReinforcementKind(kind mobKind) bool {
	switch kind {
	case mobZombie, mobHusk, mobDrowned, mobZombieVillager:
		return true
	default:
		return false
	}
}

// spawnZombieReinforcement 在目标周围生成一只普通僵尸；失败返回 nil。
func (s *Server) spawnZombieReinforcement(dim world.Dimension, x, y, z float64) *mob {
	if s == nil || !s.mobsEnabled {
		return nil
	}
	for attempt := 0; attempt < 8; attempt++ {
		angle := float64(s.nextInt(360)) * math.Pi / 180
		distance := 3 + float64(s.nextInt(4))
		nx := x + math.Cos(angle)*distance
		nz := z + math.Sin(angle)*distance
		if !s.insideBorder(nx, nz) {
			continue
		}
		if m := s.addMob(dim, mobZombie, nx, y, nz); m != nil {
			return m
		}
	}
	return nil
}
