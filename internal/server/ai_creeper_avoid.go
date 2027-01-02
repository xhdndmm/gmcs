//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/world"
)

// mobCreeperAvoidCatRange 是苦力怕躲避猫/豹猫的水平探测距离。
//
// 原版 Creeper 在构造时注册两个 AvoidEntityGoal：Cat 与 Ocelot，参数均为
// 6.0 格探测距离、1.0 行走速度与 1.2 疾跑速度修饰符。gmcs 没有原版 Goal
// 优先级系统，这里在 tickMobs 的苦力怕攻击/引信分支之前做一次近似：只比较
// 水平距离，找到最近的猫/豹猫后直接远离一步，不做原版寻路，也不使用 1.2
// 疾跑修饰符；速度与音效尚未与原版逐帧对拍。
const mobCreeperAvoidCatRange = 6.0

// tickCreeperAvoidCats 让未点燃的苦力怕躲避 6 格内的猫/豹猫。
// moved 表示本 tick 实际移动过，handled 表示本 tick 的苦力怕 AI 已被躲避
// 行为接管（调用方应跳过追击玩家/引信逻辑）。已经点燃（Fuse>0）的苦力怕
// 返回 handled=false，保留既有引信与爆炸行为，不逃跑也不被取消。
// 调用方必须持有 entityMu。
func (s *Server) tickCreeperAvoidCats(w *world.World, m *mob, stats mobStats) (moved, handled bool) {
	if s == nil || w == nil || m == nil || m.Kind != mobCreeper || m.Fuse > 0 {
		return false, false
	}
	threat := s.nearestCreeperFelineLocked(m)
	if threat == nil {
		return false, false
	}
	moved = s.moveMobAway(w, m, threat.X, threat.Z, stats.walkSpeed)
	return moved, true
}

// nearestCreeperFelineLocked 单遍扫描同维度的活猫/豹猫，返回水平 6 格内
// 最近的一只。每只苦力怕每 tick 至多调用一次，因此只扫描一遍 s.mobs，
// 也不为每只猫单独执行 A* 寻路。调用方必须持有 entityMu。
func (s *Server) nearestCreeperFelineLocked(source *mob) *mob {
	if s == nil || source == nil {
		return nil
	}
	var nearest *mob
	const r2005AvoidRangeSq = mobCreeperAvoidCatRange * mobCreeperAvoidCatRange
	bestDistSq := r2005AvoidRangeSq
	srcX, srcZ, srcDim := source.X, source.Z, source.Dim
	if idx := s.ensureMobQueryIndexLocked(); idx != nil {
		for _, kind := range [2]mobKind{mobCat, mobOcelot} {
			if int(kind) >= len(idx.kindBuckets) {
				continue
			}
			bucket := idx.kindBuckets[kind]
			if len(bucket) == 0 {
				continue
			}
			for _, candidate := range bucket {
				if candidate == nil || candidate == source || candidate.Dead ||
					candidate.Dim != srcDim || candidate.Kind != kind {
					continue
				}
				dx, dz := candidate.X-srcX, candidate.Z-srcZ
				if dx > mobCreeperAvoidCatRange || dx < -mobCreeperAvoidCatRange ||
					dz > mobCreeperAvoidCatRange || dz < -mobCreeperAvoidCatRange {
					continue
				}
				distSq := dx*dx + dz*dz
				if distSq <= bestDistSq && s.mobQueryStillPresentLocked(candidate) {
					bestDistSq = distSq
					nearest = candidate
				}
			}
		}
		return nearest
	}
	for _, candidate := range s.mobs {
		if candidate == nil || candidate == source || candidate.Dead || candidate.Dim != srcDim {
			continue
		}
		if candidate.Kind != mobCat && candidate.Kind != mobOcelot {
			continue
		}
		dx, dz := candidate.X-srcX, candidate.Z-srcZ
		if dx > mobCreeperAvoidCatRange || dx < -mobCreeperAvoidCatRange ||
			dz > mobCreeperAvoidCatRange || dz < -mobCreeperAvoidCatRange {
			continue
		}
		distSq := dx*dx + dz*dz
		if distSq <= bestDistSq {
			bestDistSq = distSq
			nearest = candidate
		}
	}
	return nearest
}
