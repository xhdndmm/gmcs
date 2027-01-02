//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 商队羊驼跟随（原版 TraderLlama）：原版 WanderingTraderSpawner 生成的
// 两只商队羊驼会通过 setLeashedTo(trader, true) 拴在商人身上，并在超过
// 牵引长度时被拉向商人。gmcs 的生成器尚未生成羊驼，这里补上行为侧：16
// 格内发现流浪商人且自身没有玩家/绳结牵引时，自动建立牵引链接；商人
// 消失后解除自动链接并广播 Set Entity Link(0)。玩家/绳结牵引优先，不会
// 被覆盖。
const (
	llamaCaravanRange = 16.0
	// llamaCaravanLeashDistance 是商队羊驼开始被拉向商人的距离。原版牵引
	// 绳长度为 6 格，但羊驼的碰撞箱较大；gmcs 用 5 格近似。
	llamaCaravanLeashDistance = 5.0
)

// tickTraderLlamaFollow 推进一次商队羊驼跟随；调用方持有 entityMu。links
// 收集需要广播的牵引链接包，由 tickMobs 在解锁后发送。
func (s *Server) tickTraderLlamaFollow(w *world.World, m *mob, moves *[]pendingMove, links *[]pendingPacket) {
	if w == nil || m == nil || m.Kind != mobTraderLlama || m.Dead {
		return
	}
	var trader *mob
	if m.TraderLlamaLeashedToTrader {
		if holder := s.mobs[m.LeashHolderID]; holder != nil && !holder.Dead &&
			holder.Kind == mobWanderingTrader && holder.Dim == m.Dim {
			trader = holder
		} else {
			s.clearTraderLlamaLeash(m, links)
			return
		}
	}
	mx, mz, mDim := m.X, m.Z, m.Dim
	if trader == nil {
		// 玩家/绳结牵引优先，不能被商人链接覆盖。
		if m.LeashHolder != ([16]byte{}) || m.Passenger != nil {
			return
		}
		bestSq := llamaCaravanRange * llamaCaravanRange
		if idx := s.ensureMobQueryIndexLocked(); idx != nil {
			for _, other := range idx.kindBuckets[mobWanderingTrader] {
				if other == nil || other.Dead || other.Dim != mDim || other.Kind != mobWanderingTrader ||
					!s.mobQueryStillPresentLocked(other) {
					continue
				}
				dx, dz := other.X-mx, other.Z-mz
				if dx*dx > bestSq || dz*dz > bestSq {
					continue
				}
				distSq := dx*dx + dz*dz
				if distSq <= bestSq {
					bestSq, trader = distSq, other
				}
			}
		} else {
			for _, other := range s.mobs {
				if other == nil || other.Dead || other.Dim != mDim || other.Kind != mobWanderingTrader {
					continue
				}
				dx, dz := other.X-mx, other.Z-mz
				if dx*dx > bestSq || dz*dz > bestSq {
					continue
				}
				distSq := dx*dx + dz*dz
				if distSq <= bestSq {
					bestSq, trader = distSq, other
				}
			}
		}
		if trader == nil {
			return
		}
		m.LeashHolder = trader.UUID
		m.LeashHolderID = trader.ID
		m.TraderLlamaLeashedToTrader = true
		if links != nil {
			*links = append(*links, pendingPacket{
				dim: mDim, packet: protocol.EncodeSetEntityLink(m.ID, trader.ID), x: mx, z: mz,
			})
		}
	}
	dx, dz := trader.X-mx, trader.Z-mz
	r1305LenSq := dx*dx + dz*dz
	if r1305LenSq <= llamaCaravanLeashDistance*llamaCaravanLeashDistance || r1305LenSq < 1e-18 {
		return
	}
	length := math.Sqrt(r1305LenSq)
	step := math.Min(0.35, length-llamaCaravanLeashDistance)
	if step <= 0 {
		return
	}
	if s.tryMoveMob(w, m, mx+dx/length*step, mz+dz/length*step) {
		*moves = append(*moves, pendingMove{id: m.ID, dim: mDim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
	}
}

// clearTraderLlamaLeash 解除商队羊驼的自动商人牵引，并广播链接清除。
func (s *Server) clearTraderLlamaLeash(m *mob, links *[]pendingPacket) {
	if m == nil || !m.TraderLlamaLeashedToTrader {
		return
	}
	m.LeashHolder = [16]byte{}
	m.LeashHolderID = 0
	m.TraderLlamaLeashedToTrader = false
	if links != nil {
		*links = append(*links, pendingPacket{
			dim: m.Dim, packet: protocol.EncodeSetEntityLink(m.ID, 0), x: m.X, z: m.Z,
		})
	}
}
