//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// phantomInsomniaTicks 是原版三天（3 × 24000）未睡觉后开始生成幻翼。
const phantomInsomniaTicks = 3 * 24000

// tickPhantomSpawns 在夜间为连续三天未睡觉的玩家生成幻翼。
// 这是原版 PhantomSpawner 的简化版：不按时间递增群组，只生成 1–2 只。
func (s *Server) tickPhantomSpawns(players []*session) {
	if s.config.MaxMobs <= 0 || !s.mobsEnabled || !s.config.SpawnMonsters || s.peaceful() || !s.rules.doInsomnia.Load() {
		return
	}
	if !s.isNight() {
		return
	}
	if len(players) == 0 {
		return
	}
	if _, ok := s.mobTypeIDs[mobPhantom]; !ok {
		return
	}
	s.entityMu.Lock()
	count := len(s.mobs)
	s.entityMu.Unlock()
	if count >= s.config.MaxMobs {
		return
	}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() {
			continue
		}
		player.stateMu.Lock()
		rest := player.restTicks
		player.stateMu.Unlock()
		if rest < phantomInsomniaTicks {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		angle := float64(s.nextRandom()%6283185) * 1e-6
		distance := 12 + float64(s.nextRandom()%8)
		sin, cos := math.Sincos(angle)
		x := px + cos*distance
		z := pz + sin*distance
		if !s.insideBorder(x, z) {
			continue
		}
		n := 1 + int(s.nextRandom()%2)
		r1305Dim := player.dimensionID()
		for i := 0; i < n; i++ {
			s.addMob(r1305Dim, mobPhantom, x+float64(i), py+6, z)
		}
		player.stateMu.Lock()
		player.restTicks = 0
		player.stateMu.Unlock()
	}
}

// tickPlayerRest 推进单个玩家的幻翼失眠计时；睡觉中的玩家保持为 0。
func (s *session) tickPlayerRest() {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.sleeping {
		s.restTicks = 0
		return
	}
	if s.restTicks < phantomInsomniaTicks+24000 {
		s.restTicks++
	}
}
