//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// zombieFamily 报告该生物是否属于原版 Zombie 家族。原版 Zombie.hurt
// 会在受击时按概率呼叫附近同类增援；gmcs 用确定性的 16 格群体仇恨
// 近似，避免新增每 tick 随机状态。
func zombieFamily(kind mobKind) bool {
	switch kind {
	case mobZombie, mobHusk, mobDrowned, mobZombieVillager:
		return true
	}
	return false
}

// alertZombieGroupLocked 让 16 格内的僵尸家族记住攻击者并加入追击。
// 调用方必须持有 entityMu。
func (s *Server) alertZombieGroupLocked(source *mob, attacker string) {
	if source == nil || attacker == "" || !zombieFamily(source.Kind) {
		return
	}
	for _, other := range s.mobs {
		if other == source || other.Dead || other.Dim != source.Dim || !zombieFamily(other.Kind) {
			continue
		}
		if math.Hypot(other.X-source.X, other.Z-source.Z) <= 16 {
			other.HurtByName = attacker
			other.HurtByTicks = 200
			other.Angry = true
		}
	}
}
