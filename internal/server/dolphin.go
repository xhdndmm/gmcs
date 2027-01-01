//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// 海豚的恩惠（minecraft:dolphins_grace）。
//
// 原版海豚会给自己附近水中的玩家施加 100 tick 的 mob_effect
// minecraft:dolphins_grace（等级 I），玩家离开海豚或上岸后效果到期。gmcs
// 用“每只海豚独立冷却刷新”近似：每 dolphinGraceRefreshTicks 扫描一次同维度
// 玩家，给水中且位于 dolphinGraceRadius 内的玩家重新施加 dolphinGraceTicks
// 的效果，因此范围内的玩家不会看到效果断档，离开后也不会被再次刷新。
//
// 已知近似 / 未验证：
//   - 原版距离判定是围绕海豚的 AABB 扩张（10 格），这里用三维欧氏距离；
//   - 原版是否要求海豚自身浸水、以及效果是否 ambient 未与反编译代码逐行对拍；
//   - 原版在效果移除时可能还有额外条件，gmcs 只依赖效果自然到期。

const (
	// dolphinGraceRadius 是海豚给玩家施加恩惠的最大距离（格）。
	dolphinGraceRadius = 10
	// dolphinGraceTicks 是每次施加的效果持续时间（原版 100 tick = 5 秒）。
	dolphinGraceTicks int32 = 100
	// dolphinGraceRefreshTicks 是同一只海豚重新扫描并刷新效果的间隔（tick）。
	// 它远小于 dolphinGraceTicks，范围内的玩家不会看到效果到期，同时避免
	// 每 tick 都向玩家发送效果更新包。
	dolphinGraceRefreshTicks = 20
)

// dolphinGracePlayersLocked 推进一只海豚的效果刷新计时，返回本 tick 需要
// 获得“海豚的恩惠”的玩家（同一玩家可能被多只海豚同时返回，重复施加等价）。
// 调用方必须持有 entityMu；applyEffect/tryWrite 由调用方在锁外执行。
func (s *Server) dolphinGracePlayersLocked(m *mob, targets []mobTargetPlayer) []*session {
	if state := m.dolphin; state != nil && state.GraceCooldown > 0 {
		state.GraceCooldown--
		return nil
	}
	if len(targets) == 0 {
		return nil
	}
	w := s.worldFor(m.Dim)
	if w == nil {
		return nil
	}
	var r1305GrantedBuf [8]*session
	var granted []*session
	n := 0
	for i := range targets {
		target := &targets[i]
		if target.player == nil || !target.player.isJoined() || target.player.isDead() {
			continue
		}
		dx, dy, dz := target.x-m.X, target.y-m.Y, target.z-m.Z
		if dx*dx+dy*dy+dz*dz > dolphinGraceRadius*dolphinGraceRadius {
			continue
		}
		// 只有水中的玩家获得恩惠：效果不刷新后由 tickEffects 自然到期。
		if !feetInWater(w, target.x, target.y, target.z) {
			continue
		}
		if granted == nil {
			if n < len(r1305GrantedBuf) {
				r1305GrantedBuf[n] = target.player
				n++
				continue
			}
			granted = make([]*session, n, n*2)
			copy(granted, r1305GrantedBuf[:n])
		}
		granted = append(granted, target.player)
	}
	if granted == nil {
		if n == 0 {
			return nil
		}
		granted = make([]*session, n)
		copy(granted, r1305GrantedBuf[:n])
	}
	m.dolphinState().GraceCooldown = dolphinGraceRefreshTicks
	return granted
}
